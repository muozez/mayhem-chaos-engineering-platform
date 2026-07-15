package engine

import (
	"context"
	"errors"
	"fmt"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/pkg/api/v1alpha1"
)

// NetworkLatencyAction injects packet latency.
type NetworkLatencyAction struct{}

func (a *NetworkLatencyAction) Inject(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := ResolveTargetPods(ctx, client, exp)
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
		container := getFirstContainerName(&pod)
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
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, delCmd)

		cmd := []string{"sh", "-c", fmt.Sprintf("tc qdisc add dev eth0 root netem %s", tcArgs)}
		_, _, err := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, cmd)
		if err != nil {
			return fmt.Errorf("failed to inject network latency on pod %s (requires NET_ADMIN capability): %w", pod.Name, err)
		}
	}
	return nil
}

func (a *NetworkLatencyAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}
		cmd := []string{"sh", "-c", "tc qdisc del dev eth0 root netem"}
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, cmd)
	}
	return nil
}

// PacketLossAction drops network packets.
type PacketLossAction struct{}

func (a *PacketLossAction) Inject(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := ResolveTargetPods(ctx, client, exp)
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
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Clear existing qdisc netem first
		delCmd := []string{"sh", "-c", "tc qdisc del dev eth0 root netem"}
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, delCmd)

		cmd := []string{"sh", "-c", fmt.Sprintf("tc qdisc add dev eth0 root netem loss %d%%", lossPercent)}
		_, _, err := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, cmd)
		if err != nil {
			return fmt.Errorf("failed to inject packet loss on pod %s (requires NET_ADMIN capability): %w", pod.Name, err)
		}
	}
	return nil
}

func (a *PacketLossAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}
		cmd := []string{"sh", "-c", "tc qdisc del dev eth0 root netem"}
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, cmd)
	}
	return nil
}

// DNSFailureAction simulates DNS resolution failures.
type DNSFailureAction struct{}

func (a *DNSFailureAction) Inject(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for DNS failure")
	}

	for _, pod := range pods {
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// 1. Try blocking port 53 using iptables (requires NET_ADMIN)
		iptablesCmd := []string{
			"sh", "-c",
			"iptables -A OUTPUT -p udp --dport 53 -j DROP; iptables -A OUTPUT -p tcp --dport 53 -j DROP",
		}
		_, _, err := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, iptablesCmd)
		if err != nil {
			// 2. Fallback: Modify resolv.conf directly (requires write permission to /etc/resolv.conf)
			resolvCmd := []string{
				"sh", "-c",
				"cp /etc/resolv.conf /etc/resolv.conf.mayhem.bak && echo 'nameserver 127.0.0.1' > /etc/resolv.conf",
			}
			_, _, errFallback := ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, resolvCmd)
			if errFallback != nil {
				return fmt.Errorf("failed to inject DNS failure on pod %s (tried iptables & resolv.conf): %w", pod.Name, errFallback)
			}
		}
	}
	return nil
}

func (a *DNSFailureAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := getFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Revert iptables blocks
		iptablesCmd := []string{
			"sh", "-c",
			"iptables -D OUTPUT -p udp --dport 53 -j DROP; iptables -D OUTPUT -p tcp --dport 53 -j DROP",
		}
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, iptablesCmd)

		// Revert resolv.conf if fallback was used
		resolvCmd := []string{
			"sh", "-c",
			"if [ -f /etc/resolv.conf.mayhem.bak ]; then mv /etc/resolv.conf.mayhem.bak /etc/resolv.conf; fi",
		}
		_, _, _ = ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, resolvCmd)
	}
	return nil
}
