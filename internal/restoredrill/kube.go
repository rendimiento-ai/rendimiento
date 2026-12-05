package restoredrill

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	batch "k8s.io/api/batch/v1"
	core "k8s.io/api/core/v1"
	netv1 "k8s.io/api/networking/v1"
	errs "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const ownerLabel = "rendimiento.ai/restore-owner"

type Restorer struct {
	Kube     client.Client
	Owner    string
	Longhorn string
	Log      *slog.Logger
}

type backup struct {
	name, location, engine string
	size                   int64
	at                     time.Time
}

func lh(kind, ns, name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: kind})
	u.SetNamespace(ns)
	u.SetName(name)
	return u
}

func field(u *unstructured.Unstructured, path ...string) string {
	s, _, _ := unstructured.NestedString(u.Object, path...)
	return s
}

func flag(u *unstructured.Unstructured, path ...string) bool {
	b, _, _ := unstructured.NestedBool(u.Object, path...)
	return b
}

func (r *Restorer) Run(ctx context.Context, name string, t Target) (string, string) {
	work, stop := context.WithTimeout(ctx, 12*time.Minute)
	defer stop()
	b, err := r.selectBackup(work, t)
	result := "backup_unavailable"
	if err == nil {
		result, err = r.verify(work, name, t, b)
	}
	if err != nil {
		// Stage and request identify the failed operation without recording
		// remote URLs, SQL, backup contents or Kubernetes error payloads.
		r.Log.Warn("restore drill did not verify", "request", name, "stage", result)
	}
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	if err := r.cleanup(clean, name); err != nil {
		r.Log.Warn("restore drill cleanup incomplete", "request", name)
		if b.name != "" {
			result = "cleanup_failed"
		}
	}
	return b.name, result
}

func (r *Restorer) selectBackup(ctx context.Context, t Target) (backup, error) {
	var pvc core.PersistentVolumeClaim
	if err := r.Kube.Get(ctx, client.ObjectKey{Namespace: t.Namespace, Name: t.Claim}, &pvc); err != nil {
		return backup{}, err
	}
	var pv core.PersistentVolume
	if pvc.Spec.VolumeName == "" || pvc.Status.Phase != core.ClaimBound {
		return backup{}, fmt.Errorf("source claim is not bound")
	}
	if err := r.Kube.Get(ctx, client.ObjectKey{Name: pvc.Spec.VolumeName}, &pv); err != nil {
		return backup{}, err
	}
	if pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.UID != pvc.UID || pv.Spec.CSI == nil || pv.Spec.CSI.Driver != "driver.longhorn.io" {
		return backup{}, fmt.Errorf("source is not the configured Longhorn claim")
	}
	if fs := pv.Spec.CSI.FSType; fs != "" && fs != "ext4" {
		return backup{}, fmt.Errorf("only ext4 source volumes are supported")
	}
	source := pv.Spec.CSI.VolumeHandle
	volume := lh("Volume", r.Longhorn, source)
	if err := r.Kube.Get(ctx, client.ObjectKeyFromObject(volume), volume); err != nil {
		return backup{}, err
	}
	if field(volume, "spec", "backupTargetName") != t.Destination {
		return backup{}, fmt.Errorf("source volume backup target does not match")
	}
	if engine := field(volume, "spec", "dataEngine"); engine != "" && engine != "v1" {
		return backup{}, fmt.Errorf("only Longhorn v1 volumes are supported")
	}
	if encrypted := flag(volume, "spec", "encrypted"); encrypted {
		return backup{}, fmt.Errorf("encrypted source volumes are not supported")
	}
	target, err := r.localTarget(ctx, t.Destination)
	if err != nil {
		return backup{}, err
	}
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(lh("BackupList", r.Longhorn, "").GroupVersionKind())
	if err := r.Kube.List(ctx, list, client.InNamespace(r.Longhorn)); err != nil {
		return backup{}, err
	}
	selected, err := latestBackup(list.Items, source, target)
	if err == nil && selected.size > int64(t.MaxGiB)<<30 {
		return backup{}, fmt.Errorf("backup is larger than the configured scratch volume limit")
	}
	return selected, err
}

