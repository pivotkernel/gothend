#!/usr/bin/env bash
#
# Stamp out a new service from this template.
#
#   scripts/new.sh <module-path> [service-name]
#
#   scripts/new.sh github.com/acme/billing-svc
#   scripts/new.sh github.com/acme/billing-svc billing
#
# Rewrites the Go module path and every import, then retargets the service name
# used by config defaults, the container image, and local infra.
#
# Every replacement is anchored to a known key rather than done by blind
# find-and-replace, so the script stays safe to re-run after a first rename.

set -euo pipefail

cd "$(dirname "$0")/.."

die() { printf '\033[31merror:\033[0m %s\n' "$1" >&2; exit 1; }
step() { printf '\033[36m  %-22s\033[0m %s\n' "$1" "$2"; }

NEW_MODULE="${1:-}"
[ -n "$NEW_MODULE" ] || die "usage: scripts/new.sh <module-path> [service-name]

  scripts/new.sh github.com/acme/billing-svc
  scripts/new.sh github.com/acme/billing-svc billing"

case "$NEW_MODULE" in
  */*) ;;
  *) die "module path must contain at least one '/': $NEW_MODULE" ;;
esac

# ─── Derive the pieces ────────────────────────────────────────────────────────

HOST="${NEW_MODULE%%/*}"                 # github.com
TAIL="${NEW_MODULE#*/}"                  # acme/billing-svc
NAMESPACE="${TAIL%%/*}"                  # acme
NEW_NAME="${2:-${NEW_MODULE##*/}}"       # billing-svc, or the override

# Service names land in DB identifiers and container names.
case "$NEW_NAME" in
  [a-z]*) ;;
  *) die "service name must start with a lowercase letter: $NEW_NAME" ;;
esac

# GitHub modules publish to ghcr.io; self-hosted forges are their own registry.
if [ "$HOST" = "github.com" ]; then
  REGISTRY="ghcr.io"
else
  REGISTRY="$HOST"
fi

OLD_MODULE=$(awk '/^module /{print $2; exit}' go.mod)
[ -n "$OLD_MODULE" ] || die "could not read module path from go.mod"

# The current service name is whatever APP_NAME currently defaults to — this is
# the one place it is authoritative, which keeps re-runs correct.
OLD_NAME=$(perl -ne 'print $1 and exit if /getEnv\("APP_NAME",\s*"([^"]+)"\)/' internal/config/env.go)
[ -n "$OLD_NAME" ] || die "could not read APP_NAME default from internal/config/env.go"

if [ "$OLD_MODULE" = "$NEW_MODULE" ] && [ "$OLD_NAME" = "$NEW_NAME" ]; then
  die "already set to $NEW_MODULE ($NEW_NAME) — nothing to do"
fi

printf '\n\033[1m%s →\033[0m %s\n\n' "$OLD_NAME" "$NEW_MODULE"
step "module" "$OLD_MODULE → $NEW_MODULE"
step "service name" "$OLD_NAME → $NEW_NAME"
step "image" "$REGISTRY/$NAMESPACE/$NEW_NAME"
echo

# ─── 1. Module path: go.mod + every import ────────────────────────────────────

perl -pi -e "s{^module \Q$OLD_MODULE\E\$}{module $NEW_MODULE}" go.mod

FILES=$(grep -rl --include='*.go' --include='*.proto' --include='gqlgen.yml' -F "$OLD_MODULE" . || true)
if [ -n "$FILES" ]; then
  echo "$FILES" | xargs perl -pi -e "s{\Q$OLD_MODULE\E}{$NEW_MODULE}g"
  step "rewrote imports" "$(echo "$FILES" | wc -l | tr -d ' ') files"
fi

# ─── 2. Config defaults ───────────────────────────────────────────────────────

