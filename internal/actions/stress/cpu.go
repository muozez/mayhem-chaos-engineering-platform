package stress

import (
	"context"
	"errors"
	"fmt"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/api/v1alpha1"
	"mayhem/internal/actions/common"
	"mayhem/internal/resolver"
)

type CPUStressAction struct{}

func (a *CPUStressAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for CPU stress")
	}
	return nil
}

func (a *CPUStressAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for CPU stress")
	}

	workers := exp.Spec.Action.Config.CPUWorkers
	if workers <= 0 {
		workers = 1
	}
	load := exp.Spec.Action.Config.CPULoad
	if load <= 0 {
		load = 80
	}

	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Try to run stress-ng. If it's not found, we use dd loop fallback.
		// We launch in background (using nohup ... &) so Exec doesn't block.
		stressCmd := []string{
			"sh", "-c",
			fmt.Sprintf("nohup stress-ng --cpu %d --cpu-load %d > /dev/null 2>&1 &", workers, load),
		}
		_, _, err := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, stressCmd)
		if err != nil {
			// Fallback: run background loops of dd / sha256sum
			fallbackCmd := []string{
				"sh", "-c",
				fmt.Sprintf("for i in $(seq 1 %d); do nohup sha256sum /dev/zero > /dev/null 2>&1 & done", workers),
			}
			_, _, errFallback := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, fallbackCmd)
			if errFallback != nil {
				return fmt.Errorf("failed to inject CPU stress: %w (fallback failed: %v)", err, errFallback)
			}
		}
	}
	return nil
}

func (a *CPUStressAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := resolver.ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}
		killCmd := []string{"sh", "-c", "pkill -f stress-ng; pkill -f sha256sum"}
		_, _, _ = common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, killCmd)
	}
	return nil
}
