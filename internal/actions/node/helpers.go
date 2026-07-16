package node

import (
	"context"
	"errors"

	"k8s.io/client-go/kubernetes"
	"mayhem/api/v1alpha1"
	"mayhem/internal/resolver"
)

// getTargetNodes gets unique node names from target pods
func getTargetNodes(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) ([]string, error) {
	pods, err := resolver.ResolveTargetPods(ctx, client, exp)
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
