xgbackup-sync pushes a local directory into your drop area on an XG Backup vault.

Install, per user, without an administrator:

  Windows:  powershell -ExecutionPolicy Bypass -File install.ps1
            The program is then %LOCALAPPDATA%\xgbackup\xgbackup-sync.exe
  Mac:      sh install.sh
            The program is then ~/.local/bin/xgbackup-sync
            macOS warns about an unsigned program. Allow it with:
              xattr -d com.apple.quarantine ~/.local/bin/xgbackup-sync

Open the menu:

  xgbackup-sync menu

The menu saves the vault address, user, key, host key, and source folders in
%USERPROFILE%\.xgbackup on Windows, and in ~/.xgbackup on Mac and Linux.
It can back up now, or set a daily time. Windows uses Task Scheduler
(the task is named "XG Backup"). Mac uses a LaunchAgent. Linux uses a
systemd user timer. The schedule runs:

  xgbackup-sync run

One source folder is pushed to /drop. Several folders each go to
/drop/<folder name>.

The first connection shows the vault host key fingerprint. Accept it when
it is your vault. OpenSSH is not required.

Flags still work. This example saves the profile, including the source folder:

  xgbackup-sync -host VAULT -user xgb-demo -key xgb-demo.key -src DIR

A later run can pass only -src. Unchanged files are reported as identical.

Exit codes:
  0 success
  2 unreachable
  3 auth failed
  4 disk full
  1 other error

A failed push does not delete read-only snapshots already taken on the vault.
Offsite vaults should be reached through a VPN. Put the vault's WireGuard
address in the menu. See the vault docs/vpn-offsite.md.