func location(u *url.URL) string {
	return u.Scheme + "://" + u.Host + ":" + u.User.String() + strings.TrimRight(u.Path, "/")
}

func latestBackup(items []unstructured.Unstructured, source string, target *url.URL) (backup, error) {
	var selected backup
	for i := range items {
		u := &items[i]
		if !u.GetDeletionTimestamp().IsZero() || field(u, "status", "state") != "Completed" ||
			field(u, "status", "volumeName") != source || field(u, "status", "error") != "" {
			continue
		}
		raw := field(u, "status", "url")
		where, err := url.Parse(raw)
		if err != nil || location(where) != location(target) || where.Fragment != "" {
			continue
		}
		query, err := url.ParseQuery(where.RawQuery)
		if err != nil || len(query) != 2 || !slices.Equal(query["backup"], []string{u.GetName()}) || !slices.Equal(query["volume"], []string{source}) {
			continue
		}
		at, err := time.Parse(time.RFC3339, field(u, "status", "snapshotCreatedAt"))
		if err != nil || at.Before(selected.at) || at.Equal(selected.at) && u.GetName() <= selected.name {
			continue
		}
		size, err := strconv.ParseInt(field(u, "status", "volumeSize"), 10, 64)
		if err != nil || size < 1 {
			continue
		}
		selected = backup{name: u.GetName(), location: raw, size: size, at: at, engine: "v1"}
	}
	if selected.name == "" {
		return selected, fmt.Errorf("no complete backup for the source volume and destination")
	}
	return selected, nil
}

// localTarget permits only a direct in-cluster S3 Service with a selector.
// It never treats the bucket or region name as proof of locality.
func (r *Restorer) localTarget(ctx context.Context, name string) (*url.URL, error) {
	target := lh("BackupTarget", r.Longhorn, name)
	if err := r.Kube.Get(ctx, client.ObjectKeyFromObject(target), target); err != nil {
		return nil, err
	}
	raw, err := url.Parse(field(target, "spec", "backupTargetURL"))
	if err != nil || raw.Scheme != "s3" || raw.Host == "" || raw.RawQuery != "" || raw.Fragment != "" || !flag(target, "status", "available") {
		return nil, fmt.Errorf("approved S3 target is not available")
	}
	secretName := field(target, "spec", "credentialSecret")
	if secretName == "" {
		return nil, fmt.Errorf("backup endpoint is not configured")
	}
	var secret core.Secret
	if err := r.Kube.Get(ctx, client.ObjectKey{Namespace: r.Longhorn, Name: secretName}, &secret); err != nil {
		return nil, err
	}
	endpoint, err := url.Parse(string(secret.Data["AWS_ENDPOINTS"]))
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.User != nil ||
		endpoint.RawQuery != "" || endpoint.Fragment != "" || (endpoint.Path != "" && endpoint.Path != "/") {
		return nil, fmt.Errorf("backup endpoint is not an in-cluster Service")
	}
	parts := strings.Split(endpoint.Hostname(), ".")
	if len(parts) < 2 || len(parts) > 2 && strings.Join(parts[2:], ".") != "svc" && strings.Join(parts[2:], ".") != "svc.cluster.local" {
		return nil, fmt.Errorf("backup endpoint is not a Service DNS name")
	}
	var svc core.Service
	if err := r.Kube.Get(ctx, client.ObjectKey{Namespace: parts[1], Name: parts[0]}, &svc); err != nil {
		return nil, err
	}
	if svc.Spec.Type == core.ServiceTypeExternalName || len(svc.Spec.Selector) == 0 || svc.Spec.ClusterIP == "" || svc.Spec.ClusterIP == core.ClusterIPNone {
		return nil, fmt.Errorf("backup endpoint is not a selected ClusterIP Service")
	}
	return raw, nil
}

