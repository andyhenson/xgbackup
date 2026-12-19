# xgbackup commands

`xgbackup` is the vault command. Run it with no arguments to print a short list. The installed copy is `/usr/share/doc/xgbackup/commands.md`.

This layout does not upgrade an older pool. Install it on a fresh machine and create a fresh btrfs volume. See [install.md](install.md).

## Who can run a command

Root can run every command.

A user in the group `xgbackup` can run the commands that change the vault. The `admin` account is in that group. The program re-runs itself with `sudo` for those commands.

These commands stay as the user who typed them:

- `xgbackup version`
- `xgbackup menu`
- `xgbackup ls`
- `xgbackup status`

## Where the files are

A folder group is one btrfs subvolume. `init` creates the group `main`.

| What | Path |
| --- | --- |
| Live files for a folder | `/xgback/GROUP/FOLDER/` |
| One snapshot of that group | `/xgback/snap/GROUP/snap-YYYYMMDD/` |
| An hourly snapshot | `/xgback/snap/GROUP/snap-YYYYMMDDThh/` |
| A restore written on the vault | `/xgback/restore/` |
| Config | `/etc/xgbackup/config.json` |

A drop folder has one drop account. That account is the Linux user that may write the folder. An access account reads folders, or `all`.

## Pool

```sh
sudo xgbackup init --device /dev/nvme1n1
```

Formats that disk as btrfs when it has no filesystem, mounts it at `/xgback`, and creates the folder group `main`. It does not create a demo account. It does not make the menu the login shell of `admin`.

## Folder groups and folders

```sh
sudo xgbackup group list
sudo xgbackup group add NAME
sudo xgbackup group remove NAME
sudo xgbackup group schedule NAME daily
sudo xgbackup group schedule NAME hourly hourly 23 daily 6 weekly 3 monthly 11 yearly 10
sudo xgbackup folder add GROUP/NAME --account USER --kind ssh
sudo xgbackup folder list
sudo xgbackup folder remove GROUP/NAME
```

Frequency is `daily` or `hourly`. The default keeps are hourly 23, daily 6, weekly 3, monthly 11, yearly 10. Hourly keep applies when the frequency is hourly. One `snap-YYYYMMDD` can count as daily, weekly, monthly, and yearly. It is removed only when every tier has released it.

`--kind` is `ssh`, `smb`, or `cloud`. The drop account is chosen on the folder. One account can own several folders. Each folder has one drop account.

`xgbackup account add NAME` still creates an SSH drop folder of that name in `main`.

## Access accounts

```sh
sudo xgbackup access list
sudo xgbackup access setup add USER
sudo xgbackup access restore add USER --client NAME --prefix nested
```

An access account can read selected folders or every folder. The web page is where that list, including `all`, is edited.

## Snapshots

```sh
sudo xgbackup snapshot --schedule daily
sudo xgbackup snapshot --schedule hourly --group main
```

`--schedule` is `hourly`, `daily`, `weekly`, `monthly`, or `yearly`. Daily, weekly, monthly, and yearly write `snap-YYYYMMDD` for every group. Hourly writes `snap-YYYYMMDDThh` only for groups whose frequency is hourly. `--group` limits the run to one group.

## Secure mode

```sh
sudo xgbackup secure
```

This cannot be undone. It locks the `root` password and SSH login for root, enforces the AppArmor profiles, and sets the login shell of `admin` to the menu. If any other user can use sudo, the command prints that user. Until this is run, the machine is user managed and `admin` keeps a normal shell.

## This machine's address

```sh
sudo xgbackup net set --address 10.4.1.33 --prefix 24 --gateway 10.4.1.1 --dns 10.4.1.1
```

## Password

```sh
sudo xgbackup passwd
```

Sets the `admin` password. That password is the console login and the web login.

## Status, listing, and restore

```sh
xgbackup status
xgbackup ls
xgbackup ls --snapshot snap-20261214
sudo xgbackup restore --client NAME --snapshot snap-20261214 --path . --dest /xgback/restore/NAME
sudo xgbackup restore --all --snapshot snap-20261214 --dest /xgback/restore/all
```

## Menu

```sh
xgbackup menu
```

Two screens: this machine's address, and which machines may open the web UI. It is the login shell of `admin` only after Secure mode.

## Web and Samba allow-lists

```sh
sudo xgbackup web allow any
sudo xgbackup web allow 10.4.1.0/24
sudo xgbackup smb allow 10.4.1.0/24
sudo xgbackup smb sync
```

## Vault copy

The copy is stored in `/var/lib/xgbackup/copy-job.json` and run by `xgbackup-copy.service`, so it continues after you leave the page.

```sh
sudo xgbackup copy status
sudo xgbackup copy start
sudo xgbackup copy run
```

The web page attaches a local disk or a network host, queues folders or a whole folder group, then starts the copy. `copy run` is what the service calls. A one-shot copy of current drops is still:

```sh
sudo xgbackup copy --from /mnt/old/xgback --yes
sudo xgbackup copy --host OTHER --user PULL --key /root/pull.key --remote-pool /xgback --accept-host --yes
```

## Monitoring and upgrade

```sh
sudo xgbackup monitor upload
sudo xgbackup monitor check
sudo xgbackup upgrade now
sudo xgbackup upgrade testing on
sudo xgbackup upgrade testing off
```

`monitor check` uploads the last snapshot details once. It reports a connection failure, a password failure, or some other issue.

`upgrade testing on` points apt at `s3://files-xgbackup/testing/`. `off` points it at the public `xgbackup` suite. debian-dev publishes new packages to the testing suite with `packaging/apt-repo/publish.sh`. `--suite xgbackup` is the later promotion into the public suite.

## Power

```sh
sudo xgbackup reboot
sudo xgbackup poweroff
```

## Cloud sources

Cloud entries are folders. The extra cloud settings are unchanged:

```sh
sudo xgbackup cloud add git --name xgbackup --url https://github.com/andyhenson/xgbackup.git
sudo xgbackup cloud list
sudo xgbackup cloud run
sudo xgbackup cloud remove docs
sudo xgbackup cloud schedule 21:00
```
