"""Add fork strings to a clean checkout of the pinned translation catalog."""
import json
import sys
from pathlib import Path

def unique(pairs):
    result = dict(pairs)
    if len(result) != len(pairs):
        raise ValueError("Duplicate catalog keys")
    return result


target = Path(sys.argv[1]) / "catalog/en.arb"
catalog = json.loads(target.read_text(), object_pairs_hook=unique)
labels = json.loads(Path(__file__).with_name("en.json").read_text(), object_pairs_hook=unique)
for name, text in labels.items():
    key = "web.admin.playbackPolicy." + name
    if key in catalog or "@" + key in catalog:
        raise SystemExit(f"Check existing key {key} before merging")
    catalog[key] = text
    catalog["@" + key] = {
        "description": "Web administrator playback policy controls and session diagnostics. " + text,
        "x-platforms": ["web"],
    }
target.write_text(json.dumps(catalog, ensure_ascii=False, indent=2))
