#!/bin/sh
# Stryker's test command (stryker.conf.json): run the client's tests in the
# groups stryker-test-order.txt lists, then every test file it does not list,
# stopping at the first group a test fails in. POSIX sh: the container's is dash.
set -e -f
order=stryker-test-order.txt
seen=" "
group=""
run() {
  if [ -n "$group" ]; then
    # shellcheck disable=SC2086
    bun test --bail --only-failures --timeout 30000 $group
  fi
  group=""
}
add() {
  case "$seen" in *" $1 "*) return 0 ;; esac
  if [ -f "$1" ]; then
    seen="$seen$1 "
    group="$group $1"
  fi
}
while IFS= read -r line || [ -n "$line" ]; do
  case "$line" in
    "#"*) ;;
    "") run ;;
    *) add "$line" ;;
  esac
done < "$order"
run
# Match exactly what bun 1.3.10 runs as a test file, in any case: bun exits 1
# on a group holding only names it does not run.
for f in $(find client/test \( -type f -o -type l \) |
  grep -iE '[._](test|spec)\.(js|jsx|ts|tsx|mjs|cjs|mts|cts)$' | LC_ALL=C sort); do
  add "$f"
done
run
