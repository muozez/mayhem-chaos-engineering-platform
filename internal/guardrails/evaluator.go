package guardrails

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
	"mayhem/api/v1alpha1"
	"mayhem/internal/resolver"
)

// Evaluate checks all guardrails on the active policies in the experiment's namespace.
func Evaluate(ctx context.Context, client kubernetes.Interface, exp *v1alpha1.ChaosExperiment, policies []v1alpha1.ChaosPolicy) error {
	if len(policies) == 0 {
		return nil
	}

	var pods []corev1.Pod
	var podsFetched bool
	fetchPods := func() {
		if !podsFetched {
			if p, err := resolver.ResolveTargetPods(ctx, client, exp); err == nil {
				pods = p
			}
			podsFetched = true
		}
	}

	for _, policy := range policies {
		for _, guard := range policy.Spec.Guardrails {
			switch guard.Type {
			case "PodCrash", "PodCrashRate":
				fetchPods()
				if len(pods) == 0 {
					continue
				}

				totalRestarts := 0
				crashingPods := 0
				for _, pod := range pods {
					for _, cs := range pod.Status.ContainerStatuses {
						if cs.RestartCount > 0 {
							totalRestarts += int(cs.RestartCount)
						}
						if cs.State.Waiting != nil {
							reason := cs.State.Waiting.Reason
							if reason == "CrashLoopBackOff" || reason == "Error" || reason == "ContainerCannotRun" {
								crashingPods++
							}
						}
						if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
							crashingPods++
						}
					}
				}

				if guard.Type == "PodCrash" && totalRestarts > 0 {
					thresholdVal := parseThresholdInt(guard.Threshold)
					if totalRestarts > thresholdVal {
						return fmt.Errorf("PodCrash guardrail exceeded: total restarts is %d (threshold is %s) on ChaosPolicy %s", totalRestarts, guard.Threshold, policy.Name)
					}
				}

				if guard.Type == "PodCrashRate" {
					val, isPct := parsePercentOrInt(guard.Threshold)
					if isPct {
						pct := (crashingPods * 100) / len(pods)
						if pct > val {
							return fmt.Errorf("PodCrashRate guardrail exceeded: crashing pods is %d/%d (%d%%, threshold is %s) on ChaosPolicy %s", crashingPods, len(pods), pct, guard.Threshold, policy.Name)
						}
					} else {
						if crashingPods > val {
							return fmt.Errorf("PodCrashRate guardrail exceeded: crashing pods is %d (threshold is %s) on ChaosPolicy %s", crashingPods, guard.Threshold, policy.Name)
						}
					}
				}

			default:
				annoKey := fmt.Sprintf("mayhem.sh/mock-%s", strings.ToLower(guard.Type))
				mockVal, hasMock := exp.Annotations[annoKey]
				if !hasMock {
					continue
				}

				if err := evaluateMockMetric(guard.Type, mockVal, guard.Threshold); err != nil {
					return fmt.Errorf("%s guardrail exceeded: %w on ChaosPolicy %s", guard.Type, err, policy.Name)
				}
			}
		}
	}

	return nil
}

func parseThresholdInt(t string) int {
	t = strings.TrimSpace(t)
	t = strings.TrimPrefix(t, ">")
	t = strings.TrimPrefix(t, "=")
	t = strings.TrimSpace(t)
	val, _ := strconv.Atoi(t)
	return val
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

func evaluateMockMetric(metricType, mockVal, threshold string) error {
	threshold = strings.TrimSpace(threshold)
	isGreater := strings.HasPrefix(threshold, ">")
	thresholdValStr := strings.TrimPrefix(threshold, ">")
	thresholdValStr = strings.TrimPrefix(thresholdValStr, "=")
	thresholdValStr = strings.TrimSpace(thresholdValStr)

	switch metricType {
	case "RequestLatency":
		mv, err1 := time.ParseDuration(mockVal)
		tv, err2 := time.ParseDuration(thresholdValStr)
		if err1 == nil && err2 == nil {
			if isGreater && mv > tv {
				return fmt.Errorf("latency %s exceeds threshold %s", mockVal, threshold)
			}
		}
	case "ErrorRate", "CPUUsage", "MemoryUsage":
		mvStr := strings.TrimSuffix(mockVal, "%")
		tvStr := strings.TrimSuffix(thresholdValStr, "%")
		mv, err1 := strconv.ParseFloat(mvStr, 64)
		tv, err2 := strconv.ParseFloat(tvStr, 64)
		if err1 == nil && err2 == nil {
			if isGreater && mv > tv {
				return fmt.Errorf("value %s exceeds threshold %s", mockVal, threshold)
			}
		}
	case "Prometheus":
		mv, err1 := strconv.ParseFloat(mockVal, 64)
		tv, err2 := strconv.ParseFloat(thresholdValStr, 64)
		if err1 == nil && err2 == nil {
			if isGreater && mv > tv {
				return fmt.Errorf("value %s exceeds threshold %s", mockVal, threshold)
			}
		}
	}
	return nil
}
