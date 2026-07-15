package safety

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"mayhem/pkg/api/v1alpha1"
)

// ValidateExperiment performs static validation on a ChaosExperiment.
func ValidateExperiment(exp *v1alpha1.ChaosExperiment) error {
	if exp == nil {
		return errors.New("experiment is nil")
	}

	// 1. Target Namespace Check
	targetNS := exp.Spec.Target.Namespace
	if targetNS == "" {
		targetNS = exp.Namespace
	}

	// Default forbidden namespaces
	forbidden := map[string]bool{
		"kube-system":     true,
		"kube-public":     true,
		"kube-node-lease": true,
	}
	for _, ns := range exp.Spec.Safety.ForbiddenNamespaces {
		forbidden[ns] = true
	}

	if forbidden[targetNS] {
		return fmt.Errorf("target namespace %q is forbidden by safety policy", targetNS)
	}

	// 2. Duration Checks
	duration, err := time.ParseDuration(exp.Spec.Action.Duration)
	if err != nil {
		return fmt.Errorf("invalid action duration %q: %w", exp.Spec.Action.Duration, err)
	}
	if duration <= 0 {
		return fmt.Errorf("duration %q must be positive", exp.Spec.Action.Duration)
	}

	if exp.Spec.Safety.MaxDuration != "" {
		maxDuration, err := time.ParseDuration(exp.Spec.Safety.MaxDuration)
		if err != nil {
			return fmt.Errorf("invalid safety maxDuration %q: %w", exp.Spec.Safety.MaxDuration, err)
		}
		if duration > maxDuration {
			return fmt.Errorf("experiment duration %s exceeds safety limit of %s", duration, maxDuration)
		}
	}

	// 3. MaxAffectedPods Check
	if exp.Spec.Safety.MaxAffectedPods != "" {
		if err := validateMaxAffectedPods(exp.Spec.Safety.MaxAffectedPods); err != nil {
			return fmt.Errorf("invalid maxAffectedPods: %w", err)
		}
	}

	return nil
}

func validateMaxAffectedPods(val string) error {
	if strings.HasSuffix(val, "%") {
		pctStr := strings.TrimSuffix(val, "%")
		pct, err := strconv.Atoi(pctStr)
		if err != nil || pct <= 0 || pct > 100 {
			return fmt.Errorf("invalid percentage %q, must be between 1 and 100", val)
		}
		return nil
	}
	num, err := strconv.Atoi(val)
	if err != nil || num <= 0 {
		return fmt.Errorf("invalid number %q, must be positive integer", val)
	}
	return nil
}

// CheckMaxAffectedPodsLimit checks if targetCount exceeds the safety limit specified in limitStr.
func CheckMaxAffectedPodsLimit(targetCount, totalCount int, limitStr string) error {
	if limitStr == "" {
		return nil
	}
	if strings.HasSuffix(limitStr, "%") {
		pctStr := strings.TrimSuffix(limitStr, "%")
		pct, err := strconv.Atoi(pctStr)
		if err != nil {
			return err
		}
		limit := (totalCount * pct) / 100
		if limit == 0 && pct > 0 {
			limit = 1 // at least 1 if percentage is non-zero
		}
		if targetCount > limit {
			return fmt.Errorf("target count %d exceeds safety limit of %s (%d pods)", targetCount, limitStr, limit)
		}
		return nil
	}
	limit, err := strconv.Atoi(limitStr)
	if err != nil {
		return err
	}
	if targetCount > limit {
		return fmt.Errorf("target count %d exceeds safety limit of %d pods", targetCount, limit)
	}
	return nil
}

func parsePercentOrInt(val string) (int, bool) {
	if strings.HasSuffix(val, "%") {
		pctStr := strings.TrimSuffix(val, "%")
		pct, _ := strconv.Atoi(pctStr)
		return pct, true
	}
	num, _ := strconv.Atoi(val)
	return num, false
}

