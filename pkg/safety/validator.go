package safety

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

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
