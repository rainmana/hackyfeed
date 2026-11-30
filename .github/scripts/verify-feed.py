"""Check the built Pages artifact against its recovery catalog before upload."""

import hashlib
import json
from pathlib import Path
import sys
from urllib.parse import unquote
import xml.etree.ElementTree as ET


def verify(directory, base_url):
    raw = (directory / "catalog.jsonl").read_bytes()
    manifest = json.loads((directory / "catalog.manifest.json").read_bytes())
    count = sum(bool(line.strip()) for line in raw.splitlines())
    if (manifest["schema_version"] != 1 or manifest["records"] != count
            or manifest["sha256"] != hashlib.sha256(raw).hexdigest()):
        raise ValueError("Published catalog does not match its manifest")

    channel = ET.parse(directory / "feed.xml").find("channel")
    if channel is None or channel.findtext("link") != base_url:
        raise ValueError(f"RSS channel has the wrong base URL (expected {base_url})")
    items = channel.findall("item")
    if len(items) != min(50, count):
        raise ValueError(f"RSS has {len(items)} items for {count} catalog entries")
    links = set()
    for item in items:
        link = item.findtext("link", "")
        if (not link.startswith(base_url + "tools/") or link in links
                or item.findtext("guid") != link):
            raise ValueError(f"Invalid or duplicate RSS item URL: {link}")
        page = directory / unquote(link[len(base_url):]) / "index.html"
        if not page.is_file():
            raise ValueError(f"RSS item has no rendered page: {link}")
        links.add(link)
    print(f"Verified {count} catalog entries and {len(items)} RSS items for {base_url}")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), sys.argv[2])
