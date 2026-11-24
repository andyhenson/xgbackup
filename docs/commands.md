# xgbackup commands

`xgbackup` is the vault command. Run it with no arguments to print a short list. This page is the same list with what each command does. The installed copy is `/usr/share/doc/xgbackup/commands.md`.

The web pages and the two-screen menu call these commands. You do not need the command line for ordinary setup.

## Who can run a command

Root can run every command.

A user in the group `xgbackup` can run the commands that change the vault. The `admin` account is in that group. The program re-runs itself with `sudo` for those commands, so the user does not get a root shell.

These commands stay as the user who typed them:

- `xgbackup version`
- `xgbackup menu`
- `xgbackup ls`
- `xgbackup status`

`ls` and `status` ask the query service for the answer. They do not need root.

`xgbackup web` with no arguments is the web service. systemd starts it. `xgbackup query` is the query service. You do not run either one by hand.

`xgbackup web allow` and `xgbackup smb allow` are not in the list that re-runs through sudo. Run those two with `sudo`, or change the same lists from the menu and the web pages.

## Where the files are

| What | Path |
| --- | --- |
| Live files for an account | `/xgback/drop/NAME/` |
| One night's snapshot | `/xgback/snap/snap-YYYYMMDD/NAME/` |
| One hour's snapshot, when hourly is on | `/xgback/snap/snap-YYYYMMDDThh/NAME/` |
| A restore written on the vault | `/xgback/restore/` |
| Config | `/etc/xgbackup/config.json` |
| Private key for an account | `/etc/xgbackup/clients/NAME.key` |

`account` and `client` are the same command. The account name is the directory name and the Linux user name. It is lowercase letters, digits, and hyphens, and it cannot be `root`, `admin`, or `xgbackup`.

## Pool

```sh
sudo xgbackup init
sudo xgbackup init --device /dev/nvme1n1
```

`init` with no `--device` starts the services and creates `/xgback` without formatting a disk. The disk is added later from the web page. With `--device`, it formats that disk as btrfs when it has no filesystem, mounts it at `/xgback`, and creates the demo account `xgb-demo`. It refuses a disk that is mounted, the partition that holds `/`, and the whole disk that contains that partition. A spare unmounted partition on the system disk is allowed, and the command warns that one disk failure then loses the operating system and the backups.

The demo key is `/etc/xgbackup/clients/xgb-demo.key`.

## Accounts

```sh
sudo xgbackup account add NAME
sudo xgbackup account list
```

`account add` creates an SCP/rsync/sync drop account: the user, `/xgback/drop/NAME`, the SSH jail, and a key. The web page can instead create a Windows share account or a cloud account, and it takes a public key rather than showing a private key. Copy the private key from `account add` to the source machine and keep it private.

From the source machine:

```sh
rsync -a -e ssh ./files/ NAME@vault:
```

The account can rsync into its own drop. It cannot list or write the snapshots. There is no `account remove` command.

After adding an account, refresh the Samba shares:

```sh
sudo xgbackup smb sync
sudo smbpasswd -a NAME
```

`smb sync` writes a writable share for each enabled Windows-share drop account, and a read-only share for each enabled access account. It does not publish every snapshot to one shared name.

## This machine's address

```sh
sudo xgbackup net set --address 10.4.1.33 --prefix 24 --gateway 10.4.1.1 --dns 10.4.1.1
```

All four values are required. The command writes `/etc/xgbackup/network.json`. If `/etc/xgbackup/set-ip` exists, that program is run and does the change. Otherwise NetworkManager is used when `nmcli` is installed, and otherwise `/etc/network/interfaces.d/xgbackup` is written.

The menu's address screen runs this command.

## Password

```sh
sudo xgbackup passwd
```

Asks for one new password, at least 8 characters, with no spaces. Sets the `admin` password. That password is the console login and the web login.

## Snapshots

```sh
sudo xgbackup snapshot --schedule daily
```

`--schedule` is `hourly`, `daily`, `weekly`, `monthly`, or `yearly`. Daily, weekly, monthly, and yearly all write the same snapshot, `snap-YYYYMMDD`, of the whole drop. A second run on the same day leaves the snapshot that is already there. Hourly writes `snap-YYYYMMDDThh`.

If that schedule is turned off, the command prints `daily snapshots are disabled` (or the schedule you named) and exits 0. Hourly is off until you turn it on.

The timers run this command. Daily, weekly, monthly, and yearly timers are enabled at install. The hourly timer stays disabled.

How long a snapshot is kept is in `/etc/xgbackup/config.json`, under `schedules`. There is no separate command for the counts. A new vault starts as:

| Schedule | On | Keep |
| --- | --- | --- |
| hourly | no | 48 |
| daily | yes | 30 |
| weekly | yes | 12 Sundays |
| monthly | yes | 24 snapshots dated the 1st |
| yearly | yes | every 1 January (`keep` 0 means keep them all) |

A date is removed only when every enabled tier has released it. The next `xgbackup snapshot` applies that. To turn hourly on, set `schedules.hourly.enabled` to `true` and run:

```sh
sudo systemctl enable --now xgbackup-snapshot-hourly.timer
```

## Status and listing

```sh
xgbackup status
xgbackup ls
xgbackup ls --snapshot snap-20261029
xgbackup ls --snapshot snap-20261029 --client xgb-demo
xgbackup ls --snapshot snap-20261029 --client xgb-demo --path nested
```

