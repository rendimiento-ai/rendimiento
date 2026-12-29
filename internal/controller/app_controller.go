// Package controller reconciles App objects into running workloads: the
// GitOps half of rendimiento. Desired objects are server-side applied with
// an owner reference, so drift is corrected on every watch event and
// deleting an App garbage-collects its namespace.
package controller

import (
	"context"
	"errors"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	"github.com/rendimiento-ai/rendimiento/internal/dns"
	"github.com/rendimiento-ai/rendimiento/internal/openbao"
	"github.com/rendimiento-ai/rendimiento/internal/render"
	"github.com/rendimiento-ai/rendimiento/internal/spec"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
)

const (
	finalizer  = "rendimiento.ai/cleanup"
	fieldOwner = client.FieldOwner("rendimiento")
)

var certificateGVK = schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "Certificate"}

// AppReconciler turns App objects into running workloads, DNS records and status.
type AppReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Render render.Options
	// OrgNetwork is the boundary between organizations now (the Environment
	// page may change it while the platform runs); nil: Render's.
	OrgNetwork func() render.OrgNetwork
	DNS        dns.Provider
	// Uncached reads network policies straight from the API server
	// (mgr.GetAPIReader()), so the controller needs no watch on them;
	// nil: the Client.
	Uncached client.Reader
	// ImageEnv reads the ENV an image sets (imagen.Lector.Env), so an
	// observed service's agent is added to the image's NODE_OPTIONS or
	// PYTHONPATH instead of replacing it; nil: not read.
	ImageEnv func(ctx context.Context, image string) (map[string]string, error)
	// OpenBao is where the apps' secrets come from when the installation
	// keeps them there (OPENBAO_ADDR, encargo 175); nil: off, the apps'
	// Secrets are the ones set from their settings.
	OpenBao *openbao.Fuente
}

// +kubebuilder:rbac:groups=rendimiento.ai,resources=apps;apps/status;apps/finalizers,verbs=*
// +kubebuilder:rbac:groups="",resources=namespaces;services;persistentvolumeclaims;secrets,verbs=*
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=*
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=*
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;create;update;patch;delete
// +kubebuilder:rbac:groups=batch,resources=cronjobs,verbs=*
// +kubebuilder:rbac:groups=cert-manager.io,resources=certificates,verbs=get;list;watch

// --8<-- [start:reconcile]

// Reconcile brings one app's objects in line with its App object, or cleans up after it is deleted.
func (r *AppReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var app v1alpha1.App
	if err := r.Get(ctx, req.NamespacedName, &app); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if !app.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, r.finalize(ctx, &app)
	}
	if controllerutil.AddFinalizer(&app, finalizer) {
		if err := r.Update(ctx, &app); err != nil {
			return ctrl.Result{}, err
		}
	}

	status := v1alpha1.AppStatus{ObservedGeneration: app.Generation, Release: app.Status.Release, Regresado: app.Status.Regresado}
	ctx = context.WithValue(ctx, desvioKey{}, &status.Desvio)
	result, err := r.sync(ctx, &app, &status)
	if err == nil && app.Spec.Regresar != status.Regresado && status.Phase != v1alpha1.PhaseSuspended {
		status.Regresado = app.Spec.Regresar // what was changed by hand is back as git says
	}
	if err != nil {
		status.Phase, status.Message = v1alpha1.PhaseError, err.Error()
		log.FromContext(ctx).Error(err, "sync failed")
	}
	app.Status = status
	if uerr := r.Status().Update(ctx, &app); uerr != nil {
		return ctrl.Result{}, uerr
	}
	if err != nil && !errors.Is(err, errBlocked) {
		return ctrl.Result{}, err // retried with backoff
	}
	return result, nil
}

// --8<-- [end:reconcile]

