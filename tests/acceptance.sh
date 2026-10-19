#!/bin/sh
# Proves the demo client can push, cannot delete snapshots, and that a file
# restores from a snapshot after the live drop has changed.
set -eu

KEY=/etc/xgbackup/clients/xgb-demo.key
OLD=/etc/xgbackup/clients/xgb-demo/id_ed25519
POOL=/var/lib/xgbackup/pool/clients/xgb-demo
DROP=$POOL/jail/drop
SNAPS=/var/lib/xgbackup/pool/snaps
KNOWN=/tmp/xg-known-hosts
SRC=/tmp/xg-src

if [ "$(id -u)" -ne 0 ]; then
	echo "run as root" >&2
	exit 1
fi

xgbackup client list >/dev/null
test -f "$KEY"
test -L "$OLD"
mode=$(stat -c %a "$KEY")
test "$mode" = "600"

if groups xgb-demo | grep -q '\bsudo\b'; then
	echo "xgb-demo is in the sudo group" >&2
	exit 1
fi

rm -rf "$SRC" /tmp/xg-badkey /tmp/xg-badkey.pub /root/.xgbackup
mkdir -p "$SRC/nested"
printf 'vault-drill\n' > "$SRC/nested/sample.txt"
printf 'extra\n' > "$SRC/extra.txt"
ssh-keyscan -H 127.0.0.1 > "$KNOWN"

sync_ok() {
	xgbackup-sync -host 127.0.0.1 -user xgb-demo -key "$KEY" -src "$SRC" -known-hosts "$KNOWN"
}

out=$(sync_ok)
printf '%s\n' "$out" | grep -q 'uploaded=[1-9]'
test -f "$DROP/nested/sample.txt"
test -f /root/.xgbackup/profile
test -f /root/.xgbackup/known_hosts
out=$(xgbackup-sync -src "$SRC")
printf '%s\n' "$out" | grep -q 'identical=[1-9]'
printf '%s\n' "$out" | grep -vq 'skipped='
out=$(xgbackup-sync run)
printf '%s\n' "$out" | grep -q 'identical=[1-9]'

rm -f "$SRC/extra.txt"
out=$(xgbackup-sync -src "$SRC")
printf '%s\n' "$out" | grep -q 'deleted=[1-9]'
test ! -f "$DROP/extra.txt"

xgbackup snapshot --schedule daily
snap=$(ls "$SNAPS" | grep '^daily-' | sort | tail -n 1)
test -n "$snap"
printf '%s\n' "$snap" | grep -Eq '^daily-[0-9]{8}$'
prop=$(btrfs property get "$SNAPS/$snap/xgb-demo" ro)
printf '%s\n' "$prop" | grep -q 'ro=true'
if sh -c 'printf "%s\n" nope > "$1"' sh "$SNAPS/$snap/xgb-demo/nested/sample.txt" >/dev/null 2>&1; then
	echo "snapshot is writable" >&2
	exit 1
fi

printf 'changed-later\n' > "$DROP/nested/sample.txt"
xgbackup restore --client xgb-demo --snapshot "$snap" --path nested/sample.txt --dest /tmp/restored-sample.txt
grep -q 'vault-drill' /tmp/restored-sample.txt
grep -q 'changed-later' "$DROP/nested/sample.txt"

cat > /tmp/xg-sftp.batch <<EOF
rm /snaps/$snap/xgb-demo/nested/sample.txt
rm /drop/../../snaps/$snap/nested/sample.txt
EOF
sftp -b /tmp/xg-sftp.batch -i "$KEY" -o BatchMode=yes -o IdentitiesOnly=yes \
	-o StrictHostKeyChecking=yes -o UserKnownHostsFile="$KNOWN" \
	xgb-demo@127.0.0.1 >/tmp/xg-sftp.out 2>&1 || true
test -f "$SNAPS/$snap/xgb-demo/nested/sample.txt"
if grep -q 'vault-drill' "$SNAPS/$snap/xgb-demo/nested/sample.txt"; then
	:
else
	echo "snapshot file was damaged" >&2
	exit 1
fi

if ssh -i "$KEY" -o BatchMode=yes -o IdentitiesOnly=yes \
	-o StrictHostKeyChecking=yes -o UserKnownHostsFile="$KNOWN" \
	xgb-demo@127.0.0.1 "rm -rf $SNAPS/$snap"; then
	echo "client opened a shell" >&2
	exit 1
