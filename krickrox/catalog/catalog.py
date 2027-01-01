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
upcoming = "--upcoming" in sys.argv[2:]
directory = Path(__file__).parent
if upcoming:
    directory = directory / "upcoming"
prefix = "web.admin.upcomingRequests." if upcoming else "web.admin.playbackPolicy."
description = ("Web administrator request queue release estimates. " if upcoming else
               "Web administrator playback policy controls and session diagnostics. ")
if "--engine" in sys.argv[2:]:
    if upcoming:
        raise SystemExit("Select one catalog per extraction")
    directory = directory / "engine"
    prefix = "web.admin.playbackEngine."
    description = "Web administrator playback engine. "
labels = json.loads((directory / "en.json").read_text(), object_pairs_hook=unique)
for name, text in labels.items():
    key = prefix + name
    if key in catalog or "@" + key in catalog:
        raise SystemExit(f"Check existing key {key} before merging")
    catalog[key] = text
    catalog["@" + key] = {
        "description": description + text,
        "x-platforms": ["web"],
    }
target.write_text(json.dumps(catalog, ensure_ascii=False, indent=2))