// imageEnv reads the ENV of the images whose services get a tracing
// agent. An image that cannot be read gets the agent alone, as before:
// the release goes on, and the log says why.
func (r *AppReconciler) imageEnv(ctx context.Context, app *v1alpha1.App, s spec.Spec) map[string]map[string]string {
	if r.ImageEnv == nil || r.Render.Telemetry.Endpoint == "" {
		return nil
	}
	out := map[string]map[string]string{}
	for _, svc := range s.Services {
		image := app.Spec.Images[svc.Name]
		if image == "" || svc.Image != "" || r.Render.Telemetry.Agents[svc.Language] == "" || !s.Observed(svc) {
			continue
		}
		env, err := r.ImageEnv(ctx, image)
		if err != nil {
			log.FromContext(ctx).Info("could not read the image's ENV; its agent variable goes alone", "service", svc.Name, "image", image, "error", err.Error())
			continue
		}
		out[svc.Name] = env
	}
	return out
}

// errBlocked marks problems that need a human (name clashes); retried slowly.
var errBlocked = errors.New("blocked")

// sync makes the cluster match one App: it renders the app's objects from
// its services, jobs, needs and released images (render.Render), applies
// them (the namespace first, then its secrets, then the rest, ingresses
// last), moves traffic over from an app it is migrating, deletes objects
// the app no longer needs, and fills st with each service's health.
// A suspended app, or one with no build yet, is left alone.
func (r *AppReconciler) sync(ctx context.Context, app *v1alpha1.App, st *v1alpha1.AppStatus) (ctrl.Result, error) {
	switch {
	case app.Spec.Suspend:
		st.Phase, st.Message = v1alpha1.PhaseSuspended, M("reconciliation suspended")
		return ctrl.Result{}, nil
	case len(app.Spec.Images) == 0:
		st.Phase, st.Message = v1alpha1.PhaseWaiting, M("waiting for the first successful build")
		return ctrl.Result{}, nil
	}

	legacy, err := r.checkOwnership(ctx, app)
	if err != nil {
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, err
	}

	// With OpenBao on, the app's secrets come from it (openbao.go): read
	// before rendering, so their versions roll the pods. A copy's variants
	// are written in the app's namespace now, where previewSources reads
	// them; the app's own, once its namespace exists.
	baoNS, baoSecrets, baoVersion, err := r.openBaoSources(ctx, app)
	if err != nil {
		return ctrl.Result{}, err
	}
	if copyOf(app) != "" {
		if err := r.writeOpenBao(ctx, baoNS, baoSecrets); err != nil {
			return ctrl.Result{}, err
		}
	}
	// A copy's secrets are the app's preview variants (copias_secretos.go):
	// read before rendering, so their version rolls the copy's pods.
	sources, secretsVersion, err := r.previewSources(ctx, app)
	if err != nil {
		return ctrl.Result{}, err
	}
	in := render.Input{App: app.Name, Org: orgOf(app), Preview: app.Spec.Preview, Ambiente: app.Spec.Ambiente, Selectors: map[string]map[string]string{}, SecretsVersion: secretsVersion, OpenBaoVersion: baoVersion}
	in.Spec.Services = app.Spec.Services
	in.Spec.Jobs = app.Spec.Jobs
	in.Spec.Postgres, in.Spec.Redis = app.Spec.Postgres, app.Spec.Redis
	in.Spec.Security = app.Spec.Security
	in.Spec.Observe = app.Spec.Observe
	if in.ServiceURLs, err = r.serviceURLs(ctx, app, in.Spec); err != nil {
		st.Phase, st.Message = v1alpha1.PhaseError, err.Error()
		return ctrl.Result{RequeueAfter: time.Minute}, nil
	}
	in.Images = app.Spec.Images
	in.ImageEnv = r.imageEnv(ctx, app, in.Spec)
	for _, svc := range app.Spec.Services {
		// Selectors are immutable: keep whatever an existing Deployment has.
		var live appsv1.Deployment
		if err := r.Get(ctx, client.ObjectKey{Namespace: app.Name, Name: svc.Name}, &live); err == nil && live.Spec.Selector != nil {
			in.Selectors[svc.Name] = live.Spec.Selector.MatchLabels
		}
	}
	opts := r.Render
	if r.OrgNetwork != nil {
		opts.OrgNetwork = r.OrgNetwork()
	}
	objs, err := render.Render(in, opts)
	if err != nil {
		return ctrl.Result{}, err
	}
	dormida := app.Spec.Preview > 0 && app.Annotations[render.AnnotationDormida] != ""
	var ingresses []metav1.Object
	for _, obj := range objs.List() {
		if dep, ok := obj.(*appsv1.Deployment); ok && dormida {
			dep.Spec.Replicas = new(int32) // its volumes and its address stay
		}
		if _, isNS := obj.(*corev1.Namespace); isNS {
			if !app.Spec.SharedNamespace { // otherwise someone else owns it: never label, own or delete it
				if err := r.apply(ctx, app, obj); err != nil {
					return ctrl.Result{}, err
				}
			}
			// The namespace exists now: create the credentials the database,
			// cache and their users read, before any of them start.
			if err := r.ensureNeedSecrets(ctx, app, in.Spec); err != nil {
				return ctrl.Result{}, err
			}
			// The app's secrets from OpenBao, before its pods start.
			if copyOf(app) == "" {
				if err := r.writeOpenBao(ctx, baoNS, baoSecrets); err != nil {
					return ctrl.Result{}, err
				}
			}
			// And a copy's own secrets, before its pods start.
			if err := r.syncCopySecrets(ctx, app, sources); err != nil {
				return ctrl.Result{}, err
			}
			// The boundary goes in before the workloads behind it.
			if err := r.syncNetworkPolicies(ctx, app, objs); err != nil {
				return ctrl.Result{}, err
			}
			continue
		}
		if _, isIngress := obj.(*networkingv1.Ingress); isIngress {
			if len(legacy) == 0 { // otherwise traffic stays on the legacy ingress until migrate switches it
				ingresses = append(ingresses, obj)
			}
			continue
		}
		if pvc, isPVC := obj.(*corev1.PersistentVolumeClaim); isPVC {
			r.keepStorageClass(ctx, pvc)
		}
		if err := r.apply(ctx, app, obj); err != nil {
			return ctrl.Result{}, err
		}
	}
	if err := r.applyIngresses(ctx, app, ingresses); err != nil {
		return ctrl.Result{}, err
	}
	if len(legacy) > 0 {
		done, err := r.migrate(ctx, app, objs, legacy)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !done {
			st.Phase = v1alpha1.PhaseProgressing
			st.Message = M("migrating: new pods are starting; traffic still goes to the existing deployment")
			return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
		}
	}
	if err := r.prune(ctx, app, objs); err != nil {
		return ctrl.Result{}, err
	}
	st.Release = app.Spec.Release
	if dormida {
		st.Phase, st.Message = v1alpha1.PhaseSuspended, M("asleep: its data is kept")
		return ctrl.Result{}, nil
	}

	healthy := true
	// The app's services, then the database and cache its needs run.
	for _, svc := range append(append([]spec.Service{}, r.Render.Published(app.Name, app.Spec.Services)...), render.NeedServices(in.Spec)...) {
		image := app.Spec.Images[svc.Name]
		if image == "" {
			image = svc.Image
		}
		ss := v1alpha1.ServiceStatus{Name: svc.Name, Image: image, CertReady: true, DNSReady: true}
		var dep appsv1.Deployment
		if err := r.Get(ctx, client.ObjectKey{Namespace: app.Name, Name: svc.Name}, &dep); err == nil {
			ss.Replicas, ss.ReadyReplicas = *dep.Spec.Replicas, dep.Status.ReadyReplicas
			if c := deploymentCondition(&dep, appsv1.DeploymentProgressing); c != nil && c.Reason == "ProgressDeadlineExceeded" {
				ss.Message = c.Message
				st.Phase = v1alpha1.PhaseDegraded
			}
			// Healthy only once the rollout completed: every pod runs the new
			// version and is available, and no old pod is left serving.
			if dep.Status.ObservedGeneration < dep.Generation || dep.Status.UpdatedReplicas < ss.Replicas ||
				dep.Status.Replicas > dep.Status.UpdatedReplicas || dep.Status.AvailableReplicas < ss.Replicas {
				healthy = false
				if dep.Status.Replicas > dep.Status.UpdatedReplicas && ss.Message == "" {
					ss.Message = M("rolling out: %d old pod(s) still serving", dep.Status.Replicas-dep.Status.UpdatedReplicas)
				}
			}
			if msg := r.crashLooping(ctx, &dep); msg != "" {
				ss.Message = msg
				st.Phase = v1alpha1.PhaseDegraded
			}
		}
		if ss.ReadyReplicas < ss.Replicas {
			healthy = false
		}
		if svc.Domain != "" {
			ss.URL = r.Render.URL(svc.Domain)
			for _, h := range svc.Hosts() {
				if render.LocalHost(h) { // every computer resolves it to itself
					continue
				}
				if err := r.DNS.Ensure(ctx, h, app.Name); err != nil {
					ss.DNSReady, ss.Message = false, err.Error()
					healthy = false
				}
			}
			ss.CertReady = true
			for _, secret := range r.Render.CertSecrets(svc) {
				ss.CertReady = ss.CertReady && r.certReady(ctx, app.Name, secret)
			}
			healthy = healthy && ss.CertReady
		}
		if svc.LAN != nil {
			ss.LANURL = r.lanURL(ctx, app.Name, svc)
		}
		st.Services = append(st.Services, ss)
	}
	switch {
	case st.Phase == v1alpha1.PhaseDegraded:
		st.Message = M("a rollout failed; see service messages")
		return ctrl.Result{RequeueAfter: time.Minute}, nil
	case healthy:
		st.Phase, st.Message = v1alpha1.PhaseHealthy, ""
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, nil
	default:
		st.Phase, st.Message = v1alpha1.PhaseProgressing, M("rolling out")
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}
}

