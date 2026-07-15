package engine

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"mayhem/pkg/api/v1alpha1"
)

// ResolveTargetPods finds all pods that match the target specification of the experiment.
func ResolveTargetPods(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment) ([]corev1.Pod, error) {
	target := exp.Spec.Target
	ns := target.Namespace
	if ns == "" {
		ns = exp.Namespace
	}
	if ns == "" {
		ns = "default"
	}

	switch target.Kind {
	case "Pod":
		if target.Name != "" {
			pod, err := client.CoreV1().Pods(ns).Get(ctx, target.Name, metav1.GetOptions{})
			if err != nil {
				return nil, err
			}
			return []corev1.Pod{*pod}, nil
		}
		// If name is not specified, list by selector
		selector := ""
		if target.LabelSelector != nil {
			sel, err := metav1.LabelSelectorAsSelector(target.LabelSelector)
			if err != nil {
				return nil, err
			}
			selector = sel.String()
		}
		list, err := client.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: selector})
		if err != nil {
			return nil, err
		}
		return list.Items, nil

	case "Deployment":
		dep, err := client.AppsV1().Deployments(ns).Get(ctx, target.Name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		sel, err := metav1.LabelSelectorAsSelector(dep.Spec.Selector)
		if err != nil {
			return nil, err
		}
		list, err := client.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: sel.String()})
		if err != nil {
			return nil, err
		}
		return list.Items, nil

	case "StatefulSet":
		sts, err := client.AppsV1().StatefulSets(ns).Get(ctx, target.Name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		sel, err := metav1.LabelSelectorAsSelector(sts.Spec.Selector)
		if err != nil {
			return nil, err
		}
		list, err := client.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: sel.String()})
		if err != nil {
			return nil, err
		}
		return list.Items, nil

	case "DaemonSet":
		ds, err := client.AppsV1().DaemonSets(ns).Get(ctx, target.Name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		sel, err := metav1.LabelSelectorAsSelector(ds.Spec.Selector)
		if err != nil {
			return nil, err
		}
		list, err := client.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: sel.String()})
		if err != nil {
			return nil, err
		}
		return list.Items, nil

	case "Namespace":
		list, err := client.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, err
		}
		return list.Items, nil

	default:
		return nil, fmt.Errorf("unsupported target kind %q", target.Kind)
	}
}
