package stress

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/api/v1alpha1"
	"mayhem/internal/actions/common"
	"mayhem/internal/resolver"
)

type MemoryStressAction struct{}

func (a *MemoryStressAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for Memory stress")
	}
	return nil
}

func (a *MemoryStressAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for Memory stress")
	}

	memSize := exp.Spec.Action.Config.MemorySize
	if memSize == "" {
		memSize = "128M"
	}
	// Sanitize memSize to remove 'i' from K8s Mi/Gi suffix for stress-ng (which expects M/G)
	memSize = strings.ReplaceAll(memSize, "i", "")

	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Try stress-ng. If it fails, fallback to bash memory consumer.
		stressCmd := []string{
			"sh", "-c",
			fmt.Sprintf("nohup stress-ng --vm 1 --vm-bytes %s --vm-keep > /dev/null 2>&1 &", memSize),
		}
		_, _, err := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, stressCmd)
		if err != nil {
			// Fallback: bash variable allocation loop
			fallbackCmd := []string{
				"sh", "-c",
				"nohup bash -c 'v=\"\"; while true; do v+=\"$(head -c 1048576 < /dev/zero)\"; sleep 1; done' > /dev/null 2>&1 &",
			}
			_, _, errFallback := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, fallbackCmd)
			if errFallback != nil {
				return fmt.Errorf("failed to inject Memory stress: %w (fallback failed: %v)", err, errFallback)
			}
		}
	}
	return nil
}

func (a *MemoryStressAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := resolver.ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}
		killCmd := []string{"sh", "-c", "pkill -f stress-ng; pkill -f 'head -c 1048576'"}
		_, _, _ = common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, killCmd)
	}
	return nil
}
