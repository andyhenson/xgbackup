# Status file and monitor upload

XG Monitor is not part of this repository. The vault writes a local JSON file, and after a daily or hourly snapshot it can POST a short status to the monitor. The upload contains no file names and no file contents. Weekly, monthly, and yearly runs do not upload. They keep or drop the same night's snapshot.

The header fields and the `OK` / `Warn` / `Fail` words are described in MONITORING.md. The delay and the ten retries are described in MONITORING-tools.md.

## Local status

Path: `/var/lib/xgbackup/status.json`

Updated by `xgbackup status` and by every `xgbackup snapshot` run.

```json
{
  "vault_id": "6b9c1c0e-3e1a-4f2b-9a1d-0c5e8a7b6d11",
  "time": "2026-09-27T17:00:00Z",
  "version": "VERSION",
  "latest_snapshot": "snap-20261029",
  "backup_status": "good",
  "disk_status": "good",
  "disk_used_percent": 12,
  "pool_free_bytes": 19327352832,
  "pool_total_bytes": 21474836480,
  "clients": [
    {
      "name": "xgb-demo",
      "last_snapshot": "snap-20261029",
      "last_snapshot_time": "2026-09-27T17:00:01Z",
      "last_snapshot_ok": true,
      "last_error": ""
    }
  ]
}
```

- `version` — `xgbackup version`
- `latest_snapshot` — newest `snap-` directory name, or empty
- `backup_status` — `good`, or the account errors
- `disk_status` — `good`, or why the pool could not be read
- `disk_used_percent` — percent of the pool that is used

Required fields:

- `vault_id` — stable id created by `init`
- `time` — RFC3339 UTC time when this file was written
- `pool_free_bytes` — bytes available on the btrfs pool
- `clients` — one object per client
- `clients[].name`
- `clients[].last_snapshot` — snapshot directory name, or empty when none exist
- `clients[].last_snapshot_ok` — false when the last attempt failed or no snapshot exists yet
- `clients[].last_error` — empty on success; `no snapshot yet` before the first snapshot

Additional fields a reader can ignore:

- `pool_total_bytes`
- `clients[].last_snapshot_time` — RFC3339 UTC time of the last recorded attempt

A quiet failure is `last_snapshot_ok: false` or a `time` that stops advancing. Low space is a falling `pool_free_bytes`.

## Upload

Configure Monitoring stores the on/off switch and the monitor tag in `/etc/xgbackup/config.json`. The tag is a name in `/etc/xgbackup/monitors.json`. The account, the machine name, and the password are stored in `/etc/xgbackup/monitor-auth.json` mode `0600`. A blank name uses the hostname. A blank password on that page keeps the saved password.

After a daily or hourly snapshot has been taken (or was already present), `xgbackup snapshot` starts `xgbackup-monitor-upload.service` and returns. That oneshot runs `xgbackup monitor upload`. It draws one random `R`, waits `R % 600` seconds, then POSTs compact JSON to the tag's URL. A failure waits `30 + (R % 127)` seconds and tries again, up to 10 times. Each attempt uses the UTC hour at that moment as `Date` (`yyyymmddThh`). A 2xx response, including a duplicate hour, is success.

`good` in the local file is sent as `OK`. An account whose only error is `no snapshot yet` is `Warn`. Any other backup problem is `Fail`. An unreadable pool is `DiskStatus` `Fail`. A btrfs filesystem with a missing member is `Warn`. `Disks` is omitted when the pool has a single device. `Backups` is omitted first, then `Disks`, if the body including the password would be longer than 999 characters.

The last result is `/var/lib/xgbackup/monitor-upload.json`, and the monitoring page shows it. A failed upload does not fail the snapshot. If the upload is on but the URL, account, name, or password is missing, that file records the failure immediately and the wait does not start.
