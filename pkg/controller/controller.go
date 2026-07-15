package controller

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"mayhem/pkg/api/v1alpha1"
	"mayhem/pkg/engine"
	"mayhem/pkg/safety"
)

const mayhemFinalizer = "mayhem.sh/finalizer"

// ChaosExperimentReconciler reconciles a ChaosExperiment object
type ChaosExperimentReconciler struct {
	client.Client
	Scheme     *runtime.Scheme
	RESTConfig *rest.Config
	KubeClient kubernetes.Interface
	Recorder   record.EventRecorder
}

// Reconcile is part of the main kubernetes reconciliation loop
func (r *ChaosExperimentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Fetch ChaosExperiment resource
	exp := &v1alpha1.ChaosExperiment{}
	err := r.Get(ctx, req.NamespacedName, exp)
	if err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Handle deletion/cleanup path
	if !exp.ObjectMeta.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(exp, mayhemFinalizer) {
			logger.Info("Deleting experiment, executing rollback", "name", exp.Name)
			if exp.Status.Phase == v1alpha1.PhaseRunning {
				r.runRollback(ctx, exp)
			}
			controllerutil.RemoveFinalizer(exp, mayhemFinalizer)
			if err := r.Update(ctx, exp); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	// Register finalizer
	if !controllerutil.ContainsFinalizer(exp, mayhemFinalizer) {
		controllerutil.AddFinalizer(exp, mayhemFinalizer)
		if err := r.Update(ctx, exp); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Initialize Phase if empty
	if exp.Status.Phase == "" {
		if err := r.updatePhase(ctx, exp, v1alpha1.PhasePending, "Experiment created, awaiting validation"); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	switch exp.Status.Phase {
	case v1alpha1.PhasePending:
		// Transition to Validating
		if err := r.updatePhase(ctx, exp, v1alpha1.PhaseValidating, "Validating safety constraints"); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil

	case v1alpha1.PhaseValidating:
		// Fetch ChaosPolicies in the namespace
		policyList := &v1alpha1.ChaosPolicyList{}
		var policies []v1alpha1.ChaosPolicy
		if err := r.List(ctx, policyList, client.InNamespace(exp.Namespace)); err == nil {
			policies = policyList.Items
		}

		// Perform static safety validation (including ChaosPolicies)
		if err := safety.ValidateExperimentWithPolicies(exp, policies); err != nil {
			msg := fmt.Sprintf("Safety validation failed: %v", err)
			logger.Error(err, "Safety check failed")
			EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, ReasonFailed, msg)
			_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
			return ctrl.Result{}, nil
		}

		// Perform dynamic safety checks (forbidden labels & node pools on target pods)
		if len(policies) > 0 {
			pods, err := engine.ResolveTargetPods(ctx, r.KubeClient, exp)
			if err == nil && len(pods) > 0 {
				var nodes []corev1.Node
				nodeMap := make(map[string]bool)
				for _, pod := range pods {
					if pod.Spec.NodeName != "" && !nodeMap[pod.Spec.NodeName] {
						nodeMap[pod.Spec.NodeName] = true
						if node, err := r.KubeClient.CoreV1().Nodes().Get(ctx, pod.Spec.NodeName, metav1.GetOptions{}); err == nil {
							nodes = append(nodes, *node)
						}
					}
				}
				if err := safety.ValidateTargetPodsWithPolicies(exp, pods, nodes, policies); err != nil {
					msg := fmt.Sprintf("Safety Policy violation: %v", err)
					logger.Error(err, "Dynamic safety policy check failed")
					EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, ReasonFailed, msg)
					_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
					return ctrl.Result{}, nil
				}
			}
		}

		// Transition to Running
		EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, ReasonStarted, "Experiment validation passed. Injecting chaos.")
		if err := r.updatePhase(ctx, exp, v1alpha1.PhaseRunning, "Injecting and executing chaos"); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil

	case v1alpha1.PhaseRunning:
		// Evaluate guardrails
		if err := r.EvaluateGuardrails(ctx, exp); err != nil {
			logger.Info("Guardrail threshold exceeded, rolling back", "name", exp.Name, "error", err)
			EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, "GuardrailTriggered", err.Error())
			if err := r.updatePhase(ctx, exp, v1alpha1.PhaseRollback, fmt.Sprintf("Guardrail triggered rollback: %v", err)); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{Requeue: true}, nil
		}

		// Parse experiment duration
		duration, err := time.ParseDuration(exp.Spec.Action.Duration)
		if err != nil {
			// This shouldn't happen due to validation, but handle anyway
			_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, fmt.Sprintf("Invalid duration: %v", err))
			return ctrl.Result{}, nil
		}

		// If start time is not set, set it now
		if exp.Status.StartTime == nil {
			now := metav1.Now()
			exp.Status.StartTime = &now
			if err := r.Status().Update(ctx, exp); err != nil {
				return ctrl.Result{}, err
			}
		}

		// Check if condition 'Injected' is True
		hasInjected := false
		for _, cond := range exp.Status.Conditions {
			if cond.Type == "Injected" && cond.Status == metav1.ConditionTrue {
				hasInjected = true
				break
			}
		}

		if !hasInjected {
			// Get action handler and inject
			handler, err := engine.GetActionHandler(exp.Spec.Action.Type)
			if err != nil {
				msg := fmt.Sprintf("Failed to get action handler: %v", err)
				_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
				return ctrl.Result{}, nil
			}

			logger.Info("Injecting chaos fault", "type", exp.Spec.Action.Type)
			injectStart := time.Now()
			err = handler.Inject(ctx, r.KubeClient, r.RESTConfig, exp)
			if err != nil {
				msg := fmt.Sprintf("Injection failed: %v", err)
				logger.Error(err, "Chaos injection failed")
				EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, ReasonFailed, msg)
				// Try to run rollback to ensure clean state
				_ = handler.Rollback(ctx, r.KubeClient, r.RESTConfig, exp)
				_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
				return ctrl.Result{}, nil
			}
			ActionExecutionTime.WithLabelValues(string(exp.Spec.Action.Type)).Observe(time.Since(injectStart).Seconds())

			// Add Injected Condition
			exp.Status.Conditions = append(exp.Status.Conditions, metav1.Condition{
				Type:               "Injected",
				Status:             metav1.ConditionTrue,
				LastTransitionTime: metav1.Now(),
				Reason:             "InjectionSucceeded",
				Message:            "Chaos fault injected successfully",
			})
			exp.Status.Message = "Chaos fault running"
			EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, ReasonRunning, "Chaos fault running inside target workloads")
			if err := r.Status().Update(ctx, exp); err != nil {
				return ctrl.Result{}, err
			}
		}

		// Check if duration has elapsed
		elapsed := time.Since(exp.Status.StartTime.Time)
		if elapsed >= duration {
			logger.Info("Duration elapsed, initiating rollback", "name", exp.Name)
			if err := r.updatePhase(ctx, exp, v1alpha1.PhaseRollback, "Duration elapsed, starting rollback"); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{Requeue: true}, nil
		}

		// Requeue remaining duration (capped at 5 seconds for guardrail checks)
		requeueAfter := duration - elapsed
		if requeueAfter > 5*time.Second {
			requeueAfter = 5 * time.Second
		}
		return ctrl.Result{RequeueAfter: requeueAfter}, nil

	case v1alpha1.PhaseRollback:
		r.runRollback(ctx, exp)
		return ctrl.Result{}, nil

	case v1alpha1.PhaseCompleted, v1alpha1.PhaseFailed:
		// End of lifecycle
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

