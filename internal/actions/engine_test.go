package actions

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"mayhem/api/v1alpha1"
	"mayhem/internal/actions/podkill"
	"mayhem/internal/resolver"
)

func TestFactoryAndPodKill(t *testing.T) {
	// Test Factory Router
	handler, err := GetActionHandler(v1alpha1.ActionPodKill)
	if err != nil {
		t.Fatalf("unexpected error getting PodKill handler: %v", err)
	}
	if _, ok := handler.(*podkill.PodKillAction); !ok {
		t.Fatalf("expected PodKillAction handler, got %T", handler)
	}

	// Create fake clientset with dummy resources
	ns := "test-ns"
	podName := "test-pod"
	client := fake.NewSimpleClientset(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      podName,
				Namespace: ns,
			},
		},
		&appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-dep",
				Namespace: ns,
			},
			Spec: appsv1.DeploymentSpec{
				Selector: &metav1.LabelSelector{
					MatchLabels: map[string]string{"app": "test"},
				},
			},
		},
	)

	exp := &v1alpha1.ChaosExperiment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-exp",
			Namespace: ns,
		},
		Spec: v1alpha1.ChaosExperimentSpec{
			Target: v1alpha1.TargetSpec{
				Kind:      "Pod",
				Name:      podName,
				Namespace: ns,
			},
			Action: v1alpha1.ActionSpec{
				Type:     v1alpha1.ActionPodKill,
				Duration: "10s",
			},
			Safety: v1alpha1.SafetySpec{
				MaxAffectedPods: "1",
			},
		},
	}

	// Resolve Target Pods
	pods, err := resolver.ResolveTargetPods(context.Background(), client, exp)
	if err != nil {
		t.Fatalf("failed to resolve pods: %v", err)
	}
	if len(pods) != 1 || pods[0].Name != podName {
		t.Fatalf("expected resolved pod %q, got: %v", podName, pods)
	}

	// Inject PodKill (which deletes the pod)
	err = handler.Execute(context.Background(), client, nil, exp)
	if err != nil {
		t.Fatalf("failed to inject pod kill: %v", err)
	}

	// Verify pod is deleted from fake clientset
	_, err = client.CoreV1().Pods(ns).Get(context.Background(), podName, metav1.GetOptions{})
	if err == nil {
		t.Fatal("expected pod to be deleted, but it still exists")
	}
}
