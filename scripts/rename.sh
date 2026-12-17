#!/usr/bin/env bash
#
# Rename this starter to a new product.
#
# Usage:
#   ./scripts/rename.sh <new-module-path> [new-db-name]
#
# Examples:
#   ./scripts/rename.sh github.com/FactualTechAthereusUS/myproduct
#   ./scripts/rename.sh github.com/FactualTechAthereusUS/myproduct myproduct_db
#
# What it does:
#   1. Replaces the module path in go.mod
#   2. Replaces every import of the old module path in *.go files
#   3. (Optionally) updates the default DB_NAME in .env.example and config.go
#
# After running:
#   - Run `go mod tidy`
#   - Run `sqlc generate` (creates internal/db/)
#   - Copy .env.example to .env and fill in real values
#   - Delete this script and the .git directory if you cloned the starter
#     and want a fresh git history: rm -rf .git && git init

set -euo pipefail

OLD_MODULE="github.com/FactualTechAthereusUS/open-telehealth"
OLD_DB_NAME="app_db"

if [ $# -lt 1 ]; then
  echo "Usage: $0 <new-module-path> [new-db-name]"
  echo "Example: $0 github.com/FactualTechAthereusUS/myproduct myproduct_db"
  exit 1
fi

NEW_MODULE="$1"
NEW_DB_NAME="${2:-}"

echo ">> Renaming module: $OLD_MODULE  ->  $NEW_MODULE"

# 1. Update go.mod
if [ -f go.mod ]; then
  # macOS sed needs '' after -i; GNU sed doesn't. Detect once.
  if [[ "$OSTYPE" == "darwin"* ]]; then
    SED_INPLACE=(sed -i '')
  else
    SED_INPLACE=(sed -i)
  fi

  "${SED_INPLACE[@]}" "s|^module ${OLD_MODULE}|module ${NEW_MODULE}|" go.mod
  echo "   updated go.mod"
fi

# 2. Update every import in *.go files
echo ">> Rewriting imports in *.go files..."
# shellcheck disable=SC2046
grep -rl "${OLD_MODULE}" --include='*.go' . 2>/dev/null \
  | xargs -I{} "${SED_INPLACE[@]}" "s|${OLD_MODULE}|${NEW_MODULE}|g" {}
echo "   done"

# 3. Optional: update DB name
if [ -n "${NEW_DB_NAME}" ]; then
  echo ">> Renaming DB: ${OLD_DB_NAME}  ->  ${NEW_DB_NAME}"
  if [ -f .env.example ]; then
    "${SED_INPLACE[@]}" "s|DB_NAME=${OLD_DB_NAME}|DB_NAME=${NEW_DB_NAME}|" .env.example
    echo "   updated .env.example"
  fi
  if [ -f internal/config/config.go ]; then
    "${SED_INPLACE[@]}" "s|\"${OLD_DB_NAME}\"|\"${NEW_DB_NAME}\"|" internal/config/config.go
    echo "   updated internal/config/config.go default"
  fi
fi

echo ""
echo "Done. Next steps:"
echo "   1. go mod tidy"
echo "   2. sqlc generate     # creates internal/db/"
echo "   3. cp .env.example .env  # fill in real values"
echo "   4. (optional) rm -rf .git && git init   # fresh git history"
echo "   5. (optional) rm scripts/rename.sh      # one-shot script"
