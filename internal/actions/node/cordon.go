package node

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"mayhem/api/v1alpha1"
)

type NodeCordonAction struct{}

func (a *NodeCordonAction) Validate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) error {
	_, err := getTargetNodes(ctx, client, exp)
	return err
}

func (a *NodeCordonAction) Execute(ctx context.Context, client kubernetes.Interface, config *rest.Config, exp *v1alpha1.ChaosExperiment) error {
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
