package safety

import (
	"testing"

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
