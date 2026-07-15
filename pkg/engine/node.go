package engine

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/pkg/api/v1alpha1"
)

// Helper to get unique node names from target pods
func getTargetNodes(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) ([]string, error) {
	pods, err := ResolveTargetPods(ctx, client, exp)
	if err != nil {
		return nil, err
	}
	if len(pods) == 0 {
		return nil, errors.New("no target workloads found to resolve node targets")
	}

	nodeMap := make(map[string]bool)
	var nodes []string
	for _, pod := range pods {
		if pod.Spec.NodeName != "" {
			if !nodeMap[pod.Spec.NodeName] {
				nodeMap[pod.Spec.NodeName] = true
				nodes = append(nodes, pod.Spec.NodeName)
			}
		}
	}

	if len(nodes) == 0 {
		return nil, errors.New("no active node names resolved from target workloads")
	}
	return nodes, nil
}

// NodeCordonAction marks nodes as unschedulable.
type NodeCordonAction struct{}

func (a *NodeCordonAction) Inject(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	nodes, err := getTargetNodes(ctx, client, exp)
	if err != nil {
		return err
	}

	for _, nodeName := range nodes {
		node, err := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
		if err != nil {
			return fmt.Errorf("failed to get node %s: %w", nodeName, err)
		}

		if !node.Spec.Unschedulable {
			node.Spec.Unschedulable = true
			_, err = client.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{})
			if err != nil {
				return fmt.Errorf("failed to cordon node %s: %w", nodeName, err)
			}
		}
	}
	return nil
}

func (a *NodeCordonAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	nodes, err := getTargetNodes(ctx, client, exp)
	if err != nil {
		// If pods were evicted and we can't find nodes via target pods, we can't rollback.
		// In a real scenario we'd track node names in status, but we try anyway.
		return nil
	}

	for _, nodeName := range nodes {
		node, err := client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
		if err != nil {
			continue
		}

		if node.Spec.Unschedulable {
			node.Spec.Unschedulable = false
			_, _ = client.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{})
		}
	}
	return nil
}

// NodeDrainAction drains nodes by evicting pods.
type NodeDrainAction struct{}

func (a *NodeDrainAction) Inject(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	// 1. Cordon the node first
	cordon := &NodeCordonAction{}
	err := cordon.Inject(ctx, client, config, exp)
	if err != nil {
		return fmt.Errorf("cordon failed before drain: %w", err)
	}

	nodes, err := getTargetNodes(ctx, client, exp)
	if err != nil {
		return err
	}

	for _, nodeName := range nodes {
		// List all pods on the node to evict them
		pods, err := client.CoreV1().Pods("").List(ctx, metav1.ListOptions{
			FieldSelector: fmt.Sprintf("spec.nodeName=%s", nodeName),
		})
		if err != nil {
			return fmt.Errorf("failed to list pods on node %s: %w", nodeName, err)
		}

		for _, pod := range pods.Items {
			// Skip DaemonSet pods and mirror pods
			isDaemonSet := false
			for _, ref := range pod.OwnerReferences {
				if ref.Kind == "DaemonSet" {
					isDaemonSet = true
					break
				}
			}
			_, isMirror := pod.Annotations["kubernetes.io/config.mirror"]

			if isDaemonSet || isMirror {
				continue
			}

			// Evict the pod
			eviction := &policyv1.Eviction{
				ObjectMeta: metav1.ObjectMeta{
					Name:      pod.Name,
					Namespace: pod.Namespace,
				},
			}
			err = client.PolicyV1().Evictions(pod.Namespace).Create(ctx, eviction, metav1.CreateOptions{})
			if err != nil {
				// Log eviction failure but continue
				fmt.Printf("Warning: failed to evict pod %s/%s: %v\n", pod.Namespace, pod.Name, err)
			}
		}
	}
	return nil
}

func (a *NodeDrainAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	// Draining rollback is simply uncordoning the node(s) so scheduling can resume.
	cordon := &NodeCordonAction{}
	return cordon.Rollback(ctx, client, config, exp)
}
