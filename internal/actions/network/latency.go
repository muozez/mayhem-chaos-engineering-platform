package network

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

type NetworkLatencyAction struct{}

func (a *NetworkLatencyAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for network latency")
	}
	return nil
}

func (a *NetworkLatencyAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for network latency")
	}

	latency := exp.Spec.Action.Config.Latency
	if latency == "" {
		latency = "100ms"
	}
	jitter := exp.Spec.Action.Config.Jitter

	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Check if we need jitter
		tcArgs := fmt.Sprintf("delay %s", latency)
		if jitter != "" {
			tcArgs = fmt.Sprintf("delay %s %s", latency, jitter)
		}

		// First try to delete any existing qdisc netem to avoid conflict
		delCmd := []string{"sh", "-c", "tc qdisc del dev eth0 root netem"}
		_, _, _ = common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, delCmd)

		cmd := []string{"sh", "-c", fmt.Sprintf("tc qdisc add dev eth0 root netem %s", tcArgs)}
		_, _, err := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, cmd)
		if err != nil {
			return fmt.Errorf("failed to inject network latency on pod %s (requires NET_ADMIN capability): %w", pod.Name, err)
		}
	}
	return nil
}

func (a *NetworkLatencyAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := resolver.ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}
		cmd := []string{"sh", "-c", "tc qdisc del dev eth0 root netem"}
		_, _, _ = common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, cmd)
	}
	return nil
}