func (r *Restorer) verify(ctx context.Context, name string, t Target, b backup) (string, error) {
	labels := map[string]string{ownerLabel: r.Owner}
	ns := &core.Namespace{ObjectMeta: meta.ObjectMeta{Name: name, Labels: map[string]string{ownerLabel: r.Owner, "pod-security.kubernetes.io/enforce": "restricted"}}}
	if err := r.ensure(ctx, ns); err != nil {
		return "restore_failed", err
	}
	network := &netv1.NetworkPolicy{ObjectMeta: meta.ObjectMeta{Name: "deny-all", Namespace: name, Labels: labels}, Spec: netv1.NetworkPolicySpec{PolicyTypes: []netv1.PolicyType{netv1.PolicyTypeIngress, netv1.PolicyTypeEgress}}}
	if err := r.ensure(ctx, network); err != nil {
		return "restore_failed", err
	}
	volume := lh("Volume", r.Longhorn, name)
	volume.SetLabels(labels)
	volume.Object["spec"] = map[string]any{"size": strconv.FormatInt(b.size, 10), "fromBackup": b.location, "numberOfReplicas": int64(1), "frontend": "blockdev", "dataEngine": b.engine}
	if err := r.createRestoreVolume(ctx, volume); err != nil {
		return "restore_failed", err
	}
	if field(volume, "spec", "fromBackup") != b.location {
		return "restore_failed", fmt.Errorf("scratch volume belongs to a different backup")
	}
	// A reclaimed request may already have a verifier using the restored volume.
	job := verifyJob(name, r.Owner, t)
	err := r.Kube.Get(ctx, client.ObjectKeyFromObject(job), job)
	if err != nil && !errs.IsNotFound(err) {
		return "restore_failed", err
	}
	if errs.IsNotFound(err) {
		err = wait.PollUntilContextCancel(ctx, 2*time.Second, true, func(ctx context.Context) (bool, error) {
			if err := r.Kube.Get(ctx, client.ObjectKeyFromObject(volume), volume); err != nil {
				return false, err
			}
			required, found, _ := unstructured.NestedBool(volume.Object, "status", "restoreRequired")
			return found && !required && flag(volume, "status", "restoreInitiated") && field(volume, "status", "state") == "detached", nil
		})
		if err != nil {
			return "restore_failed", err
		}
		if err := r.bind(ctx, name, labels, b.size); err != nil {
			return "restore_failed", err
		}
		if err := r.ensure(ctx, job); err != nil {
			return "restore_failed", err
		}
	} else if job.Labels[ownerLabel] != r.Owner {
		return "restore_failed", fmt.Errorf("unexpected verification Job owner")
	}
	result := "restore_failed"
	err = wait.PollUntilContextCancel(ctx, 2*time.Second, true, func(ctx context.Context) (bool, error) {
		if err := r.Kube.Get(ctx, client.ObjectKeyFromObject(job), job); err != nil {
			return false, err
		}
		for _, c := range job.Status.Conditions {
			if c.Status != core.ConditionTrue {
				continue
			}
			switch c.Type {
			case batch.JobComplete:
				result = "verified"
				return true, nil
			case batch.JobFailed:
				var pods core.PodList
				if err := r.Kube.List(ctx, &pods, client.InNamespace(name), client.MatchingLabels{"batch.kubernetes.io/controller-uid": string(job.UID)}); err != nil {
					return false, err
				}
				for _, pod := range pods.Items {
					for _, container := range pod.Status.ContainerStatuses {
						if c := container.State.Terminated; c != nil && c.ExitCode == 42 {
							result = "data_mismatch"
						}
					}
				}
				return true, nil
			}
		}
		return false, nil
	})
	return result, err
}

