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

type DNSFailureAction struct{}

func (a *DNSFailureAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for DNS failure")
	}
	return nil
}

func (a *DNSFailureAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return err
	}
	if len(pods) == 0 {
		return errors.New("no target pods found for DNS failure")
	}

	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// 1. Try blocking port 53 using iptables (requires NET_ADMIN)
		iptablesCmd := []string{
			"sh", "-c",
			"iptables -A OUTPUT -p udp --dport 53 -j DROP; iptables -A OUTPUT -p tcp --dport 53 -j DROP",
		}
		_, _, err := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, iptablesCmd)
		if err != nil {
			// 2. Fallback: Modify resolv.conf directly (requires write permission to /etc/resolv.conf)
			resolvCmd := []string{
				"sh", "-c",
				"cp /etc/resolv.conf /etc/resolv.conf.mayhem.bak && echo 'nameserver 127.0.0.1' > /etc/resolv.conf",
			}
			_, _, errFallback := common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, resolvCmd)
			if errFallback != nil {
				return fmt.Errorf("failed to inject DNS failure on pod %s (tried iptables & resolv.conf): %w", pod.Name, errFallback)
			}
		}
	}
	return nil
}

func (a *DNSFailureAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	pods, _ := resolver.ResolveTargetPods(ctx, client, exp)
	for _, pod := range pods {
		container := common.GetFirstContainerName(&pod)
		if container == "" {
			continue
		}

		// Revert iptables blocks
		iptablesCmd := []string{
			"sh", "-c",
			"iptables -D OUTPUT -p udp --dport 53 -j DROP; iptables -D OUTPUT -p tcp --dport 53 -j DROP",
		}
		_, _, _ = common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, iptablesCmd)

		// Revert resolv.conf if fallback was used
		resolvCmd := []string{
			"sh", "-c",
			"if [ -f /etc/resolv.conf.mayhem.bak ]; then mv /etc/resolv.conf.mayhem.bak /etc/resolv.conf; fi",
		}
		_, _, _ = common.ExecCommand(ctx, client, config, pod.Name, pod.Namespace, container, resolvCmd)
	}
	return nil
}
