package safety

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"mayhem/pkg/api/v1alpha1"
)

func TestValidateExperiment(t *testing.T) {
	tests := []struct {
		name    string
		exp     *v1alpha1.ChaosExperiment
		wantErr bool
	}{
		{
			name: "valid basic experiment",
			exp: &v1alpha1.ChaosExperiment{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default"},
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Kind: "Deployment",
						Name: "my-app",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "60s",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "forbidden namespace (kube-system)",
			exp: &v1alpha1.ChaosExperiment{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default"},
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Kind:      "Pod",
						Namespace: "kube-system",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "60s",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "custom forbidden namespace",
			exp: &v1alpha1.ChaosExperiment{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default"},
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Kind:      "Pod",
						Namespace: "production",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "60s",
					},
					Safety: v1alpha1.SafetySpec{
						ForbiddenNamespaces: []string{"production"},
					},
				},
			},
			wantErr: true,
		},
		{
			name: "invalid duration format",
			exp: &v1alpha1.ChaosExperiment{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default"},
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Kind: "Deployment",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "invalid-duration",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "negative duration",
			exp: &v1alpha1.ChaosExperiment{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default"},
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Kind: "Deployment",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "-5s",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "duration exceeds safety limit",
			exp: &v1alpha1.ChaosExperiment{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default"},
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Kind: "Deployment",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "10m",
					},
					Safety: v1alpha1.SafetySpec{
						MaxDuration: "5m",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "invalid max affected pods percentage",
			exp: &v1alpha1.ChaosExperiment{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default"},
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Kind: "Deployment",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "60s",
					},
					Safety: v1alpha1.SafetySpec{
						MaxAffectedPods: "150%",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "invalid max affected pods negative number",
			exp: &v1alpha1.ChaosExperiment{
				ObjectMeta: metav1.ObjectMeta{Namespace: "default"},
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Kind: "Deployment",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "60s",
					},
					Safety: v1alpha1.SafetySpec{
						MaxAffectedPods: "-5",
					},
				},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateExperiment(tt.exp); (err != nil) != tt.wantErr {
				t.Errorf("ValidateExperiment() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckMaxAffectedPodsLimit(t *testing.T) {
	tests := []struct {
		name        string
		targetCount int
		totalCount  int
		limitStr    string
		wantErr     bool
	}{
		{
			name:        "absolute limit - not exceeded",
			targetCount: 2,
			totalCount:  10,
			limitStr:    "3",
			wantErr:     false,
		},
		{
			name:        "absolute limit - exceeded",
			targetCount: 4,
			totalCount:  10,
			limitStr:    "3",
			wantErr:     true,
		},
		{
			name:        "percentage limit - not exceeded",
			targetCount: 2,
			totalCount:  10,
			limitStr:    "30%",
			wantErr:     false,
		},
		{
			name:        "percentage limit - exceeded",
			targetCount: 4,
			totalCount:  10,
			limitStr:    "30%",
			wantErr:     true,
		},
		{
			name:        "percentage limit small count - rounded to 1 minimum",
			targetCount: 1,
			totalCount:  3,
			limitStr:    "20%", // 20% of 3 is 0.6 -> limit is 1
			wantErr:     false,
		},
		{
			name:        "percentage limit small count - exceeded",
			targetCount: 2,
			totalCount:  3,
			limitStr:    "20%", // 20% of 3 is 0.6 -> limit is 1
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := CheckMaxAffectedPodsLimit(tt.targetCount, tt.totalCount, tt.limitStr); (err != nil) != tt.wantErr {
				t.Errorf("CheckMaxAffectedPodsLimit() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateExperimentWithPolicies(t *testing.T) {
	policies := []v1alpha1.ChaosPolicy{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "safety-policy"},
			Spec: v1alpha1.ChaosPolicySpec{
				Safety: v1alpha1.SafetySpec{
					ForbiddenNamespaces: []string{"restricted-ns"},
					ForbiddenLabels:     map[string]string{"env": "prod"},
					MaxDuration:         "2m",
				},
			},
		},
	}

	tests := []struct {
		name    string
		exp     *v1alpha1.ChaosExperiment
		wantErr bool
	}{
		{
			name: "policy namespace violation",
			exp: &v1alpha1.ChaosExperiment{
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Namespace: "restricted-ns",
						Kind:      "Pod",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "60s",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "policy duration violation",
			exp: &v1alpha1.ChaosExperiment{
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Namespace: "default",
						Kind:      "Pod",
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "5m",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "policy label selector violation",
			exp: &v1alpha1.ChaosExperiment{
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Namespace: "default",
						Kind:      "Pod",
						LabelSelector: &metav1.LabelSelector{
							MatchLabels: map[string]string{"env": "prod"},
						},
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "60s",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "policy pass",
			exp: &v1alpha1.ChaosExperiment{
				Spec: v1alpha1.ChaosExperimentSpec{
					Target: v1alpha1.TargetSpec{
						Namespace: "default",
						Kind:      "Pod",
						LabelSelector: &metav1.LabelSelector{
							MatchLabels: map[string]string{"env": "dev"},
						},
					},
					Action: v1alpha1.ActionSpec{
						Type:     v1alpha1.ActionPodKill,
						Duration: "60s",
					},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateExperimentWithPolicies(tt.exp, policies); (err != nil) != tt.wantErr {
				t.Errorf("ValidateExperimentWithPolicies() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateTargetPodsWithPolicies(t *testing.T) {
	policies := []v1alpha1.ChaosPolicy{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "pod-label-policy"},
			Spec: v1alpha1.ChaosPolicySpec{
				Safety: v1alpha1.SafetySpec{
					ForbiddenLabels:    map[string]string{"critical": "true"},
					ForbiddenNodePools: []string{"system-pool"},
				},
			},
		},
	}

	podsViolatingLabel := []corev1.Pod{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:   "critical-pod",
				Labels: map[string]string{"critical": "true"},
			},
		},
	}

	podsViolatingNodePool := []corev1.Pod{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name: "normal-pod",
			},
			Spec: corev1.PodSpec{
				NodeName: "system-node",
			},
		},
	}

	nodes := []corev1.Node{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:   "system-node",
				Labels: map[string]string{"agentpool": "system-pool"},
			},
		},
	}

	exp := &v1alpha1.ChaosExperiment{}
	if err := ValidateTargetPodsWithPolicies(exp, podsViolatingLabel, nil, policies); err == nil {
		t.Errorf("expected validation to fail for forbidden label")
	}

	if err := ValidateTargetPodsWithPolicies(exp, podsViolatingNodePool, nodes, policies); err == nil {
		t.Errorf("expected validation to fail for forbidden node pool")
	}

	podsPassing := []corev1.Pod{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:   "normal-pod",
				Labels: map[string]string{"critical": "false"},
			},
			Spec: corev1.PodSpec{
				NodeName: "user-node",
			},
		},
	}

	userNodes := []corev1.Node{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:   "user-node",
				Labels: map[string]string{"agentpool": "user-pool"},
			},
		},
	}

	if err := ValidateTargetPodsWithPolicies(exp, podsPassing, userNodes, policies); err != nil {
		t.Errorf("expected validation to pass: %v", err)
	}
}

