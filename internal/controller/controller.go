package controller

import (
	"context"
	"fmt"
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

	"mayhem/api/v1alpha1"
	"mayhem/internal/actions"
	"mayhem/internal/events"
	"mayhem/internal/guardrails"
	"mayhem/internal/metrics"
	"mayhem/internal/resolver"
	"mayhem/internal/rollback"
	"mayhem/internal/safety"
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

	rollbackMgr := rollback.NewRollbackManager(r.KubeClient, r.RESTConfig)

	// Handle deletion/cleanup path
	if !exp.ObjectMeta.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(exp, mayhemFinalizer) {
			logger.Info("Deleting experiment, executing rollback", "name", exp.Name)
			if exp.Status.Phase == v1alpha1.PhaseRunning {
				r.runRollback(ctx, exp, rollbackMgr)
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
			events.EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, events.ReasonFailed, msg)
			_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
			return ctrl.Result{}, nil
		}

		// Perform dynamic safety checks (forbidden labels & node pools on target pods)
		if len(policies) > 0 {
			pods, err := resolver.ResolveTargetPods(ctx, r.KubeClient, exp)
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
					events.EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, events.ReasonFailed, msg)
					_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
					return ctrl.Result{}, nil
				}
			}
		}

		// Transition to Running
		events.EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, events.ReasonStarted, "Experiment validation passed. Injecting chaos.")
		if err := r.updatePhase(ctx, exp, v1alpha1.PhaseRunning, "Injecting and executing chaos"); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil

	case v1alpha1.PhaseRunning:
		// Fetch ChaosPolicies for guardrails
		policyList := &v1alpha1.ChaosPolicyList{}
		var policies []v1alpha1.ChaosPolicy
		if err := r.List(ctx, policyList, client.InNamespace(exp.Namespace)); err == nil {
			policies = policyList.Items
		}

		// Evaluate guardrails
		if err := guardrails.Evaluate(ctx, r.KubeClient, exp, policies); err != nil {
			logger.Info("Guardrail threshold exceeded, rolling back", "name", exp.Name, "error", err)
			events.EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, "GuardrailTriggered", err.Error())
			if err := r.updatePhase(ctx, exp, v1alpha1.PhaseRollback, fmt.Sprintf("Guardrail triggered rollback: %v", err)); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{Requeue: true}, nil
		}

		// Parse experiment duration
		duration, err := time.ParseDuration(exp.Spec.Action.Duration)
		if err != nil {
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
			handler, err := actions.GetActionHandler(exp.Spec.Action.Type)
			if err != nil {
				msg := fmt.Sprintf("Failed to get action handler: %v", err)
				_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
				return ctrl.Result{}, nil
			}

			logger.Info("Injecting chaos fault", "type", exp.Spec.Action.Type)
			injectStart := time.Now()
			err = handler.Execute(ctx, r.KubeClient, r.RESTConfig, exp)
			if err != nil {
				msg := fmt.Sprintf("Injection failed: %v", err)
				logger.Error(err, "Chaos injection failed")
				events.EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, events.ReasonFailed, msg)
				// Try to run rollback to ensure clean state
				_ = handler.Rollback(ctx, r.KubeClient, r.RESTConfig, exp)
				_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
				return ctrl.Result{}, nil
			}
			metrics.ActionExecutionTime.WithLabelValues(string(exp.Spec.Action.Type)).Observe(time.Since(injectStart).Seconds())

			// Add Injected Condition
			exp.Status.Conditions = append(exp.Status.Conditions, metav1.Condition{
				Type:               "Injected",
				Status:             metav1.ConditionTrue,
				LastTransitionTime: metav1.Now(),
				Reason:             "InjectionSucceeded",
				Message:            "Chaos fault injected successfully",
			})
			exp.Status.Message = "Chaos fault running"
			events.EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, events.ReasonRunning, "Chaos fault running inside target workloads")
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
		r.runRollback(ctx, exp, rollbackMgr)
		return ctrl.Result{}, nil

	case v1alpha1.PhaseCompleted, v1alpha1.PhaseFailed:
		// End of lifecycle
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

func (r *ChaosExperimentReconciler) runRollback(ctx context.Context, exp *v1alpha1.ChaosExperiment, rollbackMgr *rollback.RollbackManager) {
	events.EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, events.ReasonRollback, "Rolling back chaos fault")

	err := rollbackMgr.ExecuteRollback(ctx, exp)
	if err != nil {
		msg := fmt.Sprintf("Rollback execution failed: %v", err)
		events.EmitEvent(r.Recorder, exp, corev1.EventTypeWarning, events.ReasonFailed, msg)
		_ = r.updatePhase(ctx, exp, v1alpha1.PhaseFailed, msg)
		return
	}
	metrics.RollbackTotal.Inc()

	// Add RolledBack Condition
	exp.Status.Conditions = append(exp.Status.Conditions, metav1.Condition{
		Type:               "RolledBack",
		Status:             metav1.ConditionTrue,
		LastTransitionTime: metav1.Now(),
		Reason:             "RollbackSucceeded",
		Message:            "Chaos fault rolled back successfully",
	})
	events.EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, events.ReasonRolledBack, "Rollback completed successfully")
	events.EmitEvent(r.Recorder, exp, corev1.EventTypeNormal, events.ReasonFinished, "Chaos experiment finished")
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
			metrics.ActiveExperiments.Inc()
		}
		if oldPhase == v1alpha1.PhaseRunning {
			metrics.ActiveExperiments.Dec()
		}

		if phase == v1alpha1.PhaseCompleted {
			metrics.CompletedExperimentsTotal.Inc()
			if exp.Status.StartTime != nil {
				metrics.ExperimentDuration.Observe(time.Since(exp.Status.StartTime.Time).Seconds())
			}
		}
		if phase == v1alpha1.PhaseFailed {
			metrics.FailedExperimentsTotal.Inc()
			if exp.Status.StartTime != nil {
				metrics.ExperimentDuration.Observe(time.Since(exp.Status.StartTime.Time).Seconds())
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