// ValidateExperimentWithPolicies performs static validation against ChaosPolicies
func ValidateExperimentWithPolicies(exp *v1alpha1.ChaosExperiment, policies []v1alpha1.ChaosPolicy) error {
	if err := ValidateExperiment(exp); err != nil {
		return err
	}

	targetNS := exp.Spec.Target.Namespace
	if targetNS == "" {
		targetNS = exp.Namespace
	}

	for _, policy := range policies {
		spec := policy.Spec.Safety

		// 1. Check forbidden namespaces
		for _, ns := range spec.ForbiddenNamespaces {
			if targetNS == ns {
				return fmt.Errorf("target namespace %q is forbidden by ChaosPolicy %q", targetNS, policy.Name)
			}
		}

		// 2. Check max duration
		if spec.MaxDuration != "" {
			duration, _ := time.ParseDuration(exp.Spec.Action.Duration)
			maxDuration, err := time.ParseDuration(spec.MaxDuration)
			if err == nil && duration > maxDuration {
				return fmt.Errorf("experiment duration %s exceeds ChaosPolicy %q maxDuration limit of %s", duration, policy.Name, maxDuration)
			}
		}

		// 3. Check max affected pods static limit
		if spec.MaxAffectedPods != "" {
			if err := validateMaxAffectedPods(spec.MaxAffectedPods); err != nil {
				return fmt.Errorf("ChaosPolicy %q has invalid maxAffectedPods: %w", policy.Name, err)
			}
			if exp.Spec.Safety.MaxAffectedPods != "" {
				expVal, expIsPct := parsePercentOrInt(exp.Spec.Safety.MaxAffectedPods)
				polVal, polIsPct := parsePercentOrInt(spec.MaxAffectedPods)
				if !expIsPct && !polIsPct && expVal > polVal {
					return fmt.Errorf("experiment maxAffectedPods %d exceeds ChaosPolicy %q limit of %d", expVal, policy.Name, polVal)
				}
				if expIsPct && polIsPct && expVal > polVal {
					return fmt.Errorf("experiment maxAffectedPods %d%% exceeds ChaosPolicy %q limit of %d%%", expVal, policy.Name, polVal)
				}
			}
		}

		// 4. Static check: Check forbidden labels in experiment's label selector
		if len(spec.ForbiddenLabels) > 0 && exp.Spec.Target.LabelSelector != nil {
			for k, v := range spec.ForbiddenLabels {
				if exp.Spec.Target.LabelSelector.MatchLabels != nil {
					if expVal, ok := exp.Spec.Target.LabelSelector.MatchLabels[k]; ok && expVal == v {
						return fmt.Errorf("experiment target matches forbidden label %s=%s in ChaosPolicy %q", k, v, policy.Name)
					}
				}
				for _, req := range exp.Spec.Target.LabelSelector.MatchExpressions {
					if req.Key == k && req.Operator == metav1.LabelSelectorOpIn {
						for _, val := range req.Values {
							if val == v {
								return fmt.Errorf("experiment target matches forbidden label %s=%s in ChaosPolicy %q", k, v, policy.Name)
							}
						}
					}
				}
			}
		}
	}

	return nil
}

// ValidateTargetPodsWithPolicies performs dynamic validation on resolved target pods and their nodes
func ValidateTargetPodsWithPolicies(exp *v1alpha1.ChaosExperiment, pods []corev1.Pod, nodes []corev1.Node, policies []v1alpha1.ChaosPolicy) error {
	for _, policy := range policies {
		spec := policy.Spec.Safety

		// 0. Check max affected pods dynamically
		if spec.MaxAffectedPods != "" {
			var policyLimit int
			polVal, polIsPct := parsePercentOrInt(spec.MaxAffectedPods)
			if polIsPct {
				policyLimit = (len(pods) * polVal) / 100
				if policyLimit == 0 && polVal > 0 {
					policyLimit = 1
				}
			} else {
				policyLimit = polVal
			}

			requestedLimit := len(pods) // default: all resolved pods
			if exp.Spec.Safety.MaxAffectedPods != "" {
				expVal, expIsPct := parsePercentOrInt(exp.Spec.Safety.MaxAffectedPods)
				if expIsPct {
					requestedLimit = (len(pods) * expVal) / 100
					if requestedLimit == 0 && expVal > 0 {
						requestedLimit = 1
					}
				} else {
					requestedLimit = expVal
				}
			}

			if requestedLimit > policyLimit {
				return fmt.Errorf("requested affected pods (%d) exceeds ChaosPolicy %q maxAffectedPods limit of %s (%d pods)", requestedLimit, policy.Name, spec.MaxAffectedPods, policyLimit)
			}
		}

		// 1. Check forbidden labels on pods
		if len(spec.ForbiddenLabels) > 0 {
			for _, pod := range pods {
				for k, v := range spec.ForbiddenLabels {
					if val, ok := pod.Labels[k]; ok && val == v {
						return fmt.Errorf("pod %s/%s matches forbidden label %s=%s in ChaosPolicy %q", pod.Namespace, pod.Name, k, v, policy.Name)
					}
				}
			}
		}

		// 2. Check forbidden node pools
		if len(spec.ForbiddenNodePools) > 0 {
			forbiddenPools := make(map[string]bool)
			for _, pool := range spec.ForbiddenNodePools {
				forbiddenPools[pool] = true
			}

			nodePoolMap := make(map[string]string)
			for _, node := range nodes {
				poolKeys := []string{
					"cloud.google.com/gke-nodepool",
					"agentpool",
					"kubernetes.io/arch",
					"kops.k8s.io/instancegroup",
					"topology.kubernetes.io/zone",
				}
				for _, key := range poolKeys {
					if poolVal, ok := node.Labels[key]; ok {
						nodePoolMap[node.Name] = poolVal
						break
					}
				}
			}

			for _, pod := range pods {
				nodeName := pod.Spec.NodeName
				if nodeName == "" {
					continue
				}
				if poolVal, ok := nodePoolMap[nodeName]; ok {
					if forbiddenPools[poolVal] {
						return fmt.Errorf("pod %s/%s is scheduled on forbidden node pool %q (node %s) in ChaosPolicy %q", pod.Namespace, pod.Name, poolVal, nodeName, policy.Name)
					}
				}
			}
		}
	}
	return nil
}
