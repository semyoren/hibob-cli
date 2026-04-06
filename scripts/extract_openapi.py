#!/usr/bin/env python3
"""
Extract OpenAPI specs from HiBob API Reference markdown files
and merge them into a single unified OpenAPI specification.

Reads: ./AIDOC/HIBOB/API_REFERENCE/*.md
Writes: ./api/openapi.json
"""

import json
import re
import sys
from pathlib import Path
from typing import Dict, List, Optional

SCRIPT_DIR = Path(__file__).resolve().parent
PROJECT_ROOT = SCRIPT_DIR.parent
MD_DIR = PROJECT_ROOT / "AIDOC" / "HIBOB" / "API_REFERENCE"
OUTPUT_DIR = PROJECT_ROOT / "api"
OUTPUT_FILE = OUTPUT_DIR / "openapi.json"


def extract_openapi_json(md_content: str) -> Optional[dict]:
    match = re.search(
        r"```json\s*\n(\{.*?\})\s*\n```", md_content, re.DOTALL
    )
    if not match:
        return None

    try:
        spec = json.loads(match.group(1))
    except json.JSONDecodeError:
        return None

    if "openapi" not in spec:
        return None

    return spec


def downgrade_schema_to_30(obj):
    """
    Recursively convert OpenAPI 3.1 constructs to 3.0 compatible.
    - type: [string, null] -> type: string + nullable: true
    - const -> enum with single value
    - examples -> example (first item)
    """
    if isinstance(obj, dict):
        new = {}
        for key, val in obj.items():
            if key == "type" and isinstance(val, list):
                types = [t for t in val if t != "null"]
                if len(types) == 1:
                    new["type"] = types[0]
                    if "null" in val:
                        new["nullable"] = True
                else:
                    new["oneOf"] = [{"type": t} for t in types]
                    if "null" in val:
                        new["nullable"] = True
                continue

            if key == "const":
                # Skip const fields - they cause codegen issues
                # with discriminator types in oapi-codegen
                continue

            if key == "examples" and isinstance(val, list) and val:
                new["example"] = val[0]
                continue

            new[key] = downgrade_schema_to_30(val)

        return new

    if isinstance(obj, list):
        return [downgrade_schema_to_30(item) for item in obj]

    return obj


def resolve_ref(root: dict, ref: str):
    """Resolve a JSON $ref pointer against the root document."""
    parts = ref.lstrip("#/").split("/")
    obj = root
    for part in parts:
        if isinstance(obj, dict):
            obj = obj.get(part)
        else:
            return None
        if obj is None:
            return None
    return obj


def resolve_deep_refs(obj, root: dict):
    """
    Replace $ref pointers that reference properties within schemas
    (e.g., #/components/schemas/Foo/properties/bar) with the
    inlined schema, since oapi-codegen can't handle these.
    """
    if isinstance(obj, dict):
        if "$ref" in obj:
            ref = obj["$ref"]
            if "/properties/" in ref:
                resolved = resolve_ref(root, ref)
                if resolved is not None:
                    import copy
                    return copy.deepcopy(resolved)
        return {k: resolve_deep_refs(v, root) for k, v in obj.items()}

    if isinstance(obj, list):
        return [resolve_deep_refs(item, root) for item in obj]

    return obj


def fix_discriminator_enums(spec):
    """
    Remove single-value enums from discriminator type fields.
    oapi-codegen generates broken code when a oneOf member has
    a property like {"type": "string", "enum": ["days"]}.
    """
    schemas = spec.get("components", {}).get("schemas", {})

    # Find all oneOf schemas and their referenced sub-schemas
    oneOf_refs = set()
    for name, schema in schemas.items():
        for item in schema.get("oneOf", []):
            ref = item.get("$ref", "")
            if ref.startswith("#/components/schemas/"):
                oneOf_refs.add(ref.split("/")[-1])

    # For each sub-schema of a oneOf, strip single-value enums
    for ref_name in oneOf_refs:
        sub = schemas.get(ref_name, {})
        _strip_single_enums(sub)


def _strip_single_enums(obj):
    """Recursively remove enum fields with exactly one value."""
    if isinstance(obj, dict):
        if "enum" in obj and isinstance(obj["enum"], list):
            if len(obj["enum"]) == 1:
                del obj["enum"]
        for v in obj.values():
            _strip_single_enums(v)
    elif isinstance(obj, list):
        for item in obj:
            _strip_single_enums(item)


