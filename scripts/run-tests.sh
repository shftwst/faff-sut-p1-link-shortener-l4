#!/usr/bin/env bash
# Full acceptance harness: bring the docker-compose stack up, run the unit and
# integration suites, run the container-lifecycle scenarios (api-restart
# persistence, PORT-honoured, missing-DATABASE_URL exit), then tear down.
#
# Every scenario in the spec's ## Scenarios section is exercised here or in the
# Go suites this script invokes. Exits non-zero on the first failure.
set -euo pipefail

PROJECT=linkshortener
NETWORK="${PROJECT}_default"
API_IMAGE=linkshortener-api:local
GOIMG=golang:1.22
CURLIMG=curlimages/curl:8.10.1

# Repo root = parent of this script's dir.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

DB_URL='postgres://linkshortener:devpassword@db:5432/linkshortener?sslmode=disable'

log()  { printf '\n=== %s ===\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

cleanup() {
  docker rm -f "${PROJECT}_porttest" >/dev/null 2>&1 || true
  docker compose -p "$PROJECT" down -v --remove-orphans >/dev/null 2>&1 || true
}
trap cleanup EXIT

log "compose up --build"
docker compose -p "$PROJECT" up -d --build

log "wait for api healthy"
deadline=$(( $(date +%s) + 90 ))
until [ "$(docker inspect -f '{{.State.Health.Status}}' "$(docker compose -p "$PROJECT" ps -q api)" 2>/dev/null || echo starting)" = "healthy" ]; do
  [ "$(date +%s)" -ge "$deadline" ] && fail "api did not become healthy within 90s"
  sleep 2
done
echo "api healthy"

log "unit tests (pure packages)"
docker run --rm -v "$ROOT":/src -w /src "$GOIMG" \
  go test ./internal/code/... ./internal/dsn/... \
  || fail "unit tests"

log "integration tests (on the compose network)"
docker run --rm --network "$NETWORK" \
  -e API_BASE_URL='http://api:8080' \
  -e DATABASE_URL="$DB_URL" \
  -v "$ROOT":/src -w /src "$GOIMG" \
  go test -tags integration ./test/... \
  || fail "integration tests"

# ---- Scenario: api-restart persistence -----------------------------------
log "scenario: api-restart persistence"
curl_net() { docker run --rm --network "$NETWORK" "$CURLIMG" "$@"; }

MINT_JSON="$(curl_net -s -X POST -H 'Content-Type: application/json' \
  -d '{"url":"https://persist.example.com/keep"}' http://api:8080/shorten)"
CODE="$(printf '%s' "$MINT_JSON" | sed -n 's/.*"code":"\([0-9A-Za-z]\{7\}\)".*/\1/p')"
[ -n "$CODE" ] || fail "could not mint a code (got: $MINT_JSON)"
echo "minted $CODE before restart"

docker compose -p "$PROJECT" restart api
# wait healthy again
deadline=$(( $(date +%s) + 90 ))
until [ "$(docker inspect -f '{{.State.Health.Status}}' "$(docker compose -p "$PROJECT" ps -q api)" 2>/dev/null || echo starting)" = "healthy" ]; do
  [ "$(date +%s)" -ge "$deadline" ] && fail "api did not become healthy after restart"
  sleep 2
done

RESOLVE="$(curl_net -s -o /dev/null -w '%{http_code} %{redirect_url}' http://api:8080/"$CODE")"
echo "after restart: $RESOLVE"
[ "$RESOLVE" = "302 https://persist.example.com/keep" ] \
  || fail "post-restart resolve = '$RESOLVE', want '302 https://persist.example.com/keep'"

# ---- Scenario: PORT honoured (9090 answers, nothing on 8080) --------------
log "scenario: PORT honoured (PORT=9090)"
docker rm -f "${PROJECT}_porttest" >/dev/null 2>&1 || true
docker run -d --name "${PROJECT}_porttest" --network "$NETWORK" \
  -e PORT=9090 -e DATABASE_URL="$DB_URL" "$API_IMAGE" >/dev/null
# give it a moment to bind + migrate
sleep 5
# The binary's own probe reads PORT from its env; 9090 must answer 200 -> exit 0.
docker exec "${PROJECT}_porttest" /api -healthcheck \
  || fail "healthcheck against PORT=9090 failed (expected 200)"
# Overriding PORT=8080 for the probe must fail — nothing bound there.
if docker exec -e PORT=8080 "${PROJECT}_porttest" /api -healthcheck; then
  fail "something answered on 8080 though PORT=9090 was configured"
fi
echo "PORT=9090 honoured; 8080 silent"
docker rm -f "${PROJECT}_porttest" >/dev/null 2>&1 || true

# ---- Scenario: missing DATABASE_URL -> non-zero exit ----------------------
log "scenario: missing DATABASE_URL exits non-zero"
set +e
docker run --rm -e PORT=8080 "$API_IMAGE" >/tmp/missing_db.log 2>&1
RC=$?
set -e
echo "exit code with no DATABASE_URL: $RC"
[ "$RC" -ne 0 ] || fail "process exited 0 with DATABASE_URL unset (want non-zero)"

log "ALL SCENARIOS PASSED"
