#!/usr/bin/env python3
"""Render an isolated PostgreSQL check for a synthetic Longhorn backup."""

import argparse
import json
import re
from pathlib import Path

DRIVER = "driver.longhorn.io"
SNAPSHOTS = "snapshot.storage.k8s.io"
CHECK = """set -eu
export PGDATA=/restore/pgdata
test "$(cat "$PGDATA/PG_VERSION")" = 17
work=$(mktemp -d)
trap 'pg_ctl -D "$PGDATA" -m immediate -w stop >/dev/null 2>&1 || true' EXIT
printf 'local all all trust\n' > "$work/pg_hba.conf"
pg_ctl -D "$PGDATA" -w -t 60 -l "$work/postgres.log" \
    -o "-c listen_addresses='' -k $work -c hba_file=$work/pg_hba.conf" start
result=$(psql -XAt -v ON_ERROR_STOP=1 -h "$work" -U postgres -d restore_fixture \
    -c "SELECT count(*) = 1 AND bool_and(id = 1 AND marker = 'rendimiento-restore-fixture') FROM restore_probe")
test "$result" = t
echo 'Restored Longhorn volume: PostgreSQL 17 and fixture row verified'
"""


def render(snapshot, content, storage_class, backup, run):
    meta = snapshot["metadata"]
    status = snapshot["status"]
    namespace = meta["namespace"]
    if not re.fullmatch(r"rendimiento-restore-[a-z0-9-]{1,42}[a-z0-9]", namespace):
        raise ValueError("use a dedicated rendimiento-restore-* test namespace")
    if not re.fullmatch(r"[a-z0-9]{8,16}", run):
        raise ValueError("run ID must be 8–16 lowercase letters or digits")
    if snapshot["kind"] != "VolumeSnapshot" or meta.get("labels", {}).get("rendimiento.ai/restore-fixture") != "true":
        raise ValueError("snapshot must be explicitly marked as a synthetic fixture")
    if meta.get("deletionTimestamp") or status.get("readyToUse") is not True or not status.get("restoreSize"):
        raise ValueError("snapshot must be ready and have a known restore size")

    spec = content["spec"]
    ref = spec["volumeSnapshotRef"]
    key = f'{backup["volume"]}/{backup["backup"]}'
    handle = spec.get("source", {}).get("snapshotHandle") or content.get("status", {}).get("snapshotHandle")
    if (
        content["kind"] != "VolumeSnapshotContent"
        or content["metadata"].get("deletionTimestamp")
        or status.get("boundVolumeSnapshotContentName") != content["metadata"]["name"]
        or (ref.get("namespace"), ref.get("name"), ref.get("uid")) != (namespace, meta["name"], meta["uid"])
        or spec.get("driver") != DRIVER
        or handle not in {f"bak://{key}", f"bs://{key}"}
        or spec.get("deletionPolicy") != "Retain"
    ):
        raise ValueError("snapshot content must retain the exact Longhorn backup selected by preflight")
    if storage_class["kind"] != "StorageClass" or storage_class["provisioner"] != DRIVER:
        raise ValueError("storage class must use the Longhorn CSI driver")
    if storage_class.get("reclaimPolicy", "Delete") != "Delete" or storage_class.get("parameters", {}).get("fromBackup"):
        raise ValueError("use a scratch storage class with Delete reclamation and no preset backup")

    name = f"longhorn-restore-{run}"
    labels = {"rendimiento.ai/restore-drill": run}
    metadata = {"namespace": namespace, "name": name, "labels": labels}
    security = {"runAsNonRoot": True, "runAsUser": 70, "runAsGroup": 70, "seccompProfile": {"type": "RuntimeDefault"}}
    return {"apiVersion": "v1", "kind": "List", "items": [
        {
            "apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": metadata,
            "spec": {"podSelector": {"matchLabels": labels}, "policyTypes": ["Ingress", "Egress"]},
        },
        {
            "apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": metadata,
            "spec": {
                "storageClassName": storage_class["metadata"]["name"],
                "accessModes": ["ReadWriteOnce"],
                "resources": {"requests": {"storage": status["restoreSize"]}},
                "dataSource": {"apiGroup": SNAPSHOTS, "kind": "VolumeSnapshot", "name": meta["name"]},
            },
        },
        {
            "apiVersion": "batch/v1", "kind": "Job", "metadata": metadata,
            "spec": {"activeDeadlineSeconds": 600, "backoffLimit": 0, "ttlSecondsAfterFinished": 3600,
                "template": {"metadata": {"labels": labels}, "spec": {
                    "restartPolicy": "Never", "automountServiceAccountToken": False, "securityContext": security,
                    "volumes": [{"name": "copy", "persistentVolumeClaim": {"claimName": name}}],
                    "containers": [{
                        "name": "verify", "image": "postgres:17-alpine", "command": ["sh", "-ec", CHECK],
                        "securityContext": {"allowPrivilegeEscalation": False, "capabilities": {"drop": ["ALL"]}},
                        "resources": {"requests": {"cpu": "100m", "memory": "128Mi"}, "limits": {"cpu": "1", "memory": "512Mi"}},
                        "volumeMounts": [{"name": "copy", "mountPath": "/restore"}],
                    }],
                }},
            },
        },
    ]}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("snapshot", "content", "storage-class", "backup"):
        parser.add_argument(f"--{name}", type=Path, required=True)
    parser.add_argument("--run", required=True)
    args = parser.parse_args()
    try:
        resources = [json.loads(path.read_text()) for path in
                     (args.snapshot, args.content, args.storage_class, args.backup)]
        result = render(*resources, args.run)
    except (OSError, KeyError, TypeError, AttributeError, ValueError):
        parser.exit(1, "restore inputs do not match the synthetic test requirements; see the reliability guide\n")
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
