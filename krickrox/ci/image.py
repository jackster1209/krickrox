#!/usr/bin/env python3
"""Inspect a public GHCR tag by digest without running the image."""
import hashlib
import json
import re
import sys
import urllib.parse
import urllib.request

INDEX = (
    "application/vnd.oci.image.index.v1+json",
    "application/vnd.docker.distribution.manifest.list.v2+json",
)
MANIFEST = (
    "application/vnd.oci.image.manifest.v1+json",
    "application/vnd.docker.distribution.manifest.v2+json",
)
SHA = re.compile(r"sha256:[0-9a-f]{64}")
REF = re.compile(r"[A-Za-z0-9_.-]{1,128}|sha256:[0-9a-f]{64}")
REPOSITORIES = {"silo-server/silo-server", "jackster1209/krickrox"}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def sha256(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


def amd64_descriptor(doc):
    images = [
        entry for entry in doc.get("manifests", [])
        if entry.get("platform", {}).get("os") == "linux"
        and entry.get("platform", {}).get("architecture") == "amd64"
    ]
    require(len(images) == 1, "Expected exactly one linux/amd64 image")
    result = images[0].get("digest", "")
    require(SHA.fullmatch(result), "Invalid AMD64 manifest digest")
    return result


class Registry:
    def __init__(self, repository):
        require(repository in REPOSITORIES, "Unexpected public GHCR repository")
        self.repository = repository
        query = urllib.parse.urlencode(
            {"service": "ghcr.io", "scope": f"repository:{repository}:pull"}
        )
        body, _ = self.get(f"https://ghcr.io/token?{query}")
        token = json.loads(body)
        self.token = token.get("token") or token["access_token"]

    @staticmethod
    def get(url, headers=None):
        request = urllib.request.Request(url, headers=headers or {})
        with urllib.request.urlopen(request, timeout=40) as response:
            # Only small OCI metadata is requested. Do not buffer arbitrary blobs.
            content = response.read(8 * 1024 * 1024 + 1)
            require(len(content) <= 8 * 1024 * 1024, "Registry metadata too large")
            return content, response.headers

    def manifest(self, ref, media_types):
        require(REF.fullmatch(ref), "Invalid OCI tag or digest")
        data, headers = self.get(
            f"https://ghcr.io/v2/{self.repository}/manifests/{ref}",
            {"Authorization": f"Bearer {self.token}", "Accept": ", ".join(media_types)},
        )
        digest = headers["Docker-Content-Digest"]
        require(digest == sha256(data), "Manifest digest disagrees with registry bytes")
        if SHA.fullmatch(ref):
            require(ref == digest, "Registry returned the wrong pinned manifest")
        doc = json.loads(data)
        require(doc.get("mediaType") in media_types, "Unsupported manifest type")
        return digest, doc

    def inspect(self, tag):
        digest, doc = self.manifest(tag, INDEX + MANIFEST)
        if doc["mediaType"] in INDEX:
            platform_digest = amd64_descriptor(doc)
            _, doc = self.manifest(platform_digest, MANIFEST)
        else:
            platform_digest = digest
        config = doc.get("config", {}).get("digest", "")
        require(SHA.fullmatch(config), "Invalid image config digest")
        body, _ = self.get(
            f"https://ghcr.io/v2/{self.repository}/blobs/{config}",
            {"Authorization": f"Bearer {self.token}"},
        )
        require(config == sha256(body), "Image config digest mismatch")
        meta = json.loads(body)
        require(
            (meta.get("os"), meta.get("architecture")) == ("linux", "amd64"),
            "Expected linux/amd64 image configuration",
        )
        return {
            "digest": digest,
            "amd64_digest": platform_digest,
            "labels": meta.get("config", {}).get("Labels") or {},
        }


if __name__ == "__main__":
    try:
        if len(sys.argv) != 3:
            raise ValueError("Usage: image.py owner/image tag")
        print(json.dumps(Registry(sys.argv[1]).inspect(sys.argv[2]), sort_keys=True))
    except (OSError, ValueError, KeyError, TypeError) as error:
        sys.exit(f"Registry check failed: {error}")
