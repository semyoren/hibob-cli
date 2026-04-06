#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

OPENAPI_SPEC="$PROJECT_ROOT/api/openapi.json"
OUTPUT_DIR="$PROJECT_ROOT/internal/api"

if [ ! -f "$OPENAPI_SPEC" ]; then
    echo "ERROR: $OPENAPI_SPEC not found"
    echo "Run 'make extract_openapi' first"
    exit 1
fi

if ! command -v oapi-codegen &>/dev/null; then
    echo "Installing oapi-codegen..."
    go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest
fi

mkdir -p "$OUTPUT_DIR"

echo "Generating types..."
oapi-codegen \
    -generate types \
    -package api \
    "$OPENAPI_SPEC" > "$OUTPUT_DIR/types.gen.go"

echo "Generating client..."
oapi-codegen \
    -generate client \
    -package api \
    "$OPENAPI_SPEC" > "$OUTPUT_DIR/client.gen.go"

# Fix oapi-codegen bug: discriminator assigns string to *string pointer
# Pattern: v.FieldName = "somevalue"  →  v.FieldName = toPtr("somevalue")
# Matches any field assignment in From*/Merge* union methods
echo "Fixing discriminator pointer assignments..."
sed -i '' -E 's/v\.([A-Z][a-zA-Z]*) = ("([^"]+)")/v.\1 = toPtr(\2)/g' "$OUTPUT_DIR/types.gen.go"

# Add toPtr helper if not present
if ! grep -q "func toPtr" "$OUTPUT_DIR/types.gen.go"; then
    cat >> "$OUTPUT_DIR/types.gen.go" << 'GOEOF'

func toPtr[T any](v T) *T {
	return &v
}
GOEOF
fi

echo "Generated:"
wc -l "$OUTPUT_DIR"/*.gen.go
