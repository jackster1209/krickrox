#!/usr/bin/env bash
set -euo pipefail
: "${REGISTRY_TOKEN:?}" "${SOURCE_REF:?}" "${VERSION:?}" "${UPSTREAM_DIGEST:?}" "${UPSTREAM_REV:?}" "${FORK_SHA:?}"
control=${1:?control directory}
checkout=${2:?source checkout}
remote=https://github.com/jackster1209/krickrox.git
image=ghcr.io/jackster1209/krickrox
cd "$checkout"
source="$(git rev-parse HEAD)"
[[ "$SOURCE_REF" == "refs/heads/source/$VERSION" && "$VERSION" =~ ^auto-[0-9a-f]{24}$ ]]
bash "$control/guard.sh" "$control"
existing="$(git ls-remote "$remote" "$SOURCE_REF" | cut -f1)"
if [[ -n "$existing" ]]; then
  [[ "$existing" == "$source" ]] || { echo "::error::Source ref exists with a different commit."; exit 1; }
else
  credential="$(printf 'x-access-token:%s' "$REGISTRY_TOKEN" | base64 -w0)"
  echo "::add-mask::$credential"
  git -c "http.extraHeader=Authorization: Basic $credential" push \
    --force-with-lease="$SOURCE_REF:" "$remote" "$source:$SOURCE_REF"
  unset credential
fi
[[ "$(git ls-remote "$remote" "$SOURCE_REF" | cut -f1)" == "$source" ]]
curl --retry 4 --retry-all-errors -fsSL \
  "https://raw.githubusercontent.com/jackster1209/krickrox/$source/krickrox/release/playback-source.json" \
  | cmp - krickrox/release/playback-source.json
archive="$(mktemp)"
export DOCKER_CONFIG="$(mktemp -d)"
trap 'docker logout ghcr.io >/dev/null 2>&1 || true; rm -f "$archive"; rm -rf "$DOCKER_CONFIG"' EXIT
curl --retry 3 --retry-all-errors --max-time 300 -fsSL \
  "https://github.com/jackster1209/krickrox/archive/$SOURCE_REF.tar.gz" -o "$archive"
gzip -t "$archive"
tar -tzf "$archive" > "$archive.files"
grep -E '/krickrox/release/build-amd64.sh$' "$archive.files"
grep -E '/krickrox/release/playback-source.json$' "$archive.files"
rm -f "$archive.files" "$archive"

validate_version() {
  python3 "$control/image.py" jackster1209/krickrox "$VERSION" | jq -er \
    --arg source "$source" --arg up "$UPSTREAM_DIGEST" --arg fork "$FORK_SHA" '
      select(.labels["org.opencontainers.image.revision"] == $source
        and .labels["io.krickrox.upstream.digest"] == $up
        and .labels["io.krickrox.fork.revision"] == $fork) | .digest'
}

# An earlier run can leave a tested version tag without promoting it. Reuse it
# without overwriting it, but recheck the exact artifact before promotion.
if docker manifest inspect "$image:$VERSION" >/dev/null 2>&1; then
  digest="$(validate_version)"
  docker pull "$image@$digest"
  docker tag "$image@$digest" "$image:$VERSION"
  env -u REGISTRY_TOKEN sh krickrox/release/smoke-amd64.sh "$image:$VERSION"
else
  # An authenticated check also catches a version that is not yet public.
  printf '%s' "$REGISTRY_TOKEN" | docker login ghcr.io -u "$GITHUB_REPOSITORY_OWNER" --password-stdin
  if docker manifest inspect "$image:$VERSION" >/dev/null 2>&1; then
    echo "::error::Candidate tag exists but cannot be verified anonymously. Not overwriting it."
    exit 1
  fi
  docker push "$image:$VERSION"
  digest="$(validate_version)"
fi
bash "$control/guard.sh" "$control"
[[ "$(git ls-remote "$remote" "$SOURCE_REF" | cut -f1)" == "$source" ]]
printf '%s' "$REGISTRY_TOKEN" | docker login ghcr.io -u "$GITHUB_REPOSITORY_OWNER" --password-stdin
docker tag "$image:$VERSION" "$image:latest"
docker push "$image:latest"
[[ "$(python3 "$control/image.py" jackster1209/krickrox latest | jq -er .digest)" == "$digest" ]]
printf 'Verified public KrickRox AMD64: `%s:latest`, digest `%s`, pinned version `%s`, [exact source](https://github.com/jackster1209/krickrox/tree/%s).\n' "$image" "$digest" "$VERSION" "$source" >> "$GITHUB_STEP_SUMMARY"
