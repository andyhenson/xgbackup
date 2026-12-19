# Web pages

Drop accounts, access accounts, VPN, cloud, network, and disks are configured in the web UI.

`xgbackup init` with no `--device` starts the services and creates `/xgback` without a btrfs volume. The disks page creates that volume.

`xgbackup net set --address ADDR --prefix BITS --gateway ADDR --dns ADDR` sets this machine's address. The console menu runs the same command. If `/etc/xgbackup/set-ip` exists, the network page will not edit the address, and that program is run instead.

WireGuard and OpenVPN client profiles are stored under `/etc/xgbackup/vpn.json`, `/etc/wireguard/`, and `/etc/openvpn/client/`.

Access accounts are read-only SSH and Samba logins for selected snapshot folders. They are not the setup-user list. `xgbackup access list` still prints setup and restore rules.