perl -pi -e "
  s{(getEnv\(\"APP_NAME\",\s*\")[^\"]+}{\${1}$NEW_NAME};
  s{(getEnv\(\"POSTGRESQL_DB_USER\",\s*\")[^\"]+}{\${1}$NEW_NAME};
  s{(getEnv\(\"POSTGRESQL_DB_PASSWORD\",\s*\")[^\"]+}{\${1}$NEW_NAME};
  s{(getEnv\(\"POSTGRESQL_DB_NAME\",\s*\")[^\"]+}{\${1}$NEW_NAME};
" internal/config/env.go
step "config defaults" "internal/config/env.go"

# The repository integration test falls back to the same defaults when the
# POSTGRESQL_DB_* variables are unset.
if [ -f app/repository/base_repository_test.go ]; then
  perl -pi -e "
    s{(env\(\"POSTGRESQL_DB_USER\", \")[^\"]+}{\${1}$NEW_NAME};
    s{(env\(\"POSTGRESQL_DB_PASSWORD\", \")[^\"]+}{\${1}$NEW_NAME};
    s{(env\(\"POSTGRESQL_DB_NAME\", \")[^\"]+}{\${1}$NEW_NAME};
  " app/repository/base_repository_test.go
  step "test defaults" "app/repository/base_repository_test.go"
fi

# ─── 3. Build vars ────────────────────────────────────────────────────────────

perl -pi -e "
  s{^(CI_REGISTRY\s+\?=\s*).*}{\${1}$REGISTRY};
  s{^(CI_PROJECT_NAMESPACE\s+\?=\s*).*}{\${1}$NAMESPACE};
  s{^(CI_PROJECT_NAME\s+\?=\s*).*}{\${1}$NEW_NAME};
" include.mk
step "build vars" "include.mk"

# ─── 4. Env template + local infra ────────────────────────────────────────────

perl -pi -e "
  s{^(COMPOSE_PROJECT_NAME=).*}{\${1}$NEW_NAME};
  s{^(IMG=).*}{\${1}$REGISTRY/$NAMESPACE/$NEW_NAME};
  s{^(APP_NAME=).*}{\${1}$NEW_NAME};
  s{^(POSTGRESQL_DB_USER=).*}{\${1}$NEW_NAME};
  s{^(POSTGRESQL_DB_PASSWORD=).*}{\${1}$NEW_NAME};
  s{^(POSTGRESQL_DB_NAME=).*}{\${1}$NEW_NAME};
" .env.example
step "env template" ".env.example"

# Only the ${VAR:-default} fallbacks, never arbitrary text.
perl -pi -e "s{(:-)\Q$OLD_NAME\E(\})}{\${1}$NEW_NAME\${2}}g" docker-compose.yml
step "local infra" "docker-compose.yml"

# ─── 5. README title ──────────────────────────────────────────────────────────

if [ -f README.md ]; then
  # Title, plus the environment tables that document the defaults just changed.
  # Anchored on the variable name so only those cells move.
  # Single-quoted so backticks stay literal; the name arrives via the environment.
  NEW_NAME="$NEW_NAME" perl -pi -e '
    s{^# .*}{# $ENV{NEW_NAME}} if $. == 1;
    for my $key (qw(APP_NAME POSTGRESQL_DB_NAME POSTGRESQL_DB_USER POSTGRESQL_DB_PASSWORD)) {
      s{^(\| `\Q$key\E` \| `)[^`]+}{$1$ENV{NEW_NAME}};
    }
  ' README.md
  step "readme" "README.md"
fi

# ─── 6. Local .env ────────────────────────────────────────────────────────────

if [ -f .env ]; then
  echo
  printf '\033[33m  note\033[0m                   .env left untouched — reconcile it against .env.example\n'
else
  cp .env.example .env
  step "created" ".env (from .env.example)"
fi

# ─── 7. Verify ────────────────────────────────────────────────────────────────

echo
step "tidying" "go mod tidy"
go mod tidy

step "building" "go build ./..."
go build ./...

printf '\n\033[32m✓\033[0m %s is ready.\n\n' "$NEW_NAME"
echo "  next:"
echo "    just up          # start postgres + redis"
echo "    just dev         # run with hot reload"
echo
