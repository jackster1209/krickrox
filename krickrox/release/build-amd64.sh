#!/bin/sh
# Build the already-patched source snapshot, not an unmodified fork checkout.
set -eu
repository=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$repository"
image=${1:?usage: sh krickrox/release/build-amd64.sh IMAGE_TAG [SOURCE_COMMIT]}
revision=${2:-$(git rev-parse HEAD)}
case "$revision" in
  *[!0123456789abcdef]*|'') echo 'Expected a full source commit SHA' >&2; exit 1;;
esac
[ "${#revision}" -eq 40 ]
[ -f internal/playback/admin_policy.go ]
[ -f internal/playback/copy_policy.go ]
[ -f internal/api/handlers/playback_bandwidth_policy.go ]
[ -f internal/requests/release_refresh.go ]
[ -f internal/playback/engine/resolver.go ]
[ -f migrations/sql/20270101070337_krickrox_playback_engine.sql ]
[ -f migrations/sql/20261230181005_krickrox_request_release.sql ]
grep -qx 'const HasHEVCPolicy = true' internal/playback/policy_hevc.go
grep -qx 'const HasBandwidthPolicy = true' internal/playback/policy_bandwidth.go
test -f web/public/krickrox-source.html
upstream_digest=$(python3 -c 'import json; print(json.load(open("krickrox/release/playback-source.json"))["upstream_image_digest"])')
upstream_revision=$(python3 -c 'import json; print(json.load(open("krickrox/release/playback-source.json"))["upstream"])')
fork_revision=$(python3 -c 'import json; print(json.load(open("krickrox/release/playback-source.json"))["fork_revision"])')
docker buildx build --load --provenance=false --platform linux/amd64 \
  --build-arg "BUILD_REVISION=$revision" \
  --label org.opencontainers.image.title=KrickRox \
  --label org.opencontainers.image.description="Independent downstream of Silo Server; exact source https://github.com/jackster1209/krickrox/tree/$revision" \
  --label org.opencontainers.image.source=https://github.com/jackster1209/krickrox \
  --label org.opencontainers.image.licenses=AGPL-3.0-or-later \
  --label "org.opencontainers.image.revision=$revision" \
  --label "io.krickrox.upstream.digest=$upstream_digest" \
  --label "io.krickrox.upstream.revision=$upstream_revision" \
  --label "io.krickrox.fork.revision=$fork_revision" \
  --tag "$image" .
