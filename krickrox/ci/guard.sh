#!/usr/bin/env bash
set -euo pipefail
: "${FORK_SHA:?}" "${UPSTREAM_DIGEST:?}" "${BEFORE_DIGEST:?}"
control=${1:?control directory}
[[ "$(git ls-remote https://github.com/jackster1209/krickrox.git refs/heads/main | cut -f1)" == "$FORK_SHA" ]] || {
  echo "::error::Fork main advanced. This candidate is stale."; exit 1;
}
[[ "$(python3 "$control/image.py" silo-server/silo-server latest | jq -er .digest)" == "$UPSTREAM_DIGEST" ]] || {
  echo "::error::Upstream latest moved during the build. Will check next time."; exit 1;
}
[[ "$(python3 "$control/image.py" jackster1209/krickrox latest | jq -er .digest)" == "$BEFORE_DIGEST" ]] || {
  echo "::error::KrickRox latest moved during the build. Not overwriting it."; exit 1;
}