// orgOf is the address of the app's organization, from its App object's
// label; an App without one (made before organizations reached the
// cluster) is the platform's, until the platform writes it again.
func orgOf(app *v1alpha1.App) string {
	if o := app.Labels[render.LabelOrg]; o != "" {
		return o
	}
	return render.PlatformOrg
}

// syncNetworkPolicies applies the app's network policies (the boundary
// between organizations, render.OrgNetwork) in a namespace rendimiento
// owns, and deletes those of its own it no longer renders: all of them when
// the boundary is off, and in a shared namespace, which is someone else's.
func (r *AppReconciler) syncNetworkPolicies(ctx context.Context, app *v1alpha1.App, objs *render.Objects) error {
	var want []*networkingv1.NetworkPolicy
	if !app.Spec.SharedNamespace {
		want = objs.NetworkPolicies
	}
	keep := map[string]bool{}
	for _, p := range want {
		if err := r.apply(ctx, app, p); err != nil {
			return err
		}
		keep[p.Name] = true
	}
	reader := r.Uncached
	if reader == nil {
		reader = r.Client
	}
	var live networkingv1.NetworkPolicyList
	if err := reader.List(ctx, &live, client.InNamespace(app.Name),
		client.MatchingLabels{render.LabelApp: app.Name, render.LabelManagedBy: render.ManagedBy}); err != nil {
		if len(want) == 0 {
			// Off: nothing of this may stop the app's release.
			log.FromContext(ctx).Error(err, "list network policies")
			return nil
		}
		return err
	}
	for i := range live.Items {
		p := &live.Items[i]
		if keep[p.Name] {
			continue
		}
		if err := r.Delete(ctx, p); client.IgnoreNotFound(err) != nil {
			if len(want) == 0 {
				log.FromContext(ctx).Error(err, "remove network policy", "policy", p.Name)
				continue
			}
			return err
		}
		log.FromContext(ctx).Info("removed network policy", "policy", p.Name)
	}
	return nil
}

