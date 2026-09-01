#!/bin/sh
#
# Export Docker/Swarm secrets as environment variables.
# Each file in /run/secrets becomes an env var named after the file, uppercased.
#
# usage: . secrets2env.sh [prefix]
#   prefix - optional filename prefix to strip before uppercasing

prefix="${1:-}"
dir=/run/secrets

[ -d "$dir" ] || return 0

for f in "$dir"/*; do
  # Guard against the glob not matching anything.
  [ -f "$f" ] || continue

  name=$(basename "$f")
  key=${name#"$prefix"}
  key=$(echo "$key" | tr '[:lower:]' '[:upper:]' | tr -c 'A-Z0-9_' '_')

  export "$key=$(cat "$f")"
  echo "reading secret $key"
done
