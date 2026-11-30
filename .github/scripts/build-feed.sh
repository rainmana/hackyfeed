#!/usr/bin/env bash
# Invoked from the repository root for either feed, on a clean Actions runner.
set -euo pipefail
cli="$PWD/hackyfeed"
cd "$1"
export HACKYFEED_BASE_URL="${2%/}/"
mode=$3

db_path=${HACKYFEED_DB:-hackyfeed.db}
if [[ $mode != seed && -f $db_path ]] && ! "$cli" doctor; then
  backup=$(mktemp -d)
  echo "::warning::$1 database cache failed its integrity check. Moving it to $backup and recovering the published catalog."
  for suffix in '' -journal -wal -shm; do
    if [[ -f "$db_path$suffix" ]]; then
      mv -- "$db_path$suffix" "$backup/"
    fi
  done
fi

case "$mode" in
  seed) "$cli" catalog-import ;;
  restore|update)
    if [[ -f data/catalog.jsonl && ! -s data/catalog.jsonl && -f data/catalog.manifest.json ]]; then
      "$cli" restore --allow-empty
    else
      "$cli" restore
    fi
    ;;
  *) echo "Unknown build mode: $mode" >&2; exit 1 ;;
esac
"$cli" purge-readmes

if [[ $mode == update ]]; then
  for stage in fetch summarize; do
    command=("$cli" "$stage")
    if [[ $stage == summarize ]]; then
      command=(timeout --kill-after=30s 15m "${command[@]}")
    fi
    "${command[@]}" || {
      echo "::warning::$1 $stage exited with status $?. Building from recovered state and completed discoveries."
      echo "$stage=failed" >> "$GITHUB_OUTPUT"
    }
  done
fi

"$cli" doctor
if [[ -n ${GITHUB_OUTPUT:-} ]]; then
  echo "cache_ok=true" >> "$GITHUB_OUTPUT"
fi
"$cli" generate
hugo --source site --config hugo.toml,hackyfeed.generated.toml --cleanDestinationDir --minify
python "$GITHUB_WORKSPACE/.github/scripts/verify-feed.py" site/public "$HACKYFEED_BASE_URL"