// checkOwnership refuses to take over a namespace or hostname that belongs
// to something else, e.g. an app still deployed by Jenkins + ArgoCD. With
// Spec.Adopt, the app's own namespace may be taken over, and ingresses in
// it that serve the app's domains are returned as legacy (to be replaced).
func (r *AppReconciler) checkOwnership(ctx context.Context, app *v1alpha1.App) ([]networkingv1.Ingress, error) {
	var ns corev1.Namespace
	err := r.Get(ctx, client.ObjectKey{Name: app.Name}, &ns)
	if app.Spec.SharedNamespace && apierrors.IsNotFound(err) {
		return nil, fmt.Errorf("%w: namespace %q must exist: with sharedNamespace rendimiento does not create it", errBlocked, app.Name)
	}
	if err == nil && ns.Labels[render.LabelApp] != app.Name && !app.Spec.Adopt && !app.Spec.SharedNamespace {
		return nil, fmt.Errorf("%w: namespace %q already exists and is not managed by rendimiento; pick another app name, or migrate it (adopt)", errBlocked, app.Name)
	}
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, err
	}
	domains := map[string]bool{}
	for _, s := range app.Spec.Services {
		for _, h := range s.Hosts() {
			domains[h] = true
		}
	}
	if len(domains) == 0 {
		return nil, nil
	}
	var ings networkingv1.IngressList
	if err := r.List(ctx, &ings); err != nil {
		return nil, err
	}
	ours := map[string]bool{} // ingress names rendimiento will render (one per service with a domain)
	for _, s := range app.Spec.Services {
		if s.HasIngress() {
			ours[s.IngressName()] = true
		}
	}
	var legacy []networkingv1.Ingress
	for _, ing := range ings.Items {
		if ing.Labels[render.LabelApp] == app.Name && ing.Namespace == app.Name {
			continue
		}
		if app.Spec.Adopt && ing.Namespace == app.Name && ours[ing.Name] {
			continue // same name: replaced in place by takeover
		}
		for _, rule := range ing.Spec.Rules {
			if !domains[rule.Host] {
				continue
			}
			if app.Spec.Adopt && ing.Namespace == app.Name {
				legacy = append(legacy, ing)
				break
			}
			return nil, fmt.Errorf("%w: host %s is already served by ingress %s/%s", errBlocked, rule.Host, ing.Namespace, ing.Name)
		}
	}
	return legacy, nil
}

