#!/bin/bash
# Publish an xgbackup apt archive.
# debian-dev builds go to the testing suite:
#   packaging/apt-repo/publish.sh [path/to/package.deb]
# Promote later with:
#   packaging/apt-repo/publish.sh --suite xgbackup path/to/package.deb
# --upload-only syncs an archive that is already built.
# XGBACKUP_APT_SKIP_UPLOAD=1 indexes and signs, then stops.
set -euo pipefail

SUITE=testing
ARCH=amd64
S3_BUCKET="s3://files-xgbackup"
REMOTE_HOST="${XGBACKUP_APT_REMOTE:-andy@10.11.32.100}"
KEY_FPR="E259C2AD3DC3EE0F214E3C0B22AD8BFA3B7E2E84"

if [[ -z "${GNUPGHOME:-}" ]]; then
  export GNUPGHOME="${HOME}/.gnupg-xgbackup"
fi

usage() {
  echo "usage: $0 [--suite testing|xgbackup] [--upload-only] [package.deb]" >&2
  exit 2
}

upload() {
  local remote_dir="${XGBACKUP_APT_REMOTE_DIR:-/home/andy/xgbackup-apt/${SUITE}}"
  local s3_uri="${S3_BUCKET}/${SUITE}/"
  if [[ "$(hostname -s)" == "awsdev23" ]] && command -v aws >/dev/null 2>&1; then
    aws s3 sync "$LOCAL_DIR" "$s3_uri" --delete --cache-control "public, max-age=60"
    echo "Uploaded $s3_uri"
    return
  fi
  command -v rsync >/dev/null 2>&1 || { echo "rsync is required to copy the archive to awsdev23" >&2; exit 1; }
  ssh -o BatchMode=yes "$REMOTE_HOST" "mkdir -p '$remote_dir'"
  rsync -a --delete -e "ssh -o BatchMode=yes" "$LOCAL_DIR/" "${REMOTE_HOST}:${remote_dir}/"
  ssh -o BatchMode=yes "$REMOTE_HOST" "aws s3 sync '$remote_dir' '$s3_uri' --delete --cache-control 'public, max-age=60'"
  echo "Uploaded $s3_uri via $REMOTE_HOST"
}

upload_only=0
deb=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --upload-only) upload_only=1 ;;
    --suite)
      shift
      SUITE="${1:-}"
      if [[ "$SUITE" != "testing" && "$SUITE" != "xgbackup" ]]; then
        usage
      fi
      ;;
    -*) usage ;;
    *)
      if [[ -n "$deb" ]]; then
        usage
      fi
      deb="$1"
      ;;
  esac
  shift
done

COMPONENT="$SUITE"
LOCAL_DIR="${XGBACKUP_APT_DIR:-/home/admin/xgbackup-apt/${SUITE}}"

if [[ "$upload_only" -eq 1 ]]; then
  upload
  exit 0
fi

if [[ -n "$deb" && ! -f "$deb" ]]; then
  echo "not a file: $deb" >&2
  exit 1
fi

mkdir -p "$LOCAL_DIR/pool" "$LOCAL_DIR/dists/$SUITE/$COMPONENT/binary-$ARCH"
mkdir -p "$GNUPGHOME"
chmod 700 "$GNUPGHOME"

if [[ -n "$deb" ]]; then
  install -m 644 "$deb" "$LOCAL_DIR/pool/$(basename "$deb")"
fi

(
  cd "$LOCAL_DIR"
  dpkg-scanpackages --arch "$ARCH" pool /dev/null
) > "$LOCAL_DIR/dists/$SUITE/$COMPONENT/binary-$ARCH/Packages"

gzip -9n -c "$LOCAL_DIR/dists/$SUITE/$COMPONENT/binary-$ARCH/Packages" \
  > "$LOCAL_DIR/dists/$SUITE/$COMPONENT/binary-$ARCH/Packages.gz"

conf="$(mktemp)"
cat > "$conf" <<EOF
APT::FTPArchive::Release::Origin "xgbackup";
APT::FTPArchive::Release::Label "xgbackup";
APT::FTPArchive::Release::Suite "${SUITE}";
APT::FTPArchive::Release::Codename "${SUITE}";
APT::FTPArchive::Release::Architectures "amd64";
APT::FTPArchive::Release::Components "${COMPONENT}";
APT::FTPArchive::Release::Description "xgbackup packages";
EOF

rm -f "$LOCAL_DIR/dists/$SUITE/Release" "$LOCAL_DIR/dists/$SUITE/Release.gpg" "$LOCAL_DIR/dists/$SUITE/InRelease"
stage="$(mktemp)"
apt-ftparchive -c "$conf" release "$LOCAL_DIR/dists/$SUITE" > "$stage"
mv "$stage" "$LOCAL_DIR/dists/$SUITE/Release"
rm -f "$conf"

if ! gpg --batch --list-secret-keys "$KEY_FPR" >/dev/null 2>&1; then
  echo "signing key $KEY_FPR is not in $GNUPGHOME" >&2
  echo "The private key is /home/andy/.gnupg-xgbackup on awsdev23. Copy that directory and set GNUPGHOME." >&2
  exit 1
fi

gpg --export "$KEY_FPR" > "$LOCAL_DIR/xgbackup-archive-keyring.gpg"
chmod 644 "$LOCAL_DIR/xgbackup-archive-keyring.gpg"

rel="$LOCAL_DIR/dists/$SUITE"
rm -f "$rel/Release.gpg" "$rel/InRelease"
gpg --batch --yes --pinentry-mode loopback --passphrase '' \
  -u "$KEY_FPR" --detach-sign --output "$rel/Release.gpg" "$rel/Release"
gpg --batch --yes --pinentry-mode loopback --passphrase '' \
  -u "$KEY_FPR" --clearsign --output "$rel/InRelease" "$rel/Release"
chmod 644 "$rel/Release" "$rel/Release.gpg" "$rel/InRelease" \
  "$rel/$COMPONENT/binary-$ARCH/Packages" \
  "$rel/$COMPONENT/binary-$ARCH/Packages.gz"

if [[ "${XGBACKUP_APT_SKIP_UPLOAD:-}" == "1" ]]; then
  echo "Archive ready at $LOCAL_DIR"
  exit 0
fi

upload
