package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// ChaosPhase represents the lifecycle phase of a ChaosExperiment.
type ChaosPhase string

const (
	PhasePending    ChaosPhase = "Pending"
	PhaseValidating ChaosPhase = "Validating"
	PhaseRunning    ChaosPhase = "Running"
	PhaseCompleted  ChaosPhase = "Completed"
	PhaseFailed     ChaosPhase = "Failed"
	PhaseRollback   ChaosPhase = "Rollback"
)

// TargetSpec defines the targeted Kubernetes workloads for chaos.
type TargetSpec struct {
	// Kind of resource to target (Deployment, StatefulSet, DaemonSet, Pod, Namespace)
	Kind string `json:"kind"`
	// Name of the specific resource (optional if using LabelSelector or targeting entire Namespace)
	Name string `json:"name,omitempty"`
	// Namespace of the target (optional, defaults to experiment's namespace)
	Namespace string `json:"namespace,omitempty"`
	// LabelSelector to match target pods (optional)
	LabelSelector *metav1.LabelSelector `json:"labelSelector,omitempty"`
}

// ActionType defines the type of chaos fault.
type ActionType string

const (
	ActionPodKill        ActionType = "PodKill"
	ActionCPUStress      ActionType = "CPUStress"
	ActionMemoryStress   ActionType = "MemoryStress"
	ActionNetworkLatency ActionType = "NetworkLatency"
	ActionPacketLoss     ActionType = "PacketLoss"
	ActionDNSFailure     ActionType = "DNSFailure"
	ActionDiskStress     ActionType = "DiskStress"
	ActionNodeDrain      ActionType = "NodeDrain"
	ActionNodeCordon     ActionType = "NodeCordon"
)

// ActionConfig contains parameters for specific chaos actions.
type ActionConfig struct {
	// CPU load percentage to inject (CPUStress)
	CPULoad int `json:"cpuLoad,omitempty"`
	// Number of CPU worker threads to spawn (CPUStress)
	CPUWorkers int `json:"cpuWorkers,omitempty"`
	// Memory size to consume, e.g., "256Mi" or "1Gi" (MemoryStress)
	MemorySize string `json:"memorySize,omitempty"`
	// Latency duration to inject, e.g., "100ms" (NetworkLatency)
	Latency string `json:"latency,omitempty"`
	// Jitter for network latency, e.g., "10ms" (NetworkLatency)
	Jitter string `json:"jitter,omitempty"`
	// Percentage of packets to drop (PacketLoss)
	LossPercent int `json:"lossPercent,omitempty"`
	// Disk size to consume, e.g., "1Gi" (DiskStress)
	DiskSize string `json:"diskSize,omitempty"`
}

// ActionSpec defines what chaos fault to apply.
type ActionSpec struct {
	// Type of chaos action
	Type ActionType `json:"type"`
	// Duration of the chaos injection, e.g., "60s" or "5m"
	Duration string `json:"duration"`
	// Config contains parameters for specific actions
	Config ActionConfig `json:"config,omitempty"`
}

// SafetySpec defines guardrails and boundaries for the chaos.
type SafetySpec struct {
	// Maximum number of pods that can be affected simultaneously (can be a number e.g., 2 or a percentage e.g., "20%")
	MaxAffectedPods string `json:"maxAffectedPods,omitempty"`
	// Namespaces that are forbidden from chaos targeting (e.g. kube-system)
	ForbiddenNamespaces []string `json:"forbiddenNamespaces,omitempty"`
	// Maximum duration allowed for the experiment
	MaxDuration string `json:"maxDuration,omitempty"`
}

// ChaosExperimentSpec defines the desired state of ChaosExperiment
type ChaosExperimentSpec struct {
	Target TargetSpec `json:"target"`
	Action ActionSpec `json:"action"`
	Safety SafetySpec `json:"safety,omitempty"`
}

// ChaosExperimentStatus defines the observed state of ChaosExperiment
type ChaosExperimentStatus struct {
	Phase      ChaosPhase   `json:"phase,omitempty"`
	StartTime  *metav1.Time `json:"startTime,omitempty"`
	EndTime    *metav1.Time `json:"endTime,omitempty"`
	Message    string       `json:"message,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// ChaosExperiment is the Schema for the chaosexperiments API
type ChaosExperiment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ChaosExperimentSpec   `json:"spec,omitempty"`
	Status ChaosExperimentStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ChaosExperimentList contains a list of ChaosExperiment
type ChaosExperimentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ChaosExperiment `json:"items"`
}

// SchemeGroupVersion is group version used to register these objects
var SchemeGroupVersion = schema.GroupVersion{Group: "mayhem.sh", Version: "v1alpha1"}

// Kind takes an unqualified kind and returns back a Group qualified GroupKind
func Kind(kind string) schema.GroupKind {
	return SchemeGroupVersion.WithKind(kind).GroupKind()
}

// Resource takes an unqualified resource and returns a Group qualified GroupResource
func Resource(resource string) schema.GroupResource {
	return SchemeGroupVersion.WithResource(resource).GroupResource()
}

var (
	// SchemeBuilder is used to add go types to the GroupVersionKind scheme
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
	// AddToScheme adds the types in this group-version to the given scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

// Adds the list of known types to Scheme.
func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(SchemeGroupVersion,
		&ChaosExperiment{},
		&ChaosExperimentList{},
	)
	metav1.AddToGroupVersion(scheme, SchemeGroupVersion)
	return nil
}
