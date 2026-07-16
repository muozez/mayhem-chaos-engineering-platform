package actions

import (
	"context"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/api/v1alpha1"
)

// Action defines the interface for verifying, injecting, and rolling back chaos faults.
type Action interface {
	// Validate verifies action-specific requirements or constraints before execution.
	Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error
	// Execute performs the chaos fault injection on targeted resources.
	Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error
	// Rollback removes/reverts the chaos injection.
	Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error
}
