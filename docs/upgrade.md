# Software upgrades

The web page **Configure Software Upgrade** sets a systemd timer, `xgbackup-upgrade.timer`. A new install runs it nightly at 18:00. The timer waits a random time up to 90 minutes (`RandomizedDelaySec=90m`), so the window shown on the page is two hours: 18:00–20:00. The start time is the value saved on the page. Weekly uses the chosen day and the same window.

The timer runs `apt-get update` and `apt-get -y upgrade`.

## Major upgrades, not built yet

A major upgrade, such as the next Debian release (expected summer 2027), is announced by publishing updated xgbackup packages. The code for that announcement should be in place by October 2027, for an upgrade window in Q4 2027 or Q1 2028.

When a major upgrade is announced, the page will show:

- Major upgrade due. It will be automatically installed on a date.
- The date is chosen at random by this machine, inside a 90 day window, when the upgrade is announced.
- **Cancel Major Upgrade** leaves the text as: Major upgrade due. It must be applied manually.
- **Major Upgrade Tonight** runs it in the next normal window.
- **Major Upgrade Now** runs it immediately.

Until that code exists, the page stays silent when no major upgrade is due. A minor upgrade still installs through the normal window.
