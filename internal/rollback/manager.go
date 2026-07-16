package rollback

import (
	"context"
	"fmt"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/api/v1alpha1"
	"mayhem/internal/actions"
)

// RollbackManager orchestrates the rollback of chaos actions.
type RollbackManager struct {
	client kubernetes.Interface
	config *rest.Config
}

func NewRollbackManager(client kubernetes.Interface, config *rest.Config) *RollbackManager {
	return &RollbackManager{
		client: client,
		config: config,
	}
}

// ExecuteRollback triggers the rollback function for the given ChaosExperiment.
func (m *RollbackManager) ExecuteRollback(ctx context.Context, exp *v1alpha1.ChaosExperiment) error {
	handler, err := actions.GetActionHandler(exp.Spec.Action.Type)
	if err != nil {
		return fmt.Errorf("failed to get action handler for rollback: %w", err)
	}

	return handler.Rollback(ctx, m.client, m.config, exp)
}
