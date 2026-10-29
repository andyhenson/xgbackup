# Restore from a snapshot

Snapshots live under `/xgback/snap/snap-YYYYMMDD/`. The snapshot directory is one read-only btrfs snapshot of `/xgback/drop`, so it holds every account. Client keys cannot read it.

Hourly names, when hourly is enabled, keep the hour (`snap-20261012T23`).

List snapshot names:

```sh
sudo ls /xgback/snap
sudo ls /xgback/snap/snap-20261012
```

Copy one file out. `--path` is relative to that client's files in the snapshot:

```sh
sudo xgbackup restore \
  --client xgb-demo \
  --snapshot snap-20261012 \
  --path nested/sample.txt \
  --dest /tmp/sample.txt
```

Check the copy, then put it back on the workstation yourself. The restore command does not write into the live drop, so it does not change what the next snapshot will see.

## Drill

On a vault that already has `xgb-demo`:

```sh
sudo mkdir -p /tmp/xg-restore-src
echo vault-drill > /tmp/xg-restore-src/sample.txt
sudo xgbackup-sync -host 127.0.0.1 -user xgb-demo \
  -key /etc/xgbackup/clients/xgb-demo.key \
  -src /tmp/xg-restore-src -known-hosts /root/.ssh/known_hosts
sudo xgbackup snapshot --schedule daily
snap=$(sudo ls /xgback/snap | grep '^snap-' | sort | tail -1)
echo changed-later | sudo tee /xgback/drop/xgb-demo/sample.txt
sudo xgbackup restore --client xgb-demo --snapshot "$snap" --path sample.txt --dest /tmp/restored-sample.txt
sudo grep -q vault-drill /tmp/restored-sample.txt
```

`/tmp/restored-sample.txt` contains `vault-drill`. The live drop contains `changed-later`. That is the snapshot boundary.

`tests/acceptance.sh` runs this drill, plus the check that the demo client cannot delete the snapshot.
