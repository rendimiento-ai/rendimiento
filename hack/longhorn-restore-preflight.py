#!/usr/bin/env python3
"""Select a completed Longhorn backup from exported Kubernetes metadata."""

import argparse
import json
from datetime import datetime
from pathlib import Path
from urllib.parse import parse_qs, urlsplit


class PreflightError(ValueError):
    pass


def s3_location(url):
    parsed = urlsplit(url)
    # Longhorn S3 URLs use bucket@region in the authority.
    if parsed.scheme != "s3" or not parsed.netloc or parsed.fragment:
        raise PreflightError("expected a Longhorn S3 location")
    return (parsed.netloc, parsed.path.rstrip("/")), parsed.query


def select_backup(backups, target, volume):
    if target.get("kind") != "BackupTarget" or target.get("metadata", {}).get("deletionTimestamp"):
        raise PreflightError("expected an active Longhorn BackupTarget")
    if target.get("status", {}).get("available") is not True:
        raise PreflightError("the approved backup target is unavailable")
    location, query = s3_location(target.get("spec", {}).get("backupTargetURL", ""))
    if query:
        raise PreflightError("the approved target URL must identify a storage location")

    candidates = []
    for backup in backups["items"]:
        status = backup.get("status", {})
        if status.get("volumeName") != volume or status.get("state") != "Completed" or status.get("error"):
            continue
        meta = backup.get("metadata", {})
        if meta.get("deletionTimestamp") or not meta.get("name") or not meta.get("uid"):
            continue
        try:
            source, query = s3_location(status.get("url", ""))
            selectors = parse_qs(query, strict_parsing=True)
            snapshot = datetime.fromisoformat(status.get("snapshotCreatedAt", ""))
        except ValueError:
            continue
        if (
            source != location
            or selectors != {"volume": [volume], "backup": [meta["name"]]}
            or snapshot.tzinfo is None
        ):
            continue
        candidates.append((snapshot, meta["name"], meta["uid"]))
    if not candidates:
        raise PreflightError("no completed backup matches the source volume and approved target")
    snapshot, name, uid = max(candidates)
    return {
        "backup": name,
        "backupUID": uid,
        "volume": volume,
        "target": target["metadata"]["name"],
        "snapshotCreatedAt": snapshot.isoformat(),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--backups", required=True, type=Path, help="exported BackupList JSON")
    parser.add_argument("--target", required=True, type=Path, help="approved BackupTarget JSON")
    parser.add_argument("--volume", required=True, help="exact Longhorn source volume name")
    args = parser.parse_args()
    try:
        result = select_backup(
            json.loads(args.backups.read_text()), json.loads(args.target.read_text()), args.volume
        )
    except PreflightError as exc:
        parser.exit(1, f"{exc}\n")
    except (OSError, KeyError, TypeError, AttributeError, ValueError):
        parser.exit(1, "could not read valid Longhorn backup metadata\n")
    print(json.dumps(result))


if __name__ == "__main__":
    main()
