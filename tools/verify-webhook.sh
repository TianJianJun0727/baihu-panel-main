#!/usr/bin/env bash
# Run from an actual patched Baihu checkout. No commit/push and no weakened test gates.
set -euo pipefail
ROOT="$(git rev-parse --show-toplevel)"
cd "$ROOT"
for cmd in go node python3; do command -v "$cmd" >/dev/null || { echo "Missing: $cmd" >&2; exit 1; }; done
export BH_WEBHOOK_ENABLED=false
export BH_SQLITE_SYNCHRONOUS=NORMAL
export BH_WEBHOOK_RESUME_AFTER_RESTORE=false
python3 - "$(go env GOVERSION)" <<'PY'
import re,sys
v=re.search(r'go(\d+)\.(\d+)',sys.argv[1])
if not v or tuple(map(int,v.groups()))<(1,26):
    raise SystemExit('Baihu baseline requires Go 1.26+. Install the toolchain first; do not edit go.mod to bypass it.')
PY
if [[ -f web/pnpm-lock.yaml ]]; then
  command -v pnpm >/dev/null || { echo 'pnpm required by the repository lockfile' >&2; exit 1; }
  (cd web && pnpm install --frozen-lockfile && pnpm run build)
elif [[ -f web/package-lock.json ]]; then
  (cd web && npm ci && npm run build)
else
  echo 'No supported web lockfile; inspect the upstream package-manager workflow. Refusing unlocked dependency resolution.' >&2
  exit 1
fi
go test -race -count=1 ./internal/webhook ./internal/services/webhook ./internal/executor ./internal/controllers ./internal/middleware ./internal/database
go test ./...
go build ./...
git diff --check
printf '\nBuild/unit-test gates passed. Browser E2E, lifecycle/restore acceptance and deployment review are still required.\n'
