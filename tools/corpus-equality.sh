#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/client" "$tmp/cache"
printf 'module example.test/client\n' > "$tmp/client/iyi.mod"
iyi build "$root/tools/hash.iyi" -o "$tmp/hash"
while read -r module version; do
  case "$module@$version" in
    github.com/iyilang/db@v0.5.0|github.com/iyilang/db@v0.6.0) ;;
    *) continue ;;
  esac
  (cd "$tmp/client" && IYI_CACHE_DIR="$tmp/cache" iyi get "$module@$version")
  GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_TERMINAL_PROMPT=0 git -c core.autocrlf=false -c core.eol=lf -c core.symlinks=false clone --quiet --depth 1 --branch "$version" -- "https://$module.git" "$tmp/checkout"
  rm -rf "$tmp/checkout/.git"
  "$tmp/hash" "$module" "$version" "$tmp/checkout" | sort > "$tmp/actual"
  awk -v module="$module" -v version="$version" '$1 == module && ($2 == version || $2 == version "/iyi.mod")' "$tmp/client/iyi.sum" | sort > "$tmp/expected"
  test "$(wc -l < "$tmp/expected" | tr -d ' ')" = 2
  diff -u "$tmp/expected" "$tmp/actual"
  printf '%s %s: both h2 lines match\n' "$module" "$version"
  rm -rf "$tmp/checkout"
done < "$root/corpus.txt"
