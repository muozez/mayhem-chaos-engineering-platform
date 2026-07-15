package controller

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/tools/record"
	"mayhem/pkg/api/v1alpha1"
)

const (
	ReasonStarted    = "ExperimentStarted"
	ReasonRunning    = "ExperimentRunning"
	ReasonRollback   = "RollbackStarted"
	ReasonRolledBack = "RollbackCompleted"
	ReasonFinished   = "ExperimentFinished"
	ReasonFailed     = "ExperimentFailed"
)

// EmitEvent records a Kubernetes event for a ChaosExperiment resource.
func EmitEvent(recorder record.EventRecorder, exp *v1alpha1.ChaosExperiment, eventType, reason, message string) {
	if recorder != nil {
		recorder.Event(exp, eventType, reason, message)
	}
}
