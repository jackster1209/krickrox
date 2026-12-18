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
grep -qx 'const HasHEVCPolicy = true' internal/playback/policy_hevc.go
grep -qx 'const HasBandwidthPolicy = true' internal/playback/policy_bandwidth.go
test -f web/public/krickrox-source.html
docker buildx build --load --provenance=false --platform linux/amd64 \
  --build-arg "BUILD_REVISION=$revision" \
  --label org.opencontainers.image.title=KrickRox \
  --label org.opencontainers.image.description="Independent downstream of Silo Server; exact source https://github.com/jackster1209/krickrox/tree/$revision" \
  --label org.opencontainers.image.source=https://github.com/jackster1209/krickrox \
  --label org.opencontainers.image.licenses=AGPL-3.0-or-later \
  --label "org.opencontainers.image.revision=$revision" \
  --tag "$image" .
