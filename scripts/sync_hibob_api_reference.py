#!/usr/bin/env python3
"""
Sync HiBob API Reference documentation from apidocs.hibob.com.

Fetches all pages from the API Reference sidebar, downloads their
Markdown versions, and saves them locally. Removes files that no
longer exist online.

Target: ./AIDOC/HIBOB/API_REFERENCE/
Naming: <section>___<subsection_N>___<name>.md
"""

import os
import re
import sys
import time
import html as html_mod
from pathlib import Path
from urllib.request import urlopen, Request
from urllib.error import HTTPError, URLError

BASE_URL = "https://apidocs.hibob.com/reference"
SCRIPT_DIR = Path(__file__).resolve().parent
PROJECT_ROOT = SCRIPT_DIR.parent
OUTPUT_DIR = PROJECT_ROOT / "AIDOC" / "HIBOB" / "API_REFERENCE"

REQUEST_DELAY = 0.3  # seconds between requests
USER_AGENT = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) "
    "AppleWebKit/537.36 (KHTML, like Gecko) "
    "Chrome/120.0.0.0 Safari/537.36"
)


def fetch_url(url: str) -> str:
    req = Request(url, headers={"User-Agent": USER_AGENT})
    with urlopen(req, timeout=30) as resp:
        return resp.read().decode("utf-8")


def slugify(text: str) -> str:
    text = html_mod.unescape(text)
    text = text.lower().strip()
    text = re.sub(r"[^\w\s-]", "", text)
    text = re.sub(r"[\s_]+", "-", text)
    text = re.sub(r"-+", "-", text)
    return text.strip("-")


def parse_sidebar(page_html: str) -> list[dict]:
    sidebar_match = re.search(
        r'id="reference-sidebar"[^>]*>(.*?)</nav>',
        page_html,
        re.DOTALL,
    )
    if not sidebar_match:
        print("ERROR: Could not find sidebar navigation", file=sys.stderr)
        sys.exit(1)

    content = sidebar_match.group(1)
    sections = re.split(r"<section[^>]*>", content)

    pages = []
    for section_html in sections:
        h2 = re.search(r"<h2[^>]*>(.*?)</h2>", section_html, re.DOTALL)
        if not h2:
            continue

        section_name = re.sub(r"<[^>]+>", "", h2.group(1)).strip()
        section_name = html_mod.unescape(section_name)

        links = re.findall(
            r'href="/reference/([^"]+)"[^>]*>'
            r"<span[^>]*><span[^>]*>(.*?)</span>",
            section_html,
        )

        for slug, title in links:
            title_clean = re.sub(r"<[^>]+>", "", title).strip()
            title_clean = html_mod.unescape(title_clean)
            pages.append({
                "section": section_name,
                "slug": slug,
                "title": title_clean,
            })

    return pages


def detect_subsections(pages: list[dict]) -> list[dict]:
    """
    Detect subsection pages within each section.

    ReadMe uses "category" pages (like 'people', 'metadata',
    'employee-tables') as subsection headers. Endpoint pages
    (slugs starting with get_, post_, put_, delete_, patch_)
    belong to the preceding subsection.
    """
    result = []
    current_subsection = None
    subsection_counter = {}

    for page in pages:
        section = page["section"]
        slug = page["slug"]

        is_endpoint = re.match(
            r"^(get|post|put|delete|patch)_", slug
        )
        is_webhook = slug.startswith("post_webhook_")

        if not is_endpoint and not is_webhook:
            current_subsection = page["title"]
            if section not in subsection_counter:
                subsection_counter[section] = 0
            subsection_counter[section] += 1

        subsection_num = subsection_counter.get(section, 1)

        result.append({
            **page,
            "subsection": current_subsection,
            "subsection_num": subsection_num,
        })

    return result


def build_filename(page: dict) -> str:
    section_slug = slugify(page["section"])
    name_slug = slugify(page["title"])

    if page["subsection"] and page["subsection"] != page["title"]:
        sub_num = str(page["subsection_num"]).zfill(2)
        sub_slug = slugify(page["subsection"])
        return f"{section_slug}___{sub_num}-{sub_slug}___{name_slug}.md"

    return f"{section_slug}___00___{name_slug}.md"


def download_markdown(slug: str) -> str:
    url = f"{BASE_URL}/{slug}.md"
    return fetch_url(url)


def sync():
    print(f"Fetching sidebar from {BASE_URL} ...")
    page_html = fetch_url(BASE_URL)

    pages = parse_sidebar(page_html)
    print(f"Found {len(pages)} pages in sidebar")

    pages = detect_subsections(pages)

    OUTPUT_DIR.mkdir(parents=True, exist_ok=True)

    expected_files: set[str] = set()
    downloaded = 0
    errors = 0

    for i, page in enumerate(pages, 1):
        filename = build_filename(page)
        expected_files.add(filename)
        filepath = OUTPUT_DIR / filename

        progress = f"[{i}/{len(pages)}]"
        print(
            f"{progress} {page['section']} > "
            f"{page['title']} -> {filename}"
        )

        try:
            md_content = download_markdown(page["slug"])
            filepath.write_text(md_content, encoding="utf-8")
            downloaded += 1
        except HTTPError as e:
            print(
                f"  WARNING: HTTP {e.code} for {page['slug']}",
                file=sys.stderr,
            )
            errors += 1
        except URLError as e:
            print(
                f"  WARNING: Network error for {page['slug']}: {e}",
                file=sys.stderr,
            )
            errors += 1

        time.sleep(REQUEST_DELAY)

    # Remove files that no longer exist online
    removed = 0
    for existing_file in OUTPUT_DIR.glob("*.md"):
        if existing_file.name not in expected_files:
            print(f"REMOVING outdated: {existing_file.name}")
            existing_file.unlink()
            removed += 1

    print(f"\nDone: {downloaded} downloaded, "
          f"{removed} removed, {errors} errors")


if __name__ == "__main__":
    sync()