fi
test -d "$SNAPS/$snap"

before=$(ls "$SNAPS" | grep -c '^daily-' || true)
xgbackup snapshot --schedule daily
after=$(ls "$SNAPS" | grep -c '^daily-' || true)
test "$before" = "$after"

ssh-keygen -t ed25519 -N "" -f /tmp/xg-badkey -q
set +e
xgbackup-sync -host 127.0.0.1 -user xgb-demo -key /tmp/xg-badkey -src "$SRC" -known-hosts "$KNOWN" >/tmp/xg-auth.out 2>&1
auth_code=$?
xgbackup-sync -host 127.0.0.1 -port 1 -user xgb-demo -key "$KEY" -src "$SRC" -known-hosts "$KNOWN" >/tmp/xg-unreach.out 2>&1
unreach_code=$?
set -e
test "$auth_code" = "3"
grep -q 'auth failed' /tmp/xg-auth.out
test "$unreach_code" = "2"
grep -q 'unreachable' /tmp/xg-unreach.out

xgbackup snapshot --schedule hourly | grep -q 'disabled'

test -f /var/lib/xgbackup/status.json
grep -q '"vault_id"' /var/lib/xgbackup/status.json
grep -q '"pool_free_bytes"' /var/lib/xgbackup/status.json
grep -q '"last_snapshot_ok"' /var/lib/xgbackup/status.json

if systemctl is-enabled xgbackup-snapshot-hourly.timer >/dev/null 2>&1; then
	echo "hourly timer should stay disabled" >&2
	exit 1
fi
systemctl is-enabled xgbackup-snapshot-daily.timer >/dev/null
systemctl is-enabled xgbackup-snapshot-weekly.timer >/dev/null
systemctl is-enabled xgbackup-snapshot-monthly.timer >/dev/null
systemctl is-enabled xgbackup-snapshot-yearly.timer >/dev/null

for target in sleep.target suspend.target hibernate.target hybrid-sleep.target; do
	state=$(systemctl is-enabled "$target" 2>&1 || true)
	printf '%s\n' "$state" | grep -q masked
done

xgbackup ls | grep -q '^daily-'
xgbackup ls --snapshot "$snap" --client xgb-demo --path nested | grep -q 'sample.txt'
rm -rf /tmp/xg-restore-all
xgbackup restore --client xgb-demo --snapshot "$snap" --path . --dest /tmp/xg-restore-all
test -f /tmp/xg-restore-all/nested/sample.txt

rm -rf /tmp/xg-srcpool
mkdir -p /tmp/xg-srcpool/clients/xgb-copy/jail/drop/nested
mkdir -p /tmp/xg-srcpool/snaps/daily-old/xgb-copy
printf 'copied\n' > /tmp/xg-srcpool/clients/xgb-copy/jail/drop/nested/a.txt
printf 'nope\n' > /tmp/xg-srcpool/snaps/daily-old/xgb-copy/secret.txt
rm -f /tmp/xg-copykey /tmp/xg-copykey.pub
ssh-keygen -t ed25519 -N "" -f /tmp/xg-copykey -q
cp /tmp/xg-copykey.pub /tmp/xg-srcpool/clients/xgb-copy/key.pub
if xgbackup copy --from /tmp/xg-srcpool >/tmp/xg-copy-dry.out 2>&1; then
	echo "copy without --yes should stop" >&2
	exit 1
fi
grep -q 'pass --yes' /tmp/xg-copy-dry.out
if [ -d /var/lib/xgbackup/pool/clients/xgb-copy/jail/drop ]; then
	btrfs subvolume delete /var/lib/xgbackup/pool/clients/xgb-copy/jail/drop
fi
rm -rf /var/lib/xgbackup/pool/clients/xgb-copy
if id xgb-copy >/dev/null 2>&1; then
	userdel -r xgb-copy
