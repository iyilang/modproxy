#!/usr/bin/env bash
set -u -o pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
export IYI_PATH="$root:$(iyi env | awk -F= '$1 == "IYI_PATH" {sub(/^IYI_PATH=/, ""); print}')"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/cache"
iyi build "$root/tools/hash.iyi" -o "$tmp/hash" || exit 1
iyi build "$root/tools/ingest-check.iyi" -o "$tmp/ingest" || exit 1
matched=0
unverified=0
refused=0
incompatible=0
uppercase=0
while read -r module version; do
  case "$module" in
    *[A-Z]*) echo "SKIP $module $version: iyi 0.22.0 rejects uppercase module paths"; uppercase=$((uppercase + 1)); continue ;;
  esac
  case "$module@$version" in
    github.com/dethrandir/ccharts/v3@bindings/go/*|github.com/dethrandir/ccharts/v3@v0.*)
      if "$tmp/ingest" "$module" "$version" "$tmp/refused.zip" > "$tmp/reason" 2>&1; then
        echo "ERROR $module $version: invalid version accepted"; unverified=$((unverified + 1))
      else
        echo "REFUSED $module $version: $(cat "$tmp/reason")"; refused=$((refused + 1))
      fi
      continue ;;
  esac
  rm -rf "$tmp/client" "$tmp/extracted" "$tmp/archive.zip"
  mkdir -p "$tmp/client" "$tmp/extracted"
  printf 'module example.test/client\n' > "$tmp/client/iyi.mod"
  if ! "$tmp/ingest" "$module" "$version" "$tmp/archive.zip" > "$tmp/ingest.log" 2>&1; then
    expected=""
    case "$module@$version" in
      github.com/canermastan/itui@v0.1.0) expected="iyi.mod module path does not match"; diagnostic="identity is the path" ;;
      github.com/dethrandir/ccharts/v3@v3.0.0) expected="missing iyi.mod"; diagnostic="has no iyi.mod at its root" ;;
    esac
    if [ -n "$expected" ] && grep -Fxq "$expected" "$tmp/ingest.log" &&
       ! (cd "$tmp/client" && IYI_CACHE_DIR="$tmp/cache" iyi get "$module@$version") > "$tmp/get.log" 2>&1 &&
       grep -Fq "$diagnostic" "$tmp/get.log"; then
      echo "REFUSED $module $version: $expected (iyi get also refused)"
      incompatible=$((incompatible + 1))
    else
      echo "UNVERIFIED $module $version: ingest failed: $(cat "$tmp/ingest.log")"
      unverified=$((unverified + 1))
    fi
    continue
  fi
  if ! (cd "$tmp/client" && IYI_CACHE_DIR="$tmp/cache" iyi get "$module@$version") > "$tmp/get.log" 2>&1; then
    echo "UNVERIFIED $module $version: iyi get failed: $(tail -n 3 "$tmp/get.log")"; unverified=$((unverified + 1)); continue
  fi
  if ! unzip -q "$tmp/archive.zip" -d "$tmp/extracted"; then
    echo "UNVERIFIED $module $version: zip extraction failed"; unverified=$((unverified + 1)); continue
  fi
  "$tmp/hash" "$module" "$version" "$tmp/extracted/$module@$version" | sort > "$tmp/actual"
  awk -v module="$module" -v version="$version" '$1 == module && ($2 == version || $2 == version "/iyi.mod")' "$tmp/client/iyi.sum" | sort > "$tmp/expected"
  if [ "$(wc -l < "$tmp/expected" | tr -d ' ')" = 2 ] && diff -u "$tmp/expected" "$tmp/actual"; then
    matched=$((matched + 1))
    echo "MATCH $module $version"
  else
    unverified=$((unverified + 1))
    echo "MISMATCH $module $version"
  fi
done < "$root/corpus.txt"
printf 'matched=%s invalid_tags=%s incompatible_manifests=%s uppercase_skipped=%s unverified=%s\n' "$matched" "$refused" "$incompatible" "$uppercase" "$unverified"
test "$unverified" = 0 && test "$refused" = 7 && test "$incompatible" = 2