func (r *ChaosExperimentReconciler) runRollback(ctx context.Context, exp *v1alpha1.ChaosExperiment) {
	EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, ReasonRollback, "Rolling back chaos fault")
	handler, err := engine.GetActionHandler(exp.Spec.Action.Type)
	if err != nil {
		_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, fmt.Sprintf("Failed to get rollback handler: %v", err))
		return
	}

	err = handler.Rollback(ctx, r.KubeClient, r.RESTConfig, exp)
	if err != nil {
		msg := fmt.Sprintf("Rollback execution failed: %v", err)
		EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, ReasonFailed, msg)
		_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
		return
	}
	RollbackTotal.Inc()

	// Add RolledBack Condition
	exp.Status.Conditions = append(exp.Status.Conditions, metav1.Condition{
		Type:               "RolledBack",
		Status:             metav1.ConditionTrue,
		LastTransitionTime: metav1.Now(),
		Reason:             "RollbackSucceeded",
		Message:            "Chaos fault rolled back successfully",
	})
	EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, ReasonRolledBack, "Rollback completed successfully")
	EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, ReasonFinished, "Chaos experiment finished")
	_ = r.updatePhase(ctx, exp, v1alpha1.PhaseCompleted, "Chaos experiment completed and rolled back successfully")
}

func (r *ChaosExperimentReconciler) updatePhase(ctx context.Context, exp *v1alpha1.ChaosExperiment, phase v1alpha1.ChaosPhase, message string) error {
	oldPhase := exp.Status.Phase
	exp.Status.Phase = phase
	exp.Status.Message = message
	now := metav1.Now()
	if phase == v1alpha1.PhaseRunning && exp.Status.StartTime == nil {
		exp.Status.StartTime = &now
	}
	if (phase == v1alpha1.PhaseCompleted || phase == v1alpha1.PhaseFailed) && exp.Status.EndTime == nil {
		exp.Status.EndTime = &now
	}

	// Update Prometheus metrics
	if oldPhase != phase {
		if phase == v1alpha1.PhaseRunning {
			ActiveExperiments.Inc()
		}
		if oldPhase == v1alpha1.PhaseRunning {
			ActiveExperiments.Dec()
		}

		if phase == v1alpha1.PhaseCompleted {
			CompletedExperimentsTotal.Inc()
			if exp.Status.StartTime != nil {
				ExperimentDuration.Observe(time.Since(exp.Status.StartTime.Time).Seconds())
			}
		}
		if phase == v1alpha1.PhaseFailed {
			FailedExperimentsTotal.Inc()
			if exp.Status.StartTime != nil {
				ExperimentDuration.Observe(time.Since(exp.Status.StartTime.Time).Seconds())
			}
		}
	}

	return r.Status().Update(ctx, exp)
}

// SetupWithManager sets up the controller with the Manager.
func (r *ChaosExperimentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.ChaosExperiment{}).
		Complete(r)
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

// EvaluateGuardrails checks if any active guardrails are exceeded
func (r *ChaosExperimentReconciler) EvaluateGuardrails(ctx context.Context, exp *v1alpha1.ChaosExperiment) error {
	policyList := &v1alpha1.ChaosPolicyList{}
	if err := r.List(ctx, policyList, client.InNamespace(exp.Namespace)); err != nil {
		return nil
	}

	if len(policyList.Items) == 0 {
		return nil
	}

	var pods []corev1.Pod
	var podsFetched bool
	fetchPods := func() {
		if !podsFetched {
			if p, err := engine.ResolveTargetPods(ctx, r.KubeClient, exp); err == nil {
				pods = p
			}
			podsFetched = true
		}
	}

	for _, policy := range policyList.Items {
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
