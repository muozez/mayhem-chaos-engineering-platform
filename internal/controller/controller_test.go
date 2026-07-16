package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	"mayhem/api/v1alpha1"
	"mayhem/internal/guardrails"
)

func TestControllerReconciliation(t *testing.T) {
	// Set up scheme
	scheme := runtime.NewScheme()
	_ = v1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	ns := "test-ns"
	podName := "test-pod"

	// Create a dummy experiment that is Pending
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

	// Create fake controller-runtime client
	c := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(exp).WithStatusSubresource(exp).Build()

	// Create fake client-go clientset with target pod
	kubeClient := fake.NewSimpleClientset(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      podName,
			Namespace: ns,
		},
	})

	reconciler := &ChaosExperimentReconciler{
		Client:     c,
		Scheme:     scheme,
		KubeClient: kubeClient,
		Recorder:   record.NewFakeRecorder(10),
	}

	// 1. First reconcile: should initialize Phase to Pending
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      exp.Name,
			Namespace: exp.Namespace,
		},
	}
	_, err := reconciler.Reconcile(context.Background(), req)
	if err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}

	// Check status
	updatedExp := &v1alpha1.ChaosExperiment{}
	_ = c.Get(context.Background(), req.NamespacedName, updatedExp)
	if updatedExp.Status.Phase != v1alpha1.PhasePending {
		t.Fatalf("expected phase to be Pending, got %s", updatedExp.Status.Phase)
	}

	// 2. Second reconcile: Pending -> Validating
	_, err = reconciler.Reconcile(context.Background(), req)
	if err != nil {
		t.Fatalf("second reconcile failed: %v", err)
	}
	_ = c.Get(context.Background(), req.NamespacedName, updatedExp)
	if updatedExp.Status.Phase != v1alpha1.PhaseValidating {
		t.Fatalf("expected phase to be Validating, got %s", updatedExp.Status.Phase)
	}

	// 3. Third reconcile: Validating -> Running
	_, err = reconciler.Reconcile(context.Background(), req)
	if err != nil {
		t.Fatalf("third reconcile failed: %v", err)
	}
	_ = c.Get(context.Background(), req.NamespacedName, updatedExp)
	if updatedExp.Status.Phase != v1alpha1.PhaseRunning {
		t.Fatalf("expected phase to be Running, got %s", updatedExp.Status.Phase)
	}

	// 4. Fourth reconcile: Executes injection while in Running phase
	_, err = reconciler.Reconcile(context.Background(), req)
	if err != nil {
		t.Fatalf("fourth reconcile failed: %v", err)
	}

	// Verify pod is deleted in fake client-go client
	_, err = kubeClient.CoreV1().Pods(ns).Get(context.Background(), podName, metav1.GetOptions{})
	if err == nil {
		t.Fatal("expected pod to be deleted by PodKill injector, but it exists")
	}
}

func TestEvaluateGuardrails(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = v1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	ns := "test-ns"

	// Create ChaosPolicy
	policy := &v1alpha1.ChaosPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-policy",
			Namespace: ns,
		},
		Spec: v1alpha1.ChaosPolicySpec{
			Guardrails: []v1alpha1.GuardrailSpec{
				{
					Type:      "PodCrash",
					Threshold: "> 1",
				},
				{
					Type:      "RequestLatency",
					Threshold: "> 200ms",
				},
			},
		},
	}

	// Experiment with annotations violating latency threshold
	expViolatingLatency := &v1alpha1.ChaosExperiment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "exp-lat",
			Namespace: ns,
			Annotations: map[string]string{
				"mayhem.sh/mock-requestlatency": "300ms",
			},
		},
		Spec: v1alpha1.ChaosExperimentSpec{
			Target: v1alpha1.TargetSpec{
				Kind:      "Pod",
				Namespace: ns,
			},
		},
	}

	// Experiment passing latency
	expPassingLatency := &v1alpha1.ChaosExperiment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "exp-pass",
			Namespace: ns,
			Annotations: map[string]string{
				"mayhem.sh/mock-requestlatency": "100ms",
			},
		},
		Spec: v1alpha1.ChaosExperimentSpec{
			Target: v1alpha1.TargetSpec{
				Kind:      "Pod",
				Namespace: ns,
			},
		},
	}

	c := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(policy).Build()
	kubeClient := fake.NewSimpleClientset()

	// 1. Evaluate violating latency
	policyList := &v1alpha1.ChaosPolicyList{}
	_ = c.List(context.Background(), policyList)
	err := guardrails.Evaluate(context.Background(), kubeClient, expViolatingLatency, policyList.Items)
	if err == nil {
		t.Error("expected error for latency guardrail violation, got nil")
	}

	// 2. Evaluate passing latency
	err = guardrails.Evaluate(context.Background(), kubeClient, expPassingLatency, policyList.Items)
	if err != nil {
		t.Errorf("expected no error for passing latency, got: %v", err)
	}
}
