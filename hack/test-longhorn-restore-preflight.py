import runpy
import unittest
from pathlib import Path

module = runpy.run_path(str(Path(__file__).with_name("longhorn-restore-preflight.py")))
select_backup = module["select_backup"]
PreflightError = module["PreflightError"]


def backup(name, snapshot, state="Completed", volume="pvc-source", location="s3://fixtures@region/"):
    return {
        "metadata": {"name": name, "uid": f"uid-{name}"},
        "status": {
            "state": state,
            "volumeName": volume,
            "url": f"{location}?backup={name}&volume={volume}",
            "snapshotCreatedAt": snapshot,
        },
    }


class RestorePreflightTest(unittest.TestCase):
    def setUp(self):
        self.target = {
            "kind": "BackupTarget",
            "metadata": {"name": "fixture-store"},
            "spec": {"backupTargetURL": "s3://fixtures@region"},
            "status": {"available": True},
        }

    def test_selects_latest_eligible_snapshot(self):
        items = [
            backup("old", "2026-12-01T00:00:00Z"),
            backup("good", "2026-12-02T00:00:00Z"),
            backup("incomplete", "2026-12-03T00:00:00Z", state="InProgress"),
            backup("other-target", "2026-12-03T00:00:00Z", location="s3://elsewhere@region/"),
            backup("other-volume", "2026-12-03T00:00:00Z", volume="pvc-other"),
            backup("bad-date", "2026-12-03T00:00:00"),
        ]
        result = select_backup({"items": items}, self.target, "pvc-source")
        self.assertEqual(result, {
            "backup": "good",
            "backupUID": "uid-good",
            "volume": "pvc-source",
            "target": "fixture-store",
            "snapshotCreatedAt": "2026-12-02T00:00:00+00:00",
        })

    def test_rejects_mismatched_backup_url(self):
        row = backup("good", "2026-12-02T00:00:00Z")
        row["status"]["url"] += "&volume=pvc-other"
        with self.assertRaises(PreflightError):
            select_backup({"items": [row]}, self.target, "pvc-source")

    def test_rejects_unavailable_target(self):
        self.target["status"]["available"] = False
        with self.assertRaises(PreflightError):
            select_backup({"items": []}, self.target, "pvc-source")


if __name__ == "__main__":
    unittest.main()
