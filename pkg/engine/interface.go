package engine

import (
	"context"

	"k8s.io/client-go/kubernetes"
	"mayhem/pkg/api/v1alpha1"
)

// ChaosAction defines the interface for injecting and rolling back chaos faults.
type ChaosAction interface {
	// Inject executes the chaos injection on targeted resources.
	Inject(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error
	// Rollback removes/reverts the chaos injection.
	Rollback(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error
}
