package engine

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/pkg/api/v1alpha1"
)

// Helper to get first container name
func getFirstContainerName(pod *corev1.Pod) string {
	if len(pod.Spec.Containers) > 0 {
		return pod.Spec.Containers[0].Name
	}
	return ""
}

// CPUStressAction injects CPU load.
type CPUStressAction struct{}

func (a *CPUStressAction) Inject(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := ResolveTargetPods(ctx, client, exp)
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
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Try to run stress-ng. If it's not found, we use dd loop fallback.
		// We launch in background (using nohup ... &) so Exec doesn't block.
		stressCmd := []string{
			"sh", "-c",
			fmt.Sprintf("nohup stress-ng --cpu %d --cpu-load %d > /dev/null 2>&1 &", workers, load),
		}
		_, _, err := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, stressCmd)
		if err != nil {
			// Fallback: run background loops of dd / sha256sum
			fallbackCmd := []string{
				"sh", "-c",
				fmt.Sprintf("for i in $(seq 1 %d); do nohup sha256sum /dev/zero > /dev/null 2>&1 & done", workers),
			}
			_, _, errFallback := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, fallbackCmd)
			if errFallback != nil {
				return fmt.Errorf("failed to inject CPU stress: %w (fallback failed: %v)", err, errFallback)
			}
		}
	}
	return nil
}

func (a *CPUStressAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}
		killCmd := []string{"sh", "-c", "pkill -f stress-ng; pkill -f sha256sum"}
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, killCmd)
	}
	return nil
}

// MemoryStressAction consumes memory inside target workloads.
type MemoryStressAction struct{}

func (a *MemoryStressAction) Inject(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := ResolveTargetPods(ctx, client, exp)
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
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Try stress-ng. If it fails, fallback to bash memory consumer.
		stressCmd := []string{
			"sh", "-c",
			fmt.Sprintf("nohup stress-ng --vm 1 --vm-bytes %s --vm-keep > /dev/null 2>&1 &", memSize),
		}
		_, _, err := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, stressCmd)
		if err != nil {
			// Fallback: bash variable allocation loop
			fallbackCmd := []string{
				"sh", "-c",
				"nohup bash -c 'v=\"\"; while true; do v+=\"$(head -c 1048576 < /dev/zero)\"; sleep 1; done' > /dev/null 2>&1 &",
			}
			_, _, errFallback := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, fallbackCmd)
			if errFallback != nil {
				return fmt.Errorf("failed to inject Memory stress: %w (fallback failed: %v)", err, errFallback)
			}
		}
	}
	return nil
}

func (a *MemoryStressAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}
		killCmd := []string{"sh", "-c", "pkill -f stress-ng; pkill -f 'head -c 1048576'"}
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, killCmd)
	}
	return nil
}

// DiskStressAction consumes disk space or IO.
type DiskStressAction struct{}

func (a *DiskStressAction) Inject(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := ResolveTargetPods(ctx, client, exp)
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
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Write dummy file using dd in background
		ddCmd := []string{
			"sh", "-c",
			fmt.Sprintf("nohup dd if=/dev/zero of=/tmp/mayhem-disk-stress-file bs=1M count=%d > /dev/null 2>&1 &", mbCount),
		}
		_, _, err := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, ddCmd)
		if err != nil {
			return fmt.Errorf("failed to inject Disk stress on pod %s: %w", pod.Name, err)
		}
	}
	return nil
}

func (a *DiskStressAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}
		rmCmd := []string{"sh", "-c", "rm -f /tmp/mayhem-disk-stress-file"}
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, rmCmd)
	}
	return nil
}
