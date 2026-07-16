package controller

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"mayhem/api/v1alpha1"
	"mayhem/internal/scheduler"
)

// ChaosScheduleReconciler reconciles a ChaosSchedule object
type ChaosScheduleReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

// Reconcile handles ChaosSchedule resources
func (r *ChaosScheduleReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	schedule := &v1alpha1.ChaosSchedule{}
	err := r.Get(ctx, req.NamespacedName, schedule)
	if err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// 1. Parse Cron expression
	cronSched, err := scheduler.ParseCron(schedule.Spec.Schedule)
	if err != nil {
		msg := fmt.Sprintf("Invalid cron schedule %q: %v", schedule.Spec.Schedule, err)
		r.Recorder.Event(schedule, corev1.EventTypeWarning, "InvalidSchedule", msg)
		return ctrl.Result{}, nil // Do not retry for static configuration error
	}

	if schedule.Spec.Suspend {
		logger.Info("Schedule is suspended, skipping execution", "schedule", schedule.Name)
		return ctrl.Result{}, nil
	}

	// 2. List all ChaosExperiments to find active ones
	expList := &v1alpha1.ChaosExperimentList{}
	err = r.List(ctx, expList, client.InNamespace(req.Namespace))
	if err != nil {
		return ctrl.Result{}, err
	}

	var activeExps []v1alpha1.ChaosExperiment
	var activeRefs []corev1.ObjectReference

	for _, exp := range expList.Items {
		// Check if owned by this schedule
		isOwned := false
		for _, ref := range exp.OwnerReferences {
			if ref.UID == schedule.UID {
				isOwned = true
				break
			}
		}
		if !isOwned {
			continue
		}

		// Filter active/running experiments
		phase := exp.Status.Phase
		if phase != v1alpha1.PhaseCompleted && phase != v1alpha1.PhaseFailed {
			activeExps = append(activeExps, exp)
			activeRefs = append(activeRefs, corev1.ObjectReference{
				Kind:            "ChaosExperiment",
				Namespace:       exp.Namespace,
				Name:            exp.Name,
				UID:             exp.UID,
				APIVersion:      exp.APIVersion,
				ResourceVersion: exp.ResourceVersion,
			})
		}
	}

	// Update status active list if changed
	schedule.Status.Active = activeRefs

	// 3. Determine if trigger is needed
	now := time.Now()
	checkTime := schedule.CreationTimestamp.Time
	if schedule.Status.LastScheduledTime != nil {
		checkTime = schedule.Status.LastScheduledTime.Time
	}

	nextTrigger := cronSched.NextTriggerTime(checkTime)
	if nextTrigger.IsZero() {
		logger.Info("No matching schedule triggers in the next year")
		return ctrl.Result{}, nil
	}

	// If next schedule time is in the past, trigger it!
	if nextTrigger.Before(now) || nextTrigger.Equal(now) {
		// Apply ConcurrencyPolicy
		policy := schedule.Spec.ConcurrencyPolicy
		if policy == "" {
			policy = "Allow"
		}

		if len(activeExps) > 0 {
			if policy == "Forbid" {
				logger.Info("ConcurrencyPolicy Forbid, skipping scheduled run", "schedule", schedule.Name)
				r.Recorder.Event(schedule, corev1.EventTypeWarning, "ScheduleBlocked", "ConcurrencyPolicy Forbid prevents execution of schedule due to running experiment.")
				// Advance last scheduled time so we don't try to run this trigger again
				t := metav1.NewTime(nextTrigger)
				schedule.Status.LastScheduledTime = &t
				if err := r.Status().Update(ctx, schedule); err != nil {
					return ctrl.Result{}, err
				}
				return ctrl.Result{Requeue: true}, nil
			}

			if policy == "Replace" {
				logger.Info("ConcurrencyPolicy Replace, terminating active experiments", "schedule", schedule.Name)
				r.Recorder.Event(schedule, corev1.EventTypeNormal, "ScheduleReplacing", "Replacing active running chaos experiments")
				for _, exp := range activeExps {
					err := r.Delete(ctx, &exp)
					if err != nil && !apierrors.IsNotFound(err) {
						return ctrl.Result{}, err
					}
				}
				// Requeue to let deletions complete
				return ctrl.Result{RequeueAfter: 2 * time.Second}, nil
			}
		}

		// Resolve experiment spec
		var spec v1alpha1.ChaosExperimentSpec
		if schedule.Spec.TemplateRef != "" {
			templateName := schedule.Spec.TemplateRef
			template := &v1alpha1.ChaosTemplate{}
			err := r.Get(ctx, client.ObjectKey{Namespace: req.Namespace, Name: templateName}, template)
			if err != nil {
				msg := fmt.Sprintf("Failed to fetch referenced template %q: %v", templateName, err)
				r.Recorder.Event(schedule, corev1.EventTypeWarning, "TemplateNotFound", msg)
				return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
			}
			spec = template.Spec.ExperimentSpec
		} else if schedule.Spec.ExperimentSpec != nil {
			spec = *schedule.Spec.ExperimentSpec
		} else {
			r.Recorder.Event(schedule, corev1.EventTypeWarning, "InvalidScheduleSpec", "Either TemplateRef or ExperimentSpec must be defined")
			return ctrl.Result{}, nil
		}

		// Spawn new experiment
		expName := fmt.Sprintf("%s-%d", schedule.Name, nextTrigger.Unix())
		newExp := &v1alpha1.ChaosExperiment{
			ObjectMeta: metav1.ObjectMeta{
				Name:      expName,
				Namespace: req.Namespace,
			},
			Spec: spec,
		}

		// Set controller reference
		if err := controllerutil.SetControllerReference(schedule, newExp, r.Scheme); err != nil {
			return ctrl.Result{}, err
		}

		logger.Info("Spawning new chaos experiment", "schedule", schedule.Name, "experiment", expName)
		err = r.Create(ctx, newExp)
		if err != nil && !apierrors.IsAlreadyExists(err) {
			return ctrl.Result{}, err
		}

		r.Recorder.Eventf(schedule, corev1.EventTypeNormal, "ExperimentTriggered", "Successfully triggered ChaosExperiment %s", expName)

		t := metav1.NewTime(nextTrigger)
		schedule.Status.LastScheduledTime = &t
		if err := r.Status().Update(ctx, schedule); err != nil {
			return ctrl.Result{}, err
		}

		// Recalculate next trigger for requeue
		nextTrigger = cronSched.NextTriggerTime(nextTrigger)
	}

	// Requeue at the next trigger time
	durationToNext := nextTrigger.Sub(now)
	if durationToNext < time.Second {
		durationToNext = time.Second // minimum wait 1 second
	}

	logger.Info("Requeuing schedule reconciliation", "schedule", schedule.Name, "after", durationToNext)
	return ctrl.Result{RequeueAfter: durationToNext}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *ChaosScheduleReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.ChaosSchedule{}).
		Owns(&v1alpha1.ChaosExperiment{}).
		Complete(r)
}
