#!/bin/sh
set -eu
cd "$(dirname "$0")"/..
export ORBIT_FIXTURE_LOG="$(mktemp)"
(cd cloud && exec node test/integration.mjs --fixture) >"$ORBIT_FIXTURE_LOG" 2>&1 &
mock=$!
trap 'kill "$mock" 2>/dev/null || true; rm -f "$ORBIT_FIXTURE_LOG"' EXIT
i=0
until grep -q READY "$ORBIT_FIXTURE_LOG";do
 i=$((i+1));if [ "$i" -gt 30 ];then echo "Local test Worker failed to start"; exit 1;fi
 sleep 1
done
export NO_PROXY=127.0.0.1
go test -mod=vendor -run '^TestWorker(Clients|OrbitPass)$' -count=1 -v .