// migrate runs one step of an adoption: new workloads are already applied;
// once they are ready, traffic moves from the legacy ingresses to ours and
// the old workloads behind them are removed. It returns done=false while
// waiting for the new pods.
func (r *AppReconciler) migrate(ctx context.Context, app *v1alpha1.App, objs *render.Objects, legacy []networkingv1.Ingress) (bool, error) {
	for _, d := range objs.Deployments {
		var live appsv1.Deployment
		if err := r.Get(ctx, client.ObjectKeyFromObject(d), &live); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		want := *d.Spec.Replicas
		if live.Status.ObservedGeneration < live.Generation || live.Status.UpdatedReplicas < want || live.Status.AvailableReplicas < want {
			return false, nil
		}
	}
	ours := map[string]bool{}
	for _, s := range objs.Services {
		ours[s.Name] = true
	}
	log := log.FromContext(ctx)
	oldServices := map[string]bool{}
	for i := range legacy {
		ing := &legacy[i]
		for _, rule := range ing.Spec.Rules {
			if rule.HTTP == nil {
				continue
			}
			for _, p := range rule.HTTP.Paths {
				if b := p.Backend.Service; b != nil && !ours[b.Name] {
					oldServices[b.Name] = true
				}
			}
		}
		if err := r.Delete(ctx, ing); client.IgnoreNotFound(err) != nil {
			return false, err
		}
		log.Info("adopt: removed legacy ingress", "ingress", ing.Name)
	}
	// Our ingresses go in right away. The ingress-nginx admission webhook may
	// briefly still see the deleted ingress, so retry for a few seconds.
	for _, ing := range objs.Ingresses {
		var err error
		for attempt := 0; attempt < 30; attempt++ {
			if err = r.apply(ctx, app, ing); err == nil {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		if err != nil {
			return false, err
		}
	}
	// Remove the old services and the unmanaged deployments they fronted.
	for name := range oldServices {
		var svc corev1.Service
		if err := r.Get(ctx, client.ObjectKey{Namespace: app.Name, Name: name}, &svc); err != nil {
			continue
		}
		if svc.Labels[render.LabelManagedBy] == render.ManagedBy || len(svc.Spec.Selector) == 0 {
			continue
		}
		var deps appsv1.DeploymentList
		if err := r.List(ctx, &deps, client.InNamespace(app.Name)); err != nil {
			return false, err
		}
		for i := range deps.Items {
			d := &deps.Items[i]
			if d.Labels[render.LabelManagedBy] == render.ManagedBy || !selects(svc.Spec.Selector, d.Spec.Template.Labels) {
				continue
			}
			if err := r.Delete(ctx, d); client.IgnoreNotFound(err) != nil {
				return false, err
			}
			log.Info("adopt: removed legacy deployment", "deployment", d.Name)
		}
		if err := r.Delete(ctx, &svc); client.IgnoreNotFound(err) != nil {
			return false, err
		}
		log.Info("adopt: removed legacy service", "service", name)
	}
	return true, nil
}

// selects reports whether labels carry every key and value of selector.
func selects(selector, labels map[string]string) bool {
	for k, v := range selector {
		if labels[k] != v {
			return false
		}
	}
	return true
}

// keepStorageClass leaves a volume that exists in the storage class it was
// made with: a claim's class cannot change, and a new STORAGE_CLASS is for
// new volumes only.
func (r *AppReconciler) keepStorageClass(ctx context.Context, pvc *corev1.PersistentVolumeClaim) {
	var live corev1.PersistentVolumeClaim
	if err := r.Get(ctx, client.ObjectKeyFromObject(pvc), &live); err == nil && live.Spec.StorageClassName != nil {
		pvc.Spec.StorageClassName = live.Spec.StorageClassName
	}
}

// apply writes one object with server-side apply as rendimiento, owned by
// the App (so it goes when the App goes): whatever someone changed by hand
// in the fields rendimiento sets is put back.
func (r *AppReconciler) apply(ctx context.Context, app *v1alpha1.App, obj metav1.Object) error {
	robj := obj.(client.Object)
	if err := controllerutil.SetControllerReference(app, robj, r.Scheme); err != nil {
		return err
	}
	if app.Spec.Adopt {
		if err := r.takeover(ctx, robj); err != nil {
			return fmt.Errorf("take over %T %s: %w", robj, robj.GetName(), err)
		}
	}
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(robj)
	if err != nil {
		return err
	}
	u := &unstructured.Unstructured{Object: m}
	delete(u.Object, "status")
	unstructured.RemoveNestedField(u.Object, "metadata", "creationTimestamp")
	unstructured.RemoveNestedField(u.Object, "spec", "template", "metadata", "creationTimestamp")
	// Git manda: a field changed by hand is not taken back, only reported,
	// unless a person asked to go back to git (spec.regresar).
	if app.Spec.Git && app.Spec.Regresar == app.Status.Regresado {
		return r.applyGit(ctx, u)
	}
	if err := r.Apply(ctx, client.ApplyConfigurationFromUnstructured(u), fieldOwner, client.ForceOwnership); err != nil {
		return fmt.Errorf("apply %s %s: %w", u.GetKind(), u.GetName(), err)
	}
	return nil
}

// applyIngresses applies ingresses in several passes. Moving a path from one
// ingress to another (e.g. /api from the website's ingress to the API's) is
// rejected by the ingress-nginx webhook while both claim it, so an ingress
// that fails is retried after the others have been applied.
func (r *AppReconciler) applyIngresses(ctx context.Context, app *v1alpha1.App, pending []metav1.Object) error {
	var lastErr error
	for pass := 0; pass < 3 && len(pending) > 0; pass++ {
		var failed []metav1.Object
		for _, ing := range pending {
			if err := r.apply(ctx, app, ing); err != nil {
				failed, lastErr = append(failed, ing), err
			}
		}
		if len(failed) == len(pending) {
			break // no progress; retrying now will not help
		}
		pending = failed
	}
	if len(pending) > 0 {
		return lastErr
	}
	return nil
}

// takeover replaces, once, a same-named object that rendimiento does not
// manage yet (e.g. deployed by ArgoCD) with the desired one. A full replace
// rather than an apply drops everything the previous owner set (old env,
// containers, annotations), and clearing managedFields removes its field
// ownership so later applies fully own the object. Immutable or
// allocated fields are carried over from the live object.
func (r *AppReconciler) takeover(ctx context.Context, desired client.Object) error {
	var live client.Object
	switch desired.(type) {
	case *appsv1.Deployment:
		live = &appsv1.Deployment{}
	case *corev1.Service:
		live = &corev1.Service{}
	case *networkingv1.Ingress:
		live = &networkingv1.Ingress{}
	case *batchv1.CronJob:
		live = &batchv1.CronJob{}
	default:
		return nil // namespaces and volumes are applied normally
	}
	if err := r.Get(ctx, client.ObjectKeyFromObject(desired), live); err != nil {
		return client.IgnoreNotFound(err)
	}
	if live.GetLabels()[render.LabelManagedBy] == render.ManagedBy {
		return nil
	}
	obj := desired.DeepCopyObject().(client.Object)
	switch o := obj.(type) {
	case *appsv1.Deployment:
		l := live.(*appsv1.Deployment)
		o.Spec.Selector = l.Spec.Selector
		if rev := l.Annotations["deployment.kubernetes.io/revision"]; rev != "" {
			o.SetAnnotations(map[string]string{"deployment.kubernetes.io/revision": rev})
		}
	case *corev1.Service:
		l := live.(*corev1.Service)
		o.Spec.ClusterIP, o.Spec.ClusterIPs = l.Spec.ClusterIP, l.Spec.ClusterIPs
		o.Spec.IPFamilies, o.Spec.IPFamilyPolicy = l.Spec.IPFamilies, l.Spec.IPFamilyPolicy
	}
	// 1. Replace: the object now holds exactly the desired content, and
	// rendimiento's Update entry records every field it set.
	obj.SetResourceVersion(live.GetResourceVersion())
	if err := r.Update(ctx, obj, fieldOwner); err != nil {
		return err
	}
	// 2. Hand ownership over to server-side apply: keep only rendimiento's
	// entry, converted from Update to Apply (the documented client-side to
	// server-side apply upgrade). Previous owners (ArgoCD, kubectl) and the
	// "before-first-apply" placeholder would otherwise co-own fields and
	// block their removal when they are later dropped from rendimiento.yaml.
	var mine *metav1.ManagedFieldsEntry
	for _, mf := range obj.GetManagedFields() {
		if mf.Manager == string(fieldOwner) && mf.Operation == metav1.ManagedFieldsOperationUpdate {
			m := mf
			mine = &m
		}
	}
	if mine == nil {
		return fmt.Errorf("no field ownership recorded for %s after replace", fieldOwner)
	}
	mine.Operation = metav1.ManagedFieldsOperationApply
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{*mine})
	if err := r.Update(ctx, obj, fieldOwner); err != nil {
		return err
	}
	log.FromContext(ctx).Info("adopt: took over existing object in place", "kind", fmt.Sprintf("%T", obj), "name", obj.GetName())
	return nil
}

// prune deletes workloads, services and ingresses of this app that are no
// longer in the spec. Volumes are never pruned automatically: data outlives config.
func (r *AppReconciler) prune(ctx context.Context, app *v1alpha1.App, objs *render.Objects) error {
	want := map[string]bool{}
	for _, o := range objs.List() {
		want[fmt.Sprintf("%T/%s", o, o.GetName())] = true
	}
	sel := client.MatchingLabels{render.LabelApp: app.Name, render.LabelManagedBy: render.ManagedBy}
	in := client.InNamespace(app.Name)
	var deps appsv1.DeploymentList
	var svcs corev1.ServiceList
	var ings networkingv1.IngressList
	var crons batchv1.CronJobList
	for _, l := range []client.ObjectList{&deps, &svcs, &ings, &crons} {
		if err := r.List(ctx, l, in, sel); err != nil {
			return err
		}
	}
	var stale []client.Object
	for i := range deps.Items {
		stale = appendIfStale(stale, want, &deps.Items[i])
	}
	for i := range svcs.Items {
		stale = appendIfStale(stale, want, &svcs.Items[i])
	}
	for i := range ings.Items {
		stale = appendIfStale(stale, want, &ings.Items[i])
	}
	for i := range crons.Items {
		stale = appendIfStale(stale, want, &crons.Items[i])
	}
	// The security headers' ConfigMap goes when the app turns them all off
	// (encargo 166). It is not listed: a watch on every ConfigMap of the
	// cluster is not worth one name.
	if r.Render.Encabezados && len(objs.ConfigMaps) == 0 {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: app.Name, Name: render.ConfigMapEncabezados}}
		if err := r.Delete(ctx, cm); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	for _, o := range stale {
		if err := r.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
			return err
		}
		log.FromContext(ctx).Info("pruned", "kind", fmt.Sprintf("%T", o), "name", o.GetName())
	}
	return nil
}

