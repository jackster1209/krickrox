"""Compose Silo's generated catalogs with the precompiled downstream messages."""
import argparse
import json
from pathlib import Path
import re

PREFIX = "web.admin.playbackPolicy."
ENGINE = "web.admin.playbackEngine."
UPCOMING = "web.admin.upcomingRequests."
TAGS = ("en", "en-XA", "ar-XB")


def unique(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"Duplicate JSON key: {key}")
        result[key] = value
    return result


def messages(text):
    return json.loads(text, object_pairs_hook=unique)


def catalog_labels(catalog, prefix):
    labels = messages((catalog / "en.json").read_text(encoding="utf-8"))
    if not labels or any(not re.fullmatch(r"[a-z][a-zA-Z0-9_]*", key) for key in labels):
        raise ValueError("Invalid downstream labels")
    return {prefix + key: text for key, text in labels.items()}


def extract(catalog, generated, prefix=PREFIX):
    """Save only the appended entries from the official web generator, verbatim."""
    labels = catalog_labels(catalog, prefix)
    first = '  "' + next(iter(labels)) + '":'
    out = catalog / "generated"
    fragments = {}
    for tag in TAGS:
        text = (generated / f"{tag}.json").read_text(encoding="utf-8")
        fragment = "{\n" + text[text.index(first):]
        if messages(fragment).keys() != labels.keys():
            raise ValueError(f"Unexpected generated policy keys in {tag}")
        fragments[out / f"{tag}.json"] = fragment
    if any(path.resolve() != path.absolute() for path in fragments):
        raise ValueError("Refusing to extract through a symlink")
    out.mkdir(exist_ok=True)
    for path, fragment in fragments.items():
        path.write_text(fragment, encoding="utf-8")


def read_target(path):
    if path.resolve() != path.absolute() or not path.is_file():
        raise ValueError(f"Expected a regular file in the checkout: {path}")
    return path.read_text(encoding="utf-8")


def apply_overlay(root, upcoming=False, engine=False):
    updates = {}
    catalog = root / "krickrox/catalog"
    append_catalog(root, catalog, PREFIX, updates)
    if upcoming:
        append_catalog(root, catalog / "upcoming", UPCOMING, updates)
    if engine:
        append_catalog(root, catalog / "engine", ENGINE, updates)
    for path, text in updates.items():
        path.write_text(text, encoding="utf-8")


def append_catalog(root, catalog, prefix, updates):
    locales = root / "web/src/locales"
    labels = catalog_labels(catalog, prefix)
    seen = set()
    for path in sorted(locales.glob("*.json")):
        original = updates[path] if path in updates else read_target(path)
        upstream = messages(original)
        overlap = labels.keys() & upstream.keys()
        if overlap:
            raise ValueError(f"Policy key collision in {path}: {sorted(overlap)}")
        if path.stem not in TAGS:
            continue
        seen.add(path.stem)
        fragment = read_target(catalog / "generated" / path.name)
        extra = messages(fragment)
        if extra.keys() != labels.keys() or not all(extra.values()):
            raise ValueError(f"Incomplete policy catalog for {path}")
        if path.stem == "en":
            english = upstream.keys()
            if extra != {key: [{"type": 0, "value": text}] for key, text in labels.items()}:
                raise ValueError("Regenerate playback policy messages from the English labels")
        # Keep the generator's bytes, including escaped bidi controls and ICU ASTs.
        if not upstream or not original.endswith("\n}\n") or not fragment.startswith("{\n"):
            raise ValueError(f"Unexpected generated JSON layout in {path}")
        updates[path] = original[:-3] + ",\n" + fragment[2:]

    if seen != set(TAGS):
        raise ValueError("Missing English or pseudo-locale catalog")
    path = locales / "keys.ts"
    source = updates[path] if path in updates else read_target(path)
    header = "export type MessageKey =\n"
    if source.count(header) != 1:
        raise ValueError("Unexpected MessageKey declaration")
    start = source.index(header) + len(header)
    end = source.index(";", start)
    members = source[start:end].splitlines()
    if len(members) != len(english) or set(members) != {f'  | "{key}"' for key in english}:
        raise ValueError("MessageKey must match the generated English catalog")
    additions = "".join(f'\n  | "{key}"' for key in labels)
    updates[path] = source[:end] + additions + source[end:]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--extract", type=Path, help="Combined generator output web/src/locales")
    parser.add_argument("--upcoming", action="store_true", help="Include request release messages")
    parser.add_argument("--engine", action="store_true", help="Include playback engine messages")
    args = parser.parse_args()
    if args.extract:
        if args.engine and args.upcoming:
            parser.error("Extract only one catalog at a time")
        if args.engine:
            extract(Path("krickrox/catalog/engine"), args.extract, ENGINE)
        elif args.upcoming:
            extract(Path("krickrox/catalog/upcoming"), args.extract, UPCOMING)
        else:
            extract(Path("krickrox/catalog"), args.extract)
    else:
        apply_overlay(Path.cwd(), args.upcoming, args.engine)
