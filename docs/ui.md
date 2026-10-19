# Menus, web UI, and Samba

The CLI stays. People use the menu and the web UI without logging in as root.

## List

```sh
xgbackup ls
xgbackup ls --snapshot daily-20261012
xgbackup ls --snapshot daily-20261012 --client xgb-demo --path nested
xgbackup status
```

These work for a logged-in user. The vault query service reads the snapshots. The user does not become root, and a backup key still cannot delete history.

Restore is not done on the vault. A restore is made onto another machine.

## Console menu

```sh
xgbackup menu
```

The menu shows status, lists snapshots, browses files, and configures the web UI. It does not take snapshots and it does not restore files onto this machine. Snapshots are taken by the timers.

The first time the web UI is configured from this menu, the console menu service and the web service are enabled.

## Web UI

The web UI is HTTPS, on the address chosen in the menu, so it can be opened without WireGuard. The certificate is created on the vault. A browser will warn until that certificate is trusted.

The menu asks which checks to require. `required` is any mix of `ip`, `cookie`, `password`, and a second factor: `totp` (Google Authenticator) or `email`. If none are selected, password is required.

```sh
xgbackup web totp USER
xgbackup web approve
```

`web approve` prints a code. Enter it in the browser to store the cookie that permits logon.

## Permissions

- **Backup.** An `xgb-*` key can write only to that client's drop. It cannot read snapshots and it cannot configure the web UI.
- **Setup.** A user who configures the web UI is recorded as a setup user. Later changes are limited to setup users.
- **Restore.** Restore permissions still apply when a restore is run for another machine. They are not a menu item on the vault.

```sh
xgbackup access list
```

## Samba

```sh
sudo xgbackup smb sync
sudo smbpasswd -a xgb-demo
```

Each client gets a writable share of its drop. `xgbackup-snaps` is a read-only share of the snapshot tree for setup and restore users. On the LAN, map the share. When the path crosses the internet, connect WireGuard first and map the share at the vault's tunnel address. See [vpn-offsite.md](vpn-offsite.md).

## Vault copy

The destination vault pulls current client files. Snapshots are not copied.

```sh
xgbackup copy --from /mnt/old/var/lib/xgbackup/pool --yes
xgbackup copy --host OTHER --user PULL --key /root/pull.key --remote-pool /var/lib/xgbackup/pool --accept-host --yes
```

Without `--yes` the command lists the clients and does not change the vault. A remote host key is shown once; `--accept-host` saves it.

The console menu has **Copy another vault**. The web UI has **Copy a vault** for a setup user. Both ask before a live drop is replaced.

A local source is a mounted pool path, the directory that contains `clients/`. Public keys are read from `clients/<name>/key.pub`, or from `etc/xgbackup/clients` when the pool path ends in `var/lib/xgbackup/pool`. A remote SSH user must be able to read that pool. A client backup key cannot: those accounts are jailed in their own drop.

Each source client is created here when it is missing, and its public key is installed. An existing client keeps its key when the source has no public key to install. Clients that exist only on this vault are left in place.

## Cloud sources

The vault pulls a git mirror, or a folder from an rclone device, into a client drop. The default client is `xgb-cloud`. The daily timer is 21:00. The daily snapshot stays at midnight.

```sh
sudo xgbackup cloud add git --name xgbackup --url https://github.com/andyhenson/xgbackup.git
sudo xgbackup cloud add rclone --name docs --device onedrive --path DocumentsAH
sudo xgbackup cloud run --name docs
sudo xgbackup cloud schedule 21:00
sudo xgbackup cloud schedule off
```

`git` and `rclone` are installed by hand. A git URL must not contain a token. A private GitHub repo uses an SSH key under `/etc/xgbackup` and a `git@github.com:org/repo.git` URL. An rclone device is created with `rclone config` (`RCLONE_CONFIG=/etc/xgbackup/rclone.conf`) or with **Set up rclone** on the web page. The menu has **Cloud sources**. `xgbackup status` includes the last result for each source.

## Sync client

`xgbackup-sync menu` configures a Windows, Mac, or Linux client: vault address, host key, source folders, backup now, and a daily schedule. `xgbackup-sync run` is what the schedule calls. See `packaging/client/README.txt`.
