package restoredrill

import (
	"errors"
	"net/url"
	"os/exec"
	"strings"
	"testing"

	errs "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	validationfield "k8s.io/apimachinery/pkg/util/validation/field"
)

func TestLatestBackup(t *testing.T) {
	target, _ := url.Parse("s3://fixture@local/")
	item := func(name, location, created, state string) unstructured.Unstructured {
		u := lh("Backup", "longhorn-system", name)
		u.Object["status"] = map[string]any{
			"url":               location + "?backup=" + name + "&volume=source",
			"snapshotCreatedAt": created, "state": state, "volumeSize": "1073741824", "volumeName": "source",
		}
		return *u
	}
	items := []unstructured.Unstructured{
		item("older", "s3://fixture@local/", "2026-12-01T00:00:00Z", "Completed"),
		item("wanted", "s3://fixture@local/", "2026-12-02T00:00:00Z", "Completed"),
		item("other-target", "s3://other@local/", "2026-12-03T00:00:00Z", "Completed"),
		item("unfinished", "s3://fixture@local/", "2026-12-04T00:00:00Z", "InProgress"),
	}
	got, err := latestBackup(items, "source", target)
	if err != nil || got.name != "wanted" || got.size != 1073741824 {
		t.Fatalf("unexpected selection: %s, %d, %v", got.name, got.size, err)
	}
	if _, err := latestBackup(items, "not-source", target); err == nil {
		t.Fatal("selected a backup from another volume")
	}
}

func TestVerifyJobHasNoServiceCredentials(t *testing.T) {
	targets, err := ParseTargets(`[{"namespace":"fixture","claim":"data","destination":"default","database":"fixture","user":"postgres","schema":"public","table":"restore_probe","migrationTable":"schema_migrations","migrationColumn":"name","expectedMigration":"migrations/0001_init.sql","minRows":1,"major":17}]`)
	if err != nil || len(targets) != 1 || targets[0].MaxGiB != 10 {
		t.Fatalf("target: %+v, %v", targets, err)
	}
	job := verifyJob("rendimiento-restore-1", "test", targets[0])
	pod := job.Spec.Template.Spec
	if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken ||
		pod.Volumes[0].PersistentVolumeClaim.ClaimName != "copy" ||
		job.Spec.ActiveDeadlineSeconds == nil || *job.Spec.ActiveDeadlineSeconds == 0 ||
		pod.Containers[0].Image != "postgres:17-alpine" {
		t.Fatal("restore Job is missing its identity, mount, version or deadline restrictions")
	}
	sh := exec.Command("sh", "-n")
	sh.Stdin = strings.NewReader(verifyScript)
	if output, err := sh.CombinedOutput(); err != nil {
		t.Fatalf("verify script: %v: %s", err, output)
	}
}

func TestBackupIndexPending(t *testing.T) {
	kind := schema.GroupKind{Group: "longhorn.io", Kind: "Volume"}
	missing := errs.NewInvalid(kind, "restore", validationfield.ErrorList{
		validationfield.Invalid(validationfield.NewPath("spec", "fromBackup"), "", "cannot get backup volume for backup target default: backupVolumes not found"),
	})
	if !backupIndexPending(missing) {
		t.Fatal("freshly indexed backup was treated as a permanent error")
	}
	if backupIndexPending(errs.NewInvalid(kind, "restore", nil)) ||
		backupIndexPending(errors.New("cannot get backup volume for backup target: not found")) {
		t.Fatal("unrelated storage failure would be retried")
	}
}