fi
test ! -d /var/lib/xgbackup/pool/clients/xgb-copy
xgbackup copy --from /tmp/xg-srcpool --yes
test -f /var/lib/xgbackup/pool/clients/xgb-copy/jail/drop/nested/a.txt
test ! -d /var/lib/xgbackup/pool/snaps/daily-old
grep -q . /home/xgb-copy/.ssh/authorized_keys
printf 'newer\n' > /tmp/xg-srcpool/clients/xgb-copy/jail/drop/b.txt
rm -f /tmp/xg-srcpool/clients/xgb-copy/jail/drop/nested/a.txt
xgbackup copy --from /tmp/xg-srcpool --yes
test ! -f /var/lib/xgbackup/pool/clients/xgb-copy/jail/drop/nested/a.txt
test -f /var/lib/xgbackup/pool/clients/xgb-copy/jail/drop/b.txt
test -f "$SNAPS/$snap/xgb-demo/nested/sample.txt"

rm -rf /tmp/xg-cloud-git
mkdir -p /tmp/xg-cloud-git
git -C /tmp/xg-cloud-git init
git -C /tmp/xg-cloud-git config user.email test@example.com
git -C /tmp/xg-cloud-git config user.name test
printf 'hello\n' > /tmp/xg-cloud-git/hello.txt
git -C /tmp/xg-cloud-git add hello.txt
git -C /tmp/xg-cloud-git commit -m first
xgbackup cloud remove mirror >/dev/null 2>&1 || true
xgbackup cloud add git --name mirror --url /tmp/xg-cloud-git
xgbackup cloud run --name mirror
MIRROR=/var/lib/xgbackup/pool/clients/xgb-cloud/jail/drop/mirror.git
test -f "$MIRROR/HEAD"
want=$(git -C /tmp/xg-cloud-git rev-parse HEAD)
got=$(git --git-dir "$MIRROR" rev-parse HEAD)
test "$want" = "$got"
printf 'more\n' >> /tmp/xg-cloud-git/hello.txt
git -C /tmp/xg-cloud-git add hello.txt
git -C /tmp/xg-cloud-git commit -m second
xgbackup cloud run --name mirror
want=$(git -C /tmp/xg-cloud-git rev-parse HEAD)
got=$(git --git-dir "$MIRROR" rev-parse HEAD)
test "$want" = "$got"
if xgbackup cloud add git --name badtoken --url 'https://user:token@github.com/org/repo.git'; then
	echo "git url with a token was accepted" >&2
	exit 1
fi

rm -rf /tmp/xg-cloud-files
mkdir -p /tmp/xg-cloud-files
printf 'a\n' > /tmp/xg-cloud-files/a.txt
if command -v rclone >/dev/null 2>&1 && rclone version >/dev/null 2>&1; then
	mkdir -p /etc/xgbackup
	rclone config create localtest local --config /etc/xgbackup/rclone.conf
	chmod 600 /etc/xgbackup/rclone.conf
else
	mkdir -p /tmp/xg-bin
	cat > /tmp/xg-bin/rclone <<'EOF'
#!/bin/sh
if [ "$1" = listremotes ]; then
	echo "localtest:"
	exit 0
fi
if [ "$1" = sync ]; then
	src=$2
	dest=$3
	path=${src#localtest:}
	rm -rf "$dest"
	mkdir -p "$dest"
	cp -a "$path"/. "$dest"/
	exit 0
fi
echo "stand-in rclone cannot $1" >&2
exit 1
EOF
	chmod 755 /tmp/xg-bin/rclone
	export PATH="/tmp/xg-bin:$PATH"
fi
xgbackup cloud remove files >/dev/null 2>&1 || true
xgbackup cloud add rclone --name files --device localtest --path /tmp/xg-cloud-files
xgbackup cloud run --name files
DROP=/var/lib/xgbackup/pool/clients/xgb-cloud/jail/drop/files
test -f "$DROP/a.txt"
rm -f /tmp/xg-cloud-files/a.txt
printf 'b\n' > /tmp/xg-cloud-files/b.txt
xgbackup cloud run --name files
test ! -f "$DROP/a.txt"
test -f "$DROP/b.txt"
xgbackup status | grep -q 'cloud mirror git ok'
xgbackup status | grep -q 'cloud files rclone ok'
systemctl daemon-reload
systemctl enable xgbackup-cloud.timer
systemctl is-enabled xgbackup-cloud.timer >/dev/null
grep -q 'Persistent=true' /usr/lib/systemd/system/xgbackup-cloud.timer
xgbackup cloud schedule 21:00
grep -q 'OnCalendar=\*-\*-\* 21:00:00' /etc/systemd/system/xgbackup-cloud.timer.d/time.conf

echo "acceptance ok"
