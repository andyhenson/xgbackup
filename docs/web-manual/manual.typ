#set document(title: "XG Backup web interface", author: "XG Backup")
#set page(paper: "a4", margin: 2cm)
#set heading(numbering: "1.")
#set par(justify: true)

#align(center)[
  #text(size: 22pt, weight: "bold")[XG Backup]
  #linebreak()
  #text(size: 14pt)[Web interface]
  #linebreak()
  Version 0.9.0
]

#outline()

= How to open it

Open `https://` and the vault address. There is no port number. The certificate is the vault's own, so the browser warns until it is trusted.

Log in with the `admin` password. After login the menu stays on the left. The home page shows the version, the latest snapshot, backup status, disk status, and how full the disk is.

The console menu is not the login shell until Secure mode is turned on. It only sets this machine's address and which machines may open the web pages.

Screenshots of each page belong in `img/` next to this file, taken from a test vault after 0.9.0 is installed. This edition is the text of every button.

= System

System is the first group in the left menu. These are machine settings.

== Configure Network

Shows the address, prefix, gateway, DNS, and whether DHCP is on. Edit changes them. If `/etc/xgbackup/set-ip` exists, that program owns the address and the page will not change it. When the machine has more than one Ethernet port, edit can bond them, and it asks before it does.

== Configure IP filters

One list for the web UI and one for Samba. Each can be disabled, this machine only, this machine plus VPN, the LAN plus VPN, any address, or a list of networks you type. Saving a web list that excludes the browser you are using asks you to confirm. The console menu can widen the web list again.

== Configure Timezone and NTP

The timezone is a drop-down of the zones the system knows. NTP has an Enable box. The server field shows `pool.ntp.org` when nothing has been saved, and you can change it. Save stores the server. Sync Now asks the time service to catch up. Clearing Enable turns NTP off.

== Configure Disks

If `/xgback` is not a btrfs pool yet, the page lists volumes and greys out the ones that hold the running system. Choose an empty volume and create the pool. That creates the folder group `main`. After that the page can add a disk or replace one. Both ask for confirmation.

== Configure Security

The page shows the level: *User managed* or *Secure*. A new install is User managed.

*Set Secure Mode* is shown only while the machine is user managed. It cannot be undone. It locks the root password and root SSH login, enforces the AppArmor profiles for the `xgbackup` command and the web service, and makes the two-screen menu the login shell of `admin`. If any other user can use sudo, the page names that user. Test this only on the test VM, and only when no other sudo users exist.

== Configure Admin password

The new password becomes the `admin` login and the web login. It must be at least 8 characters and must not contain spaces. Type it twice.

== Reboot

Asks for confirmation, then reboots the machine.

== Poweroff

Asks for confirmation, then powers the machine off.

= Manage accounts

One page for folder groups, folders, drop accounts, access accounts, and VPNs.

A *folder group* is a btrfs subvolume. `main` is created with the disk and cannot be removed. Add names another group. The schedule on a group is daily or hourly, with how many hourly, daily, weekly, monthly, and yearly snapshots to keep. The defaults are 23, 6, 3, 11, and 10. Hourly applies only when the frequency is hourly.

A *folder* is where a machine writes its backup. It belongs to one group and has exactly one drop account. Add folder asks for the group, the folder name, the drop account, and the kind: SCP/rsync, Windows share, or cloud. One drop account may be used on several folders. Removing a folder deletes that directory and leaves the account if another folder still uses it.

*Drop accounts* are the Linux users that write those folders. The list under the folder forms is the same add, edit, and delete list as before: a public key for SCP/rsync, a Samba password for a Windows share, and a link to the cloud page for a cloud folder.

*Access accounts* are linked from this page. An access account reads the live folders and the same paths inside snapshots. Edit chooses one folder, several, or all. It cannot write.

*VPNs* are linked from this page. Each VPN has a VPN name, not an account name. WireGuard can generate a key pair or take the other end's public key. OpenVPN takes an ovpn file. Each one can be enabled or disabled.

= Manage cloud backups

A cloud entry is a folder, so it also appears in the folder list. This page is the extra cloud configuration: Git, Scp/Rsync, or an rclone remote, run now, and the daily time. Set up rclone opens rclone's own pages through this site.

= Manage monitoring

The page stores the monitor account, the machine name, the password, the device tag, and whether uploads are on. No file data is uploaded.

*Check connection* uploads the last snapshot details once. The message says *connection failure* when the vault cannot reach the monitor, *password failure* when the monitor rejects the password, and *some other issue* for anything else.

= Software upgrade

The schedule is off, every night, or one day a week, with a time and a window. Save stores it.

*Upgrade now* updates the package list and installs `xgbackup`.

*Use testing repository* sits in white on a white background until it is ticked. After it is ticked the words "Use testing repository" show, and apt uses the testing suite. Untick it to use the public suite again. The box can be clicked while it is hidden if you know where it is.

New packages built on debian-dev are published to the testing suite. Moving a package into the public suite is a later step, `publish.sh --suite xgbackup`.

= Vault copy

This copies an old vault or a disk onto this one. The job is remembered, so you can leave the page and come back. A large copy can take days.

First choose a local disk path or a network host. For a host, give the address and a user. A share name is used if the host is not reachable by SSH. The page decides SMB or rsync over SSH from what answers.

When the source can be seen:

- *Copy all folders* is shown for an xgbackup vault. It creates a local drop folder for each remote folder and lists them. It does not start the copy.
- *Add folder group* is the way to bring snapshots across. Snapshots belong to a group, not to one folder, so this maps every folder in the group.
- *Add folder* maps one remote path onto one local drop folder, creating the local folder if it is missing. Use it for a plain disk or share, or for the current files of one folder.

Each of those asks:

- Which snaps: Current only, Current and Yearly snaps, or Current, Monthly and Yearly snaps.
- Current from: Latest snap, or the name of one snapshot.
- Copy snapshots: when ticked, the latest snapshot and the monthly and yearly snapshots are created as read-only snapshots on this box. Daily and weekly snapshots are not copied as snapshots.

*Start Copy* is shown once at least one folder is listed. Until then the page says "Copying not started yet; click Start Copy to start". While it runs, each row shows a percent. When everything has finished the page says "Copy completed ok". A row shows the name, the path it came from, which snaps, and current from, and it can be removed before it has finished.

The current snapshot is copied first, then the files land in the drop folders, then earlier monthly and yearly snapshots. Each copy uses rsync with checksums so unchanged content is not written again.

= View snapshots

One table for each folder group. The columns are Daily, Weekly, Monthly, and Yearly. Hourly is a column only when that group takes hourly snapshots. A cell says Yes when that snapshot is one of the snapshots that tier is still keeping. A snapshot can be in more than one column. The last column is the incremental size in megabytes, the space that snapshot adds, when btrfs can report it. Choose a snapshot name to open the folders inside it.
