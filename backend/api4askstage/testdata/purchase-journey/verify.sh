#!/bin/sh
# Usage: verify.sh <Paymentus backend directory> <sneat-core-modules directory>
set -eu
if [ "$#" -ne 2 ]; then
  echo "Pass the Paymentus backend and core modules checkout paths." >&2
  exit 2
fi
payments=$(cd "$1" && pwd)
core=$(cd "$2" && pwd)
fixture=$(cd "$(dirname "$0")" && pwd)
backend=$(cd "$fixture/../../.." && pwd)
temp=$(mktemp -d)
trap 'rm -f "$temp/verify.mod" "$temp/verify.sum" "$temp/overlay.json"; rmdir "$temp"' EXIT
cp "$backend/go.mod" "$temp/verify.mod"
cp "$backend/go.sum" "$temp/verify.sum"
cd "$backend"
go mod edit -modfile="$temp/verify.mod" \
  -require=github.com/sneat-co/paymentus/backend@v0.0.0 \
  -replace="github.com/sneat-co/paymentus/backend=$payments" \
  -require=github.com/sneat-co/sneat-core-modules@v0.0.0 \
  -replace="github.com/sneat-co/sneat-core-modules=$core"
python3 - "$fixture" "$backend" "$temp/overlay.json" <<'PY'
import json
import pathlib
import sys
fixture, backend, output = map(pathlib.Path, sys.argv[1:])
output.write_text(json.dumps({"Replace": {str(backend / "api4askstage" / source.name): str(source) for source in fixture.glob("*_test.go")}}))
PY
wb run -- go test -count=1 -race -v -mod=mod -modfile="$temp/verify.mod" \
  -overlay="$temp/overlay.json" ./api4askstage -run '^TestOrganizerPaymentJourney$'
