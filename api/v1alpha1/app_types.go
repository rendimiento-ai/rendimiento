package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// AppSpec is the desired state: the repo's rendimiento.yaml plus the
// release pointer (one image per service) chosen by the pipeline or a rollback.
type AppSpec struct {
	// Repo is owner/name on GitHub, informational.
	Repo string `json:"repo,omitempty"`
	// Services mirrors rendimiento.yaml.
	// +kubebuilder:validation:MinItems=1
	Services []spec.Service `json:"services"`
	// Jobs mirrors the scheduled jobs in rendimiento.yaml.
	Jobs []spec.Job `json:"jobs,omitempty"`
	// SharedNamespace mirrors rendimiento.yaml: leave the namespace itself alone.
	SharedNamespace bool `json:"sharedNamespace,omitempty"`
	// Postgres and Redis mirror rendimiento.yaml's settings for `needs:`.
	Postgres *spec.PostgresOptions `json:"postgres,omitempty"`
	Redis    *spec.RedisOptions    `json:"redis,omitempty"`
	// Security mirrors rendimiento.yaml's security: changes to the security
	// headers and the limit of requests per IP of the app's ingresses.
	Security *spec.Security `json:"security,omitempty"`
	// Observe mirrors rendimiento.yaml's app-wide observe (traces for the
	// Universe); a service's own observe still wins.
	Observe bool `json:"observe,omitempty"`
	// Preview is the pull request a copy shows, or 0.
	// +kubebuilder:validation:Minimum=0
	Preview int `json:"preview,omitempty"`
	// Ambiente is the environment before production this App object runs
	// (<app>-<ambiente>, e.g. tienda-pruebas), or "" (encargo 158). Like a
	// copy it reads the app's variant of each secret, X-<ambiente>, never
	// production's.
	// +kubebuilder:validation:Pattern=`^([a-z]([a-z0-9-]{0,18}[a-z0-9])?)?$`
	Ambiente string `json:"ambiente,omitempty"`
	// Images maps service name to an image reference, ideally pinned by digest.
	// Empty until the first successful build.
	Images map[string]string `json:"images,omitempty"`
	// Release is the platform's release number the images belong to.
	Release int64 `json:"release,omitempty"`
	// Suspend stops reconciliation (manual changes are left alone).
	Suspend bool `json:"suspend,omitempty"`
	// Adopt takes over an existing namespace of the same name (an app
	// deployed another way, e.g. by ArgoCD). New workloads start next to the
	// old ones; traffic switches only when they are ready, then the old
	// workloads serving the app's domains are removed.
	Adopt bool `json:"adopt,omitempty"`
	// Git says the app is in Git manda mode (encargo 159): what runs is
	// decided in its configuration repository, so a field someone changed by
	// hand (replicas with kubectl, say) is not put back silently. It is left
	// as it is and reported in status.desvio, until a person chooses to go
	// back to git (Regresar) or to keep it in git.
	Git bool `json:"git,omitempty"`
	// Regresar asks to put back what git says: when it differs from
	// status.regresado, the next reconcile takes back every field changed by
	// hand, then sets status.regresado to it.
	Regresar string `json:"regresar,omitempty"`
}

// Phase summarizes an app's state: WaitingForBuild, Progressing, Healthy, Degraded, Suspended or
// Error.
type Phase string

const (
	PhaseWaiting     Phase = "WaitingForBuild"
	PhaseProgressing Phase = "Progressing"
	PhaseHealthy     Phase = "Healthy"
	PhaseDegraded    Phase = "Degraded"
	PhaseSuspended   Phase = "Suspended"
	PhaseError       Phase = "Error"
)

// ServiceStatus is the observed state of one service (or of a database/cache run for `needs:`).
type ServiceStatus struct {
	Name          string `json:"name"`
	Replicas      int32  `json:"replicas"`
	ReadyReplicas int32  `json:"readyReplicas"`
	Image         string `json:"image,omitempty"`
	URL           string `json:"url,omitempty"`
	// LANURL is the address the load balancer gave the service's `lan:`
	// Service on the local network (empty until one is assigned).
	LANURL string `json:"lanURL,omitempty"`
	// CertReady reports the cert-manager Certificate for the service's domain.
	CertReady bool   `json:"certReady"`
	DNSReady  bool   `json:"dnsReady"`
	Message   string `json:"message,omitempty"`
}

// AppStatus is what the controller last observed about an app.
type AppStatus struct {
	ObservedGeneration int64              `json:"observedGeneration,omitempty"`
	Phase              Phase              `json:"phase,omitempty"`
	Message            string             `json:"message,omitempty"`
	Release            int64              `json:"release,omitempty"`
	Services           []ServiceStatus    `json:"services,omitempty"`
	Conditions         []metav1.Condition `json:"conditions,omitempty"`
	// Desvio are the fields that differ from what rendimiento applies,
	// because someone changed them by hand, in Git manda mode (spec.git).
	Desvio []Desvio `json:"desvio,omitempty"`
	// Regresado is the last spec.regresar that was done.
	Regresado string `json:"regresado,omitempty"`
}

// Desvio is a field of an object the App manages that someone changed by
// hand, in Git manda mode: what git says and what runs.
type Desvio struct {
	// Objeto is the object, as Kind/name (Deployment/web).
	Objeto string `json:"objeto"`
	// Campo is the field, as a path (.spec.replicas).
	Campo string `json:"campo"`
	// Gestor is who changed it (kubectl, a field manager).
	Gestor string `json:"gestor,omitempty"`
	// Git and Corre are its value in git and the one that runs ("" when it
	// cannot be read simply).
	Git   string `json:"git,omitempty"`
	Corre string `json:"corre,omitempty"`
}

// App is one application managed by rendimiento. It is cluster-scoped
// because it owns the application's namespace.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Release",type=integer,JSONPath=`.status.release`
// +kubebuilder:printcolumn:name="Repo",type=string,JSONPath=`.spec.repo`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type App struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AppSpec   `json:"spec,omitempty"`
	Status AppStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type AppList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []App `json:"items"`
}

// init registers the App kind with the API scheme.
func init() { SchemeBuilder.Register(&App{}, &AppList{}) }