// appendIfStale adds o to stale when the rendered objects (want, by type and
// name) no longer include it.
func appendIfStale(stale []client.Object, want map[string]bool, o client.Object) []client.Object {
	if !want[fmt.Sprintf("%T/%s", o, o.GetName())] {
		return append(stale, o)
	}
	return stale
}

// lanURL is where the service's `lan:` Service answers on the local
// network, from the address the load balancer assigned ("" until then).
func (r *AppReconciler) lanURL(ctx context.Context, ns string, svc spec.Service) string {
	var s corev1.Service
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: svc.Name + "-lan"}, &s); err != nil {
		return ""
	}
	for _, in := range s.Status.LoadBalancer.Ingress {
		if in.IP == "" || len(s.Spec.Ports) == 0 {
			continue
		}
		if port := s.Spec.Ports[0].Port; port != 80 {
			return fmt.Sprintf("http://%s:%d", in.IP, port)
		}
		return "http://" + in.IP
	}
	return ""
}

// certReady reports whether cert-manager has issued the Certificate ns/name.
func (r *AppReconciler) certReady(ctx context.Context, ns, name string) bool {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(certificateGVK)
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, u); err != nil {
		return false
	}
	conds, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	for _, c := range conds {
		m, _ := c.(map[string]any)
		if m["type"] == "Ready" && m["status"] == "True" {
			return true
		}
	}
	return false
}

