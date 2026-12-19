# Install the vault

The vault runs on Debian 13 (trixie), amd64. Packages are published in an apt repository. The command list is [commands.md](commands.md). Setup after install is the web UI, described in [ui.md](ui.md).

`apt-get install xgbackup` installs the current package from the suite you configured.

## Add the repository

Run this as root. It adds the archive key, the apt source, and installs `xgbackup`.

```sh
apt-get update
apt-get install -y curl
curl -fsSL -o /usr/share/keyrings/xgbackup-archive-keyring.gpg https://files-xgbackup.s3.eu-west-1.amazonaws.com/xgbackup/xgbackup-archive-keyring.gpg
cat > /etc/apt/sources.list.d/xgbackup.list <<'EOF'
deb [signed-by=/usr/share/keyrings/xgbackup-archive-keyring.gpg] https://files-xgbackup.s3.eu-west-1.amazonaws.com/xgbackup xgbackup xgbackup
EOF
apt-get update
apt-get install -y xgbackup
```

The same steps are in `download.sh`:

```sh
apt-get update
apt-get install -y curl
curl -fsSL -o download.sh https://files-xgbackup.s3.eu-west-1.amazonaws.com/download.sh
sh download.sh
```

Apt also installs `btrfs-progs`, `openssh-server`, `whiptail`, `rsync`, `sudo`, `nftables`, `samba`, and `apparmor`. With Debian's default settings it also installs the recommended `wireguard-tools` and `openvpn`.

The package masks `sleep.target`, `suspend.target`, `hibernate.target`, and `hybrid-sleep.target` so the vault does not suspend. It creates the `admin` account, starts the web UI on HTTPS port 443, and starts Samba.

## Testing repository

New packages are published to the testing suite first, then promoted to the public `xgbackup` suite. To install from testing, use the same archive key and this source line:

```sh
deb [signed-by=/usr/share/keyrings/xgbackup-archive-keyring.gpg] https://files-xgbackup.s3.eu-west-1.amazonaws.com/testing testing testing
```

After the vault is installed, **Use testing repository** on the software upgrade page, or `sudo xgbackup upgrade testing on`, points apt at that suite. `sudo xgbackup upgrade testing off` returns apt to the public suite. See [upgrade.md](upgrade.md).

## Create the vault

Installing the package does not format a disk. Find the spare disk or partition with `lsblk`. This example uses `/dev/nvme1n1`. `init` refuses a device that is mounted, the partition that holds `/`, and the whole disk that contains that partition. Another partition on that same disk is allowed when it is not mounted. In that case `init` warns that one disk failure loses the operating system and the backups.

```sh
sudo xgbackup init --device /dev/nvme1n1
```

`init` formats that disk as btrfs if it has no filesystem, mounts it at `/xgback`, and creates the folder group `main`. It does not create a demo account. It does not make the menu the login shell of `admin`.

`sudo xgbackup init` with no `--device` starts the services and creates `/xgback` without a btrfs volume. **Configure Disks** in the web UI can create that volume afterwards.

Set the `admin` password. That password is the console login and the web login:

```sh
sudo xgbackup passwd
```

Open `https://` plus the vault address. No port. Add folders and drop accounts on the web pages, or with the commands in [commands.md](commands.md).

This layout does not upgrade an older pool. Use a fresh install and a fresh btrfs volume.

## Local package file

A `.deb` built from this tree can be installed without the repository. Copy it somewhere the `_apt` user can read. Installing a file under `/root` makes apt report an unsandboxed download and `Permission denied`.

```sh
sudo cp xgbackup_*_amd64.deb /tmp/
sudo apt-get install /tmp/xgbackup_*_amd64.deb
```

From a git checkout you can `make` and `sudo make install` instead of using a package. Building needs Go and `btrfs-progs`.

## Push from a client

A source machine can use ordinary rsync over SSH, a Samba share, or the optional `xgbackup-sync` client. Create the folder and drop account first. Copy the private key to the client and keep it private. On Windows the profile directory is `%USERPROFILE%\.xgbackup`. On Mac and Linux it is `~/.xgbackup`.

```sh
rsync -a -e ssh ./files/ NAME@VAULT:
```

See [vpn-offsite.md](vpn-offsite.md) when the vault is not on the same LAN. See `packaging/client/README.txt` for `xgbackup-sync`.
