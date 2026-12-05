import runpy
import subprocess
import unittest
from pathlib import Path

module = runpy.run_path(str(Path(__file__).with_name("longhorn-restore-drill.py")))


class RestoreDrillTest(unittest.TestCase):
    def setUp(self):
        self.snapshot = {
            "kind": "VolumeSnapshot",
            "metadata": {"name": "sample", "namespace": "rendimiento-restore-fixture", "uid": "fixture-uid",
                         "labels": {"rendimiento.ai/restore-fixture": "true"}},
            "status": {"readyToUse": True, "restoreSize": "1Gi", "boundVolumeSnapshotContentName": "content"},
        }
        self.content = {
            "kind": "VolumeSnapshotContent", "metadata": {"name": "content"},
            "spec": {"driver": "driver.longhorn.io", "deletionPolicy": "Retain",
                     "volumeSnapshotRef": {"name": "sample", "namespace": "rendimiento-restore-fixture",
                                           "uid": "fixture-uid"},
                     "source": {"snapshotHandle": "bak://pvc-source/backup-fixture"}},
        }
        self.storage = {"kind": "StorageClass", "provisioner": "driver.longhorn.io",
                        "metadata": {"name": "scratch"}, "reclaimPolicy": "Delete"}

    def render(self):
        return module["render"](self.snapshot, self.content, self.storage,
                                {"volume": "pvc-source", "backup": "backup-fixture"}, "test0001")["items"]

    def test_mounts_new_claim_with_no_service_credentials(self):
        policy, claim, job = self.render()
        self.assertEqual(claim["spec"]["dataSource"]["name"], "sample")
        pod = job["spec"]["template"]
        self.assertEqual(policy["spec"]["podSelector"]["matchLabels"], pod["metadata"]["labels"])
        self.assertEqual(policy["spec"]["policyTypes"], ["Ingress", "Egress"])
        self.assertFalse(pod["spec"]["automountServiceAccountToken"])
        self.assertTrue(pod["spec"]["securityContext"]["runAsNonRoot"])
        self.assertEqual(pod["spec"]["volumes"][0]["persistentVolumeClaim"]["claimName"],
                         claim["metadata"]["name"])
        subprocess.run(["sh", "-n"], input=module["CHECK"], text=True, check=True)

    def test_rejects_local_snapshot(self):
        self.content["spec"]["source"]["snapshotHandle"] = "snap://pvc-source/backup-fixture"
        with self.assertRaises(ValueError):
            self.render()

    def test_rejects_stale_snapshot_binding(self):
        self.content["spec"]["volumeSnapshotRef"]["uid"] = "stale"
        with self.assertRaises(ValueError):
            self.render()

    def test_rejects_unmarked_snapshot(self):
        del self.snapshot["metadata"]["labels"]
        with self.assertRaises(ValueError):
            self.render()


if __name__ == "__main__":
    unittest.main()
