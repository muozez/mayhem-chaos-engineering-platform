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

type PacketLossAction struct{}

func (a *PacketLossAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for packet loss")
	}
	return nil
}

func (a *PacketLossAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for packet loss")
	}

	lossPercent := exp.Spec.Action.Config.LossPercent
	if lossPercent <= 0 {
		lossPercent = 10
	}

	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Clear existing qdisc netem first
		delCmd := []string{"sh", "-c", "tc qdisc del dev eth0 root netem"}
		_, _, _ = common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, delCmd)

		cmd := []string{"sh", "-c", fmt.Sprintf("tc qdisc add dev eth0 root netem loss %d%%", lossPercent)}
		_, _, err := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, cmd)
		if err != nil {
			return fmt.Errorf("failed to inject packet loss on pod %s (requires NET_ADMIN capability): %w", pod.Name, err)
		}
	}
	return nil
}

func (a *PacketLossAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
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