// AnnotationDisconnect marks an App being disconnected: its workloads keep
// running unmanaged, so deleting it must not remove their DNS records.
const AnnotationDisconnect = "rendimiento.ai/disconnect"

// finalize runs when an App is deleted, before Kubernetes removes it: it
// deletes the app's DNS records (unless the app is only being disconnected,
// which leaves everything running), then lets the deletion go on.
func (r *AppReconciler) finalize(ctx context.Context, app *v1alpha1.App) error {
	if !controllerutil.ContainsFinalizer(app, finalizer) {
		return nil
	}
	if app.Annotations[AnnotationDisconnect] == "true" {
		controllerutil.RemoveFinalizer(app, finalizer)
		return r.Update(ctx, app)
	}
	for _, svc := range app.Spec.Services {
		for _, h := range svc.Hosts() {
			if err := r.DNS.Remove(ctx, h, app.Name); err != nil {
				return err
			}
		}
	}
	controllerutil.RemoveFinalizer(app, finalizer)
	return r.Update(ctx, app)
}

// crashLooping reports a pod of the deployment stuck restarting, e.g. a new
// version that crashes while the old pods keep serving.
func (r *AppReconciler) crashLooping(ctx context.Context, dep *appsv1.Deployment) string {
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return ""
	}
	for _, p := range pods.Items {
		for _, cs := range p.Status.ContainerStatuses {
			if w := cs.State.Waiting; w != nil && (w.Reason == "CrashLoopBackOff" || w.Reason == "ImagePullBackOff" || w.Reason == "ErrImagePull" || w.Reason == "CreateContainerConfigError") {
				return fmt.Sprintf("pod %s: %s (%d restarts)", p.Name, w.Reason, cs.RestartCount)
			}
		}
	}
	return ""
}

// deploymentCondition is the Deployment's condition of type t, or nil.
func deploymentCondition(d *appsv1.Deployment, t appsv1.DeploymentConditionType) *appsv1.DeploymentCondition {
	for i := range d.Status.Conditions {
		if d.Status.Conditions[i].Type == t {
			return &d.Status.Conditions[i]
		}
	}
	return nil
}

// SetupWithManager registers the controller; changes to the objects an app owns trigger a reconcile
// (self-healing).
func (r *AppReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.App{}).
		Owns(&corev1.Namespace{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Owns(&networkingv1.Ingress{}).
		Owns(&batchv1.CronJob{}).
		// An app's preview variant of a secret (X-preview) changed: its
		// copies take it now, not at their next refresh.
		Watches(&corev1.Secret{}, handler.EnqueueRequestsFromMapFunc(r.copiesReading)).
		Complete(r)
}
