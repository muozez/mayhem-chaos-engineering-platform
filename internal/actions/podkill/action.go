package podkill

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/api/v1alpha1"
	"mayhem/internal/resolver"
	"mayhem/internal/safety"
)

type PodKillAction struct{}

func (a *PodKillAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found matching spec")
	}
	return nil
}

func (a *PodKillAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found matching spec")
	}

	// Safety limit validation
	limitStr := exp.Spec.Safety.MaxAffectedPods
	if limitStr == "" {
		limitStr = "1" // default: 1 pod
	}

	// We decide to kill 1 pod for this scenario
	err = safety.CheckMaxAffectedPodsLimit(1, len(pods), limitStr)
	if err != nil {
		return fmt.Errorf("safety block: %w", err)
	}

	// Select random pod to kill
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	targetPod := pods[r.Intn(len(pods))]

	// Delete the pod
	err = client.CoreV1().Pods(targetPod.Namespace).Delete(ctx, targetPod.Name, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete pod %s/%s: %w", targetPod.Namespace, targetPod.Name, err)
	}

	return nil
}

func (a *PodKillAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	// Pod deletion relies on Kubernetes ReplicaSet to self-heal. Rollback is a no-op.
	return nil
}
