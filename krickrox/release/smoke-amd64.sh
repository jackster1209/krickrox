#!/bin/sh
# Test with an isolated database; never use credentials or mounts from a stack.
set -eu
image=${1:?usage: sh krickrox/release/smoke-amd64.sh IMAGE_TAG}
suffix="krickrox-smoke-$$"
db="$suffix-db"
app="$suffix-app"
cleanup() {
  docker rm -f -v "$app" "$db" >/dev/null 2>&1 || true
  docker network rm "$suffix" >/dev/null 2>&1 || true
}
trap cleanup EXIT
docker network create "$suffix" >/dev/null
docker run -d --name "$db" --network "$suffix" \
  -e POSTGRES_DB=smoke -e POSTGRES_USER=smoke -e POSTGRES_PASSWORD=smoke-local-only \
  pgvector/pgvector:pg18 postgres -c shared_preload_libraries=pg_stat_statements >/dev/null
ready=0
for n in $(seq 1 90); do
  if docker exec "$db" pg_isready -U smoke -d smoke -h 127.0.0.1 >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
[ "$ready" -eq 1 ] || { docker logs "$db"; exit 1; }

docker run -d --name "$app" --network "$suffix" -p 127.0.0.1::8080 \
  -e "DATABASE_URL=postgres://smoke:smoke-local-only@$db:5432/smoke?sslmode=disable" \
  -e SECRET_KEY=krickrox-disposable-ci-only-key-1234567890 -e SILO_SYNC_ENABLED=false \
  "$image" >/dev/null
base="http://$(docker port "$app" 8080/tcp)"
ready=0
for n in $(seq 1 180); do
  if curl -fsS --max-time 3 "$base/api/v1/health" >/dev/null 2>&1; then
    ready=1
    break
  fi
  test "$(docker inspect -f '{{.State.Running}}' "$app")" = true || break
  sleep 2
done
[ "$ready" -eq 1 ] || { docker logs --tail 120 "$app"; exit 1; }
curl -fsS "$base/" | grep -F '<title>KrickRox</title>'
curl -fsS "$base/krickrox-source.html" | grep -F 'Download the corresponding KrickRox source'
test "$(docker exec "$db" psql -U smoke -d smoke -tAc 'select count(*) from goose_db_version where version_id = 20261214022924 and is_applied')" = 1
test "$(docker exec "$db" psql -U smoke -d smoke -tAc 'select count(*) from goose_db_version where version_id = 20261230181005 and is_applied')" = 1
test "$(docker exec "$db" psql -U smoke -d smoke -tAc 'select count(*) from goose_db_version where version_id = 20270101070337 and is_applied')" = 1
test "$(docker exec "$db" psql -U smoke -d smoke -tAc 'select count(*) from playback_engine where singleton and not enabled and generation = 0')" = 1
docker exec "$db" psql -U smoke -d smoke -v ON_ERROR_STOP=1 -c 'SELECT request_id FROM krickrox_request_release LIMIT 0' >/dev/null
docker exec "$app" sh -ec '
  for notice in LICENSE NOTICE THIRD_PARTY_NOTICES TRADEMARK ARTWORK playback-source.json; do
    test -s /usr/share/doc/krickrox/"$notice"
  done
  ffmpeg -version >/dev/null
  ffprobe -version >/dev/null
'
printf '%s\n' 'Verified integrated startup, policy, release and disabled engine migrations, branded shell, public source-offer route, shipped notices, ffmpeg and ffprobe.'
