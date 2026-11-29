#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
module=example.test/fixture
repo="$tmp/mirror/$module"
mkdir -p "$repo" "$tmp/client" "$tmp/cache"
git -C "$repo" init -q
git -C "$repo" config user.name 'Fixture'
git -C "$repo" config user.email 'fixture@example.test'
git -C "$repo" config commit.gpgsign false
git -C "$repo" config tag.gpgsign false
printf 'module %s\n' "$module" > "$repo/iyi.mod"
printf 'plain\n' > "$repo/plain.txt"
git -C "$repo" add iyi.mod plain.txt
git -C "$repo" commit -qm plain
git -C "$repo" tag v0.1.0
printf 'crlf\r\n' > "$repo/crlf.txt"
git -C "$repo" add crlf.txt
git -C "$repo" commit -qm crlf
git -C "$repo" tag v0.2.0
ln -s plain.txt "$repo/link"
git -C "$repo" add link
git -C "$repo" commit -qm link
git -C "$repo" tag v0.3.0
printf 'module example.test/client\n' > "$tmp/client/iyi.mod"
iyi build "$root/tools/hash.iyi" -o "$tmp/hash"
for version in v0.1.0 v0.2.0 v0.3.0; do
  (cd "$tmp/client" && IYI_MOD_MIRROR="$tmp/mirror" IYI_CACHE_DIR="$tmp/cache" iyi get "$module@$version")
  checkout="$tmp/cache/mod/$module@$version"
  "$tmp/hash" "$module" "$version" "$checkout" | sort > "$tmp/actual"
  awk -v module="$module" -v version="$version" '$1 == module && ($2 == version || $2 == version "/iyi.mod")' "$tmp/client/iyi.sum" | sort > "$tmp/expected"
  test "$(wc -l < "$tmp/expected" | tr -d ' ')" = 2
  diff -u "$tmp/expected" "$tmp/actual"
  printf '%s %s: both h2 lines match\n' "$module" "$version"
done
