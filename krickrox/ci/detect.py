#!/usr/bin/env python3
"""Select a release from public upstream latest and the current fork metadata."""
import hashlib
import json
import os
import re
from pathlib import Path

from image import Registry, SHA, require

UPSTREAM = "https://github.com/Silo-Server/silo-server"
FORK = "https://github.com/jackster1209/krickrox"
REVISION = re.compile(r"[0-9a-f]{40}")
FIRST_RELEASE_UPSTREAM = "c010f9d0b48cd1f3ddeed5a87b2025028640d1c1"


def selection(up, current, fork, rebuild=False):
    require(REVISION.fullmatch(fork), "Invalid fork revision")
    require(
        all(SHA.fullmatch(value) for value in (
            up["digest"], up["amd64_digest"], current["digest"]
        )),
        "Unexpected manifest pointer",
    )
    labels = up["labels"]
    require(labels.get("org.opencontainers.image.source", "").casefold() == UPSTREAM.casefold(),
            "Unexpected upstream OCI source")
    require(current["labels"].get("org.opencontainers.image.source", "") == FORK,
            "Unexpected KrickRox OCI source")
    revision = labels.get("org.opencontainers.image.revision", "")
    require(REVISION.fullmatch(revision), "Upstream image has no pinned source commit")
    previous = current["labels"].get("io.krickrox.upstream.digest", "")
    previous_revision = current["labels"].get("io.krickrox.upstream.revision", FIRST_RELEASE_UPSTREAM)
    require(not previous or SHA.fullmatch(previous), "Invalid prior upstream digest label")
    require(REVISION.fullmatch(previous_revision), "Invalid prior upstream revision label")
    known_unchanged = (previous == up["digest"]) if previous else (revision == previous_revision)
    key = hashlib.sha256(f"{fork}\n{up['digest']}\n".encode()).hexdigest()[:24]
    version = f"auto-{key}"
    return {
        "changed": "true" if rebuild or not known_unchanged else "false",
        "upstream_rev": revision,
        "upstream_digest": up["digest"],
        "upstream_amd64": up["amd64_digest"],
        "previous_upstream_rev": previous_revision,
        "before_digest": current["digest"],
        "version": version,
        "source_ref": f"refs/heads/source/{version}",
    }


if __name__ == "__main__":
    up = Registry("silo-server/silo-server").inspect("latest")
    current = Registry("jackster1209/krickrox").inspect("latest")
    result = selection(up, current, os.environ["GITHUB_SHA"], os.environ.get("REBUILD") == "true")
    with Path(os.environ["GITHUB_OUTPUT"]).open("a") as output:
        for name, value in result.items():
            print(f"{name}={value}", file=output)
    print(json.dumps(result, sort_keys=True))
