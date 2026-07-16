package node

import (
	"context"
	"fmt"

	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/api/v1alpha1"
)

type NodeDrainAction struct{}

func (a *NodeDrainAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	_, err := getTargetNodes(ctx, client, exp)
	return err
}

func (a *NodeDrainAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	cordon := &NodeCordonAction{}
	err := cordon.Execute(ctx, client, config, exp)
	if err != nil {
		return fmt.Errorf("cordon failed before drain: %w", err)
	}

	nodes, err := getTargetNodes(ctx, client, exp)
	if err != nil {
		return err
	}

	for _, nodeName := range nodes {
		pods, err := client.CoreV1().Pods("").List(ctx, metav1.ListOptions{
			FieldSelector: fmt.Sprintf("spec.nodeName=%s", nodeName),
		})
		if err != nil {
			return fmt.Errorf("failed to list pods on node %s: %w", nodeName, err)
		}

		for _, pod := range pods.Items {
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

			eviction := &policyv1.Eviction{
				ObjectMeta: metav1.ObjectMeta{
					Name:      pod.Name,
					Namespace: pod.Namespace,
				},
			}
			err = client.PolicyV1().Evictions(pod.Namespace).Evict(ctx, eviction)
			if err != nil {
				fmt.Printf("Warning: failed to evict pod %s/%s: %v\n", pod.Namespace, pod.Name, err)
			}
		}
	}
	return nil
}

func (a *NodeDrainAction) Rollback(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
	cordon := &NodeCordonAction{}
	return cordon.Rollback(ctx, client, config, exp)
}
