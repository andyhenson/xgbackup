#!/bin/sh
set -eu
here=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
src="$here/xgbackup-sync"
if [ ! -f "$src" ]; then
	echo "xgbackup-sync was not found next to install.sh" >&2
	exit 1
fi
dest="${HOME}/.local/bin"
mkdir -p "$dest"
cp -f "$src" "$dest/xgbackup-sync"
chmod 755 "$dest/xgbackup-sync"
echo "Installed to $dest/xgbackup-sync"
echo "Open a new terminal if that directory is not on PATH yet, then run:"
echo "  xgbackup-sync menu"
echo "If macOS says the program cannot be opened, allow this unsigned copy:"
echo "  xattr -d com.apple.quarantine \"$dest/xgbackup-sync\""
