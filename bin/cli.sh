#!/bin/sh
# npm links to this file, so $0 normally names a symlink.
launcher=$(command -p realpath "$0") || exit 1
bin=$ASEARCH_BIN
if [ -z "$bin" ]; then
  bin=${launcher%/*}/asearch
  if [ ! -x "$bin" ]; then
    state=${ASEARCH_STATE_DIR:-${HOME:-${USERPROFILE:-.}}/.asearch}
    bin=$state/bin/asearch
  fi
fi

if [ ! -f "$bin" ] || [ ! -x "$bin" ]; then
  # Use the same diagnostics as Windows and installs without postinstall.
  exec node "${launcher%/*}/asearch.js" "$@"
fi
case $bin in
  /*) exec "$bin" "$@" ;;
  *)  exec "./$bin" "$@" ;;
esac