def merge_specs(specs: List[dict]) -> dict:
    merged = {
        "openapi": "3.0.3",
        "info": {
            "title": "HiBob API",
            "description": "Unified HiBob API specification",
            "version": "1.0.0",
            "contact": {"name": "Hi Bob, Inc."},
            "license": {
                "name": "Proprietary",
                "url": "https://apidocs.hibob.com/docs/api-terms-of-use",
            },
        },
        "servers": [
            {
                "url": "https://api.hibob.com/v1",
                "description": "Production",
            },
        ],
        "paths": {},
        "components": {"schemas": {}, "securitySchemes": {}},
        "security": [{"basicAuth": []}],
        "tags": [],
    }

    seen_tags = set()
    conflicting_schemas: Dict[str, List[str]] = {}

    for spec in specs:
        for tag in spec.get("tags", []):
            tag_name = tag.get("name", "")
            if tag_name and tag_name not in seen_tags:
                seen_tags.add(tag_name)
                merged["tags"].append(tag)

        for path, path_item in spec.get("paths", {}).items():
            if path not in merged["paths"]:
                merged["paths"][path] = {}

            for method, operation in path_item.items():
                if method not in merged["paths"][path]:
                    merged["paths"][path][method] = operation

        schemas = spec.get("components", {}).get("schemas", {})
        for name, schema in schemas.items():
            schema_json = json.dumps(schema, sort_keys=True)

            if name not in merged["components"]["schemas"]:
                merged["components"]["schemas"][name] = schema
                conflicting_schemas[name] = [schema_json]
            else:
                existing_json = conflicting_schemas[name][0]
                if schema_json != existing_json:
                    if schema_json not in conflicting_schemas[name]:
                        conflicting_schemas[name].append(schema_json)
                        suffixed = f"{name}_{len(conflicting_schemas[name])}"
                        merged["components"]["schemas"][suffixed] = schema
                        print(
                            f"  CONFLICT: {name} has variant, "
                            f"saved as {suffixed}",
                            file=sys.stderr,
                        )

    # Normalize security schemes: single basicAuth only
    merged["components"]["securitySchemes"] = {
        "basicAuth": {
            "type": "http",
            "scheme": "basic",
            "description": "Service user ID and token",
        },
    }

    merged["tags"].sort(key=lambda t: t.get("name", ""))

    # Normalize security references in operations
    for path_item in merged["paths"].values():
        for operation in path_item.values():
            if isinstance(operation, dict) and "security" in operation:
                operation["security"] = [{"basicAuth": []}]

    print("Fixing discriminator enum fields...")
    fix_discriminator_enums(merged)

    print("Downgrading 3.1 -> 3.0 constructs...")
    merged = downgrade_schema_to_30(merged)

    print("Resolving deep property refs...")
    merged = resolve_deep_refs(merged, merged)

    return merged


def main():
    if not MD_DIR.exists():
        print(f"ERROR: {MD_DIR} does not exist", file=sys.stderr)
        print("Run 'make sync_hibob_api_reference' first", file=sys.stderr)
        sys.exit(1)

    md_files = sorted(MD_DIR.glob("*.md"))
    print(f"Found {len(md_files)} markdown files")

    specs = []
    skipped = 0
    for md_file in md_files:
        content = md_file.read_text(encoding="utf-8")
        spec = extract_openapi_json(content)
        if spec:
            specs.append(spec)
        else:
            skipped += 1

    print(f"Extracted OpenAPI from {len(specs)} files, skipped {skipped}")

    print("Merging specs...")
    merged = merge_specs(specs)

    paths_count = sum(
        len(methods) for methods in merged["paths"].values()
    )
    schemas_count = len(merged["components"]["schemas"])
    print(
        f"Merged: {len(merged['paths'])} paths, "
        f"{paths_count} operations, {schemas_count} schemas"
    )

    OUTPUT_DIR.mkdir(parents=True, exist_ok=True)

    with open(OUTPUT_FILE, "w", encoding="utf-8") as f:
        json.dump(merged, f, indent=2, ensure_ascii=False)

    size_mb = OUTPUT_FILE.stat().st_size / 1024 / 1024
    print(f"Written to {OUTPUT_FILE} ({size_mb:.1f} MB)")


if __name__ == "__main__":
    main()
