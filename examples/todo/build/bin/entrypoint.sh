#!/bin/sh
# Container entrypoint.

set -eu

check_env() {
  var="$1"
  eval "value=\${$var:-}"

  if [ -z "$value" ]; then
    echo >&2 "ERROR: $var is not set"
    exit 1
  fi

  if [ "${APP_ENV:-}" != "production" ]; then
    echo "INIT $var : $value"
  fi
}

# Required environment, checked before the binary starts.
ENVS="APP_ENV APP_PORT"

case ${1:-} in
  app:start)
    # Hydrate env from Docker/Swarm secrets mounted at /run/secrets, if any.
    if [ -f /app/scripts/secrets2env.sh ]; then
      . /app/scripts/secrets2env.sh
    fi

    for e in $ENVS; do
      check_env "$e"
    done

    echo "INIT: starting app (${APP_ENV})"
    exec /bin/api-binary
  ;;

  app:help)
    echo "Available options:"
    echo " app:start  - Starts the app server"
    echo " [command]  - Execute the specified command, eg. sh."
  ;;

  *)
    exec "$@"
  ;;

esac