func (r *Restorer) bind(ctx context.Context, name string, labels map[string]string, size int64) error {
	empty := ""
	mode := core.PersistentVolumeFilesystem
	modes := []core.PersistentVolumeAccessMode{core.ReadWriteOnce}
	storage := core.ResourceList{core.ResourceStorage: *resource.NewQuantity(size, resource.BinarySI)}
	claim := &core.PersistentVolumeClaim{ObjectMeta: meta.ObjectMeta{Name: "copy", Namespace: name, Labels: labels}, Spec: core.PersistentVolumeClaimSpec{VolumeName: name, StorageClassName: &empty, AccessModes: modes, VolumeMode: &mode, Resources: core.VolumeResourceRequirements{Requests: storage}}}
	if err := r.ensure(ctx, claim); err != nil {
		return err
	}
	if claim.Spec.VolumeName != name {
		return fmt.Errorf("scratch claim points to another volume")
	}
	pv := &core.PersistentVolume{ObjectMeta: meta.ObjectMeta{Name: name, Labels: labels}, Spec: core.PersistentVolumeSpec{
		Capacity: storage, AccessModes: modes, VolumeMode: &mode, PersistentVolumeReclaimPolicy: core.PersistentVolumeReclaimRetain,
		ClaimRef:               &core.ObjectReference{Namespace: name, Name: claim.Name, UID: claim.UID},
		PersistentVolumeSource: core.PersistentVolumeSource{CSI: &core.CSIPersistentVolumeSource{Driver: "driver.longhorn.io", VolumeHandle: name, FSType: "ext4"}},
	}}
	if err := r.ensure(ctx, pv); err != nil {
		return err
	}
	if pv.Spec.ClaimRef == nil || pv.Spec.ClaimRef.UID != claim.UID || pv.Spec.CSI == nil || pv.Spec.CSI.VolumeHandle != name {
		return fmt.Errorf("scratch volume binding does not match")
	}
	return nil
}

// A new Backup may be Completed before Longhorn has indexed its backup
// volume. Retry only that admission error, with a short bounded wait.
func (r *Restorer) createRestoreVolume(ctx context.Context, volume *unstructured.Unstructured) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return wait.PollUntilContextCancel(ctx, 3*time.Second, true, func(ctx context.Context) (bool, error) {
		err := r.ensure(ctx, volume)
		if err == nil {
			return true, nil
		}
		if backupIndexPending(err) {
			return false, nil
		}
		return false, err
	})
}

func backupIndexPending(err error) bool {
	return errs.IsInvalid(err) &&
		strings.Contains(err.Error(), "cannot get backup volume for backup target") &&
		strings.Contains(err.Error(), "not found")
}

func (r *Restorer) ensure(ctx context.Context, obj client.Object) error {
	if err := r.Kube.Create(ctx, obj); err != nil {
		if !errs.IsAlreadyExists(err) {
			return err
		}
		return r.getOwned(ctx, obj)
	}
	return nil
}

func (r *Restorer) getOwned(ctx context.Context, obj client.Object) error {
	if err := r.Kube.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
		return err
	}
	if obj.GetLabels()[ownerLabel] != r.Owner {
		return fmt.Errorf("scratch resource has another owner")
	}
	return nil
}

func (r *Restorer) cleanup(ctx context.Context, name string) error {
	objects := []client.Object{
		&core.Namespace{ObjectMeta: meta.ObjectMeta{Name: name}},
		&core.PersistentVolume{ObjectMeta: meta.ObjectMeta{Name: name}},
		lh("Volume", r.Longhorn, name),
	}
	for _, obj := range objects {
		err := r.getOwned(ctx, obj)
		if errs.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		uid := obj.GetUID()
		if err := r.Kube.Delete(ctx, obj, client.Preconditions{UID: &uid}); err != nil && !errs.IsNotFound(err) {
			return err
		}
		if err := wait.PollUntilContextCancel(ctx, 2*time.Second, true, func(ctx context.Context) (bool, error) {
			err := r.Kube.Get(ctx, client.ObjectKeyFromObject(obj), obj)
			if errs.IsNotFound(err) {
				return true, nil
			}
			return false, err
		}); err != nil {
			return err
		}
	}
	return nil
}
