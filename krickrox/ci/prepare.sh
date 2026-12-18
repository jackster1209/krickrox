#!/usr/bin/env bash
# Materialize a detached, reproducible release from immutable inputs.
set -euo pipefail
: "${FORK_SHA:?}" "${UPSTREAM_REV:?}" "${UPSTREAM_DIGEST:?}" "${UPSTREAM_AMD64:?}" "${PREVIOUS_UPSTREAM_REV:=}" "${SOURCE_REF:?}"
control=${1:?control directory}
checkout=${2:?checkout}
out=${3:?new evidence directory}
git check-ref-format "$SOURCE_REF"
[[ "$SOURCE_REF" == refs/heads/source/auto-* ]]
for rev in "$FORK_SHA" "$UPSTREAM_REV"; do [[ "$rev" =~ ^[0-9a-f]{40}$ ]]; done
for digest in "$UPSTREAM_DIGEST" "$UPSTREAM_AMD64"; do [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; done
[[ "$FORK_SHA" != "$UPSTREAM_REV" ]]
git init -q "$checkout"
git -C "$checkout" remote add krickrox https://github.com/jackster1209/krickrox.git
git -C "$checkout" remote add upstream https://github.com/Silo-Server/silo-server.git
git -C "$checkout" fetch --no-tags krickrox "$FORK_SHA"
git -C "$checkout" fetch --no-tags upstream refs/heads/main:refs/remotes/upstream/main
cd "$checkout"
git checkout -q --detach "$FORK_SHA"
git merge-base --is-ancestor "$UPSTREAM_REV" refs/remotes/upstream/main || {
  echo "::error::The image revision is not on upstream main."; exit 1;
}
fork_upstream="$(git merge-base "$FORK_SHA" refs/remotes/upstream/main)"
git merge-base --is-ancestor "$fork_upstream" "$UPSTREAM_REV" || {
  echo "::error::Upstream latest is behind or diverged from the fork's upstream base. Not publishing."; exit 1;
}
if [[ -n "$PREVIOUS_UPSTREAM_REV" ]]; then
  [[ "$PREVIOUS_UPSTREAM_REV" =~ ^[0-9a-f]{40}$ ]]
  git merge-base --is-ancestor "$PREVIOUS_UPSTREAM_REV" "$UPSTREAM_REV" || {
    echo "::error::Upstream latest rolled back or left published history. Not publishing."; exit 1;
  }
fi
export GIT_AUTHOR_NAME="KrickRox build" GIT_COMMITTER_NAME="KrickRox build"
export GIT_AUTHOR_EMAIL=build@krickrox.invalid GIT_COMMITTER_EMAIL=build@krickrox.invalid
export GIT_AUTHOR_DATE="$(git show -s --format=%cI "$UPSTREAM_REV")"
export GIT_COMMITTER_DATE="$GIT_AUTHOR_DATE"
if ! git merge-base --is-ancestor "$UPSTREAM_REV" "$FORK_SHA"; then
  if ! git merge --no-commit --no-ff "$UPSTREAM_REV"; then
    git diff --name-only --diff-filter=U
    echo "::error::Upstream merge conflicts with KrickRox. Refresh on a separate branch; latest did not move."
    exit 1
  fi
  # Running code is merged; workflow definitions remain those reviewed on fork main.
  git restore --source="$FORK_SHA" --staged --worktree -- .github/workflows
  git -c commit.gpgSign=false commit -qm "Stage upstream image revision $UPSTREAM_REV"
fi
# Pin the reviewed patch runner and content from fork main; upstream must not
# supply/rewrite release tooling or silently replace the downstream series.
git diff --quiet "$FORK_SHA" HEAD -- krickrox || {
  echo "::error::Downstream patch or release tooling changed during upstream integration."; exit 1;
}
diff -u \
  <(LC_ALL=C sort krickrox/patches/series) \
  <(find krickrox/patches -maxdepth 1 -type f -name '*.patch' -printf '%f\n' | LC_ALL=C sort) || {
  echo "::error::Every maintained patch must be declared in series."; exit 1;
}
./krickrox/playback archive --profile full --upstream "$UPSTREAM_REV" --output "$out"
( cd "$out"; printf '%s  source.tar\n' "$(jq -er .archive_sha256 source.json)" | sha256sum -c - )
rm -- "$out/source.tar"
patched="$(jq -er .commit "$out/source.json")"
git checkout -q --detach "$patched"
git apply --check --index --whitespace=error-all "$control/source-offer.patch"
git apply --index --whitespace=error-all "$control/source-offer.patch"
ffmpeg_version="$(sed -nE 's/^ARG SILO_FFMPEG_VERSION=([0-9A-Za-z_.-]+)$/\1/p' Dockerfile)"
[[ "$ffmpeg_version" =~ ^[0-9][0-9A-Za-z_.-]+$ ]]
test -n "$(git ls-remote https://github.com/Silo-Server/silo-ffmpeg.git "refs/tags/v$ffmpeg_version")"
jq --arg ffmpeg "$ffmpeg_version" --arg fork "$FORK_SHA" --arg digest "$UPSTREAM_DIGEST" --arg amd64 "$UPSTREAM_AMD64" \
   --arg ref "$SOURCE_REF" \
   '. + {fork_revision:$fork, upstream_image:"ghcr.io/silo-server/silo-server", upstream_image_digest:$digest, upstream_amd64_digest:$amd64, source_ref:$ref, bundled_ffmpeg_version:$ffmpeg}' \
   "$out/source.json" > krickrox/release/playback-source.json
python3 - "$SOURCE_REF" "$ffmpeg_version" <<'PY'
from pathlib import Path
import sys

path = Path("web/public/krickrox-source.html")
text = path.read_text()
old = "source/dbc00c2859d7-amd64-v1"
if text.count(old) != 2:
    raise SystemExit("Unexpected source-offer template")
path.write_text(text.replace(old, sys.argv[1].removeprefix("refs/heads/"))
                .replace("v8.1.3-silo7", "v" + sys.argv[2]))
readme = Path("krickrox/release/README.md")
readme.write_text(readme.read_text().replace("v8.1.3-silo7", "v" + sys.argv[2]))
build = Path("krickrox/release/build-amd64.sh")
text = build.read_text()
anchor = 'docker buildx build --load '
if text.count(anchor) != 1:
    raise SystemExit("Unexpected release build script")
text = text.replace(anchor, """upstream_digest=$(python3 -c 'import json; print(json.load(open("krickrox/release/playback-source.json"))["upstream_image_digest"])')
upstream_revision=$(python3 -c 'import json; print(json.load(open("krickrox/release/playback-source.json"))["upstream"])')
fork_revision=$(python3 -c 'import json; print(json.load(open("krickrox/release/playback-source.json"))["fork_revision"])')
""" + anchor)
tag = '  --tag "$image" .'
if text.count(tag) != 1:
    raise SystemExit("Unexpected tag line in build script")
slash = " " + chr(92) + chr(10)
labels = "".join(
    f'  --label "io.krickrox.{name}=${var}"' + slash
    for name, var in [
        ("upstream.digest", "upstream_digest"),
        ("upstream.revision", "upstream_revision"),
        ("fork.revision", "fork_revision"),
    ]
)
build.write_text(text.replace(tag, labels + tag))

PY
git add krickrox/release/playback-source.json krickrox/release/build-amd64.sh krickrox/release/README.md web/public/krickrox-source.html
git diff --cached --check
git -c commit.gpgSign=false commit -qm "Prepare KrickRox AMD64 corresponding source"
git rev-parse HEAD > "$out/release-sha"
git rev-parse 'HEAD^{tree}' > "$out/release-tree"
