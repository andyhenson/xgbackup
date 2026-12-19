# Menu, web UI, and Samba

Install the package from the apt repository first. See [install.md](install.md). Day-to-day setup is the web UI. The console menu only sets this machine's address and which machines may open the web UI. The same actions exist as commands. The command list is [commands.md](commands.md).

## Menu

```sh
xgbackup menu
```

This is the login shell of `admin`. It needs a terminal. It has two screens:

- This machine's address, prefix, gateway, and DNS. That screen runs `xgbackup net set`. If `/etc/xgbackup/set-ip` exists, that program is run instead.
- Which machines may open the web UI. The list starts as any address. If a saved list locks the browser out, widen it from this screen.

Status, snapshots, browse, restore, cloud, and copy are on the web UI.

## Web UI

Open `https://` plus the vault address. No port. The service listens on port 443 unless `web.listen` in `/etc/xgbackup/config.json` says otherwise. The certificate is created on the vault. The browser warns until you trust it.

Log in with the `admin` password. `xgbackup passwd` sets that password. It is the console login and the web login.

The pages cover vault status, accounts, snapshot browse, restore, copying another vault, cloud sources, the web allow-list, the Samba allow-list, and the password. A restore is written under `/xgback/restore/` so the next snapshot does not include it.

An address outside the web allow-list sees "address not allowed" and no login form.

## Samba

```sh
sudo xgbackup smb sync
sudo smbpasswd -a NAME
sudo xgbackup smb allow 10.4.1.0/24
```

Each account gets a writable share of `/xgback/drop/NAME`. `xgbackup-snaps` is a read-only share of the snapshots. `smb allow any` leaves the shares open. A narrower list is applied in Samba and on TCP port 445. SSH and rsync are not limited by that list.

## Sync client

`xgbackup-sync menu` configures a Windows, Mac, or Linux machine that uses the sync program instead of plain rsync. See [commands.md](commands.md) and `packaging/client/README.txt`.