`status` prints the vault id, the pool path, free space on that pool, each account's last snapshot, and the last result of each cloud source. As root it also rewrites `/var/lib/xgbackup/status.json`.

`ls` with no flags lists snapshot names. Add `--snapshot` to list accounts in that snapshot. Add `--client` to list that account's files. A directory name ends with `/`. `--path` walks into a folder. An empty folder prints `(empty)`.

## Restore

```sh
sudo xgbackup restore --client xgb-demo --snapshot snap-20261029 --path nested/sample.txt --dest /tmp/sample.txt
sudo xgbackup restore --client xgb-demo --snapshot snap-20261029 --path . --dest /xgback/restore/xgb-demo
sudo xgbackup restore --all --snapshot snap-20261029 --dest /xgback/restore/all
```

`--path` is relative to that account's files in the snapshot. `.` is the whole account. `--all` restores every account in the snapshot and does not take `--client` or `--path`.

The destination should be outside `/xgback/drop`, so the next snapshot does not freeze the restored copy. The command does not write into the live drop.

## Menu

```sh
xgbackup menu
```

This is the login shell of `admin`. It has two screens: this machine's address, and which machines may open the web UI. It needs a terminal. A command run over SSH still runs; only a real login starts this screen.

## Web allow-list

```sh
sudo xgbackup web allow any
sudo xgbackup web allow 10.4.1.0/24,10.11.0.0/24
```

`any` lets every address open the web UI. Otherwise each entry is a prefix, such as `10.4.1.5/32` for one machine. The list is checked before the login page. Saving it restarts the web service. The menu can widen the list when a saved list locks the browser out.

The service listens on `https://<vault>/` (port 443) unless `/etc/xgbackup/config.json` has a different `web.listen`.

## Samba allow-list

```sh
sudo xgbackup smb allow any
sudo xgbackup smb allow 10.4.1.0/24
```

`any` is the start. A narrower list is written into Samba `hosts allow` and into a firewall rule for TCP port 445. A machine off the list cannot open the shares. SSH and rsync are not limited by this list or by the web list.

## Copy another vault

The vault you are on pulls current files into itself. Snapshots are not copied.

```sh
sudo xgbackup copy --from /mnt/old/xgback
sudo xgbackup copy --from /mnt/old/xgback --yes
sudo xgbackup copy --host OTHER --user PULL --key /root/pull.key --remote-pool /xgback --accept-host --yes
```

Without `--yes` the command lists the accounts and does not change the vault. A remote host key is shown once; `--accept-host` saves it. `--port` defaults to 22.

A local source is a pool directory. The command accepts a current pool (`drop/NAME`) and an older pool (`clients/NAME/jail/drop`). The SSH user on the other vault must be able to read that pool. An account backup key cannot.

An account that is missing here is created, and its public key is installed when the source has one. Accounts that exist only on this vault are left in place.

## Cloud sources

The vault pulls one Git, Scp/Rsync, or rclone source into its own drop account. An older `xgb-cloud` account can still hold several sources. The daily time starts at 21:00, before the midnight snapshot. `git` and `rclone` are installed by hand. A disabled drop account is skipped.

```sh
sudo xgbackup cloud add git --name xgbackup --url https://github.com/andyhenson/xgbackup.git
sudo xgbackup cloud add git --name private --url git@github.com:org/repo.git --key /etc/xgbackup/github.key --client xgb-cloud
sudo xgbackup cloud add rclone --name docs --device onedrive --path DocumentsAH
sudo xgbackup cloud list
sudo xgbackup cloud run
sudo xgbackup cloud run --name docs
sudo xgbackup cloud remove docs
sudo xgbackup cloud schedule 21:00
sudo xgbackup cloud schedule off
```

A git URL must not contain a token. A private repo uses an SSH URL and a key file on the vault. An rclone device is created with `rclone config` (`RCLONE_CONFIG=/etc/xgbackup/rclone.conf`) or with **Set up rclone** on the web page. `schedule off` disables the cloud timer.

## Access list

```sh
sudo xgbackup access list
sudo xgbackup access setup add USER
sudo xgbackup access restore add USER --client xgb-demo --prefix nested
```

`access list` prints who may change the vault and who may restore. `access setup add` records a setup user. `access restore add` records a restore rule. `--client` defaults to `*` (every account). `--prefix` limits the path inside that account. These rules apply when a restore is checked against a user. The web login itself is the `admin` password.

## Commands the current login does not use

These still run. The web login does not ask for them.

```sh
sudo xgbackup web user add USER --email ADDRESS
sudo xgbackup web totp USER
sudo xgbackup web approve
```

`web user add` asks for a password and stores a separate web user. `web totp` prints an authenticator URL for that user. `web approve` prints a code for the old browser cookie. A password that matches the `admin` account is accepted first.

## xgbackup-sync

This is the optional push program for Windows, Mac, and Linux. rsync or Samba can be used instead. It writes the same drop.

```text
xgbackup-sync menu
xgbackup-sync run
xgbackup-sync -host VAULT -user NAME -key NAME.key -src DIR
```

`menu` saves the vault, the key, the host key, and the source folders, and can set a daily time. `run` is what that schedule calls. A later push can pass only `-src`. Unchanged files are reported as identical. Exit 0 is success, 2 is unreachable, 3 is auth failed, 4 is disk full.

The profile is `%USERPROFILE%\.xgbackup` on Windows and `~/.xgbackup` on Mac and Linux. See `packaging/client/README.txt`.
