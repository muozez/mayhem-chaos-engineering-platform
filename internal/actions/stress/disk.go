package stress

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/api/v1alpha1"
	"mayhem/internal/actions/common"
	"mayhem/internal/resolver"
)

type DiskStressAction struct{}

func (a *DiskStressAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for Disk stress")
	}
	return nil
}

func (a *DiskStressAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for Disk stress")
	}

	diskSize := exp.Spec.Action.Config.DiskSize
	if diskSize == "" {
		diskSize = "512M"
	}

	// Parse size into megabytes for dd count (assuming M or G)
	mbCount := 512
	if strings.HasSuffix(diskSize, "G") || strings.HasSuffix(diskSize, "Gi") {
		numStr := strings.TrimSuffix(strings.TrimSuffix(diskSize, "G"), "Gi")
		if num, err := strconv.Atoi(numStr); err == nil {
			mbCount = num * 1024
		}
	} else if strings.HasSuffix(diskSize, "M") || strings.HasSuffix(diskSize, "Mi") {
		numStr := strings.TrimSuffix(strings.TrimSuffix(diskSize, "M"), "Mi")
		if num, err := strconv.Atoi(numStr); err == nil {
			mbCount = num
		}
	}

	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Write dummy file using dd in background
		ddCmd := []string{
			"sh", "-c",
			fmt.Sprintf("nohup dd if=/dev/zero of=/tmp/mayhem-disk-stress-file bs=1M count=%d > /dev/null 2>&1 &", mbCount),
		}
		_, _, err := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, ddCmd)
		if err != nil {
			return fmt.Errorf("failed to inject Disk stress on pod %s: %w", pod.Name, err)
		}
	}
	return nil
}

func (a *DiskStressAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := resolver.ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}
		rmCmd := []string{"sh", "-c", "rm -f /tmp/mayhem-disk-stress-file"}
		_, _, _ = common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, rmCmd)
	}
	return nil
}
