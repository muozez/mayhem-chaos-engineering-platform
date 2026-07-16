package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

var (
	ActiveExperiments = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "mayhem_active_experiments",
			Help: "Number of active running chaos experiments",
		},
	)
	CompletedExperimentsTotal = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "mayhem_completed_experiments_total",
			Help: "Total number of completed chaos experiments",
		},
	)
	FailedExperimentsTotal = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "mayhem_failed_experiments_total",
			Help: "Total number of failed chaos experiments",
		},
	)
	RollbackTotal = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "mayhem_rollback_total",
			Help: "Total number of rollback executions",
		},
	)
	ExperimentDuration = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "mayhem_experiment_duration_seconds",
			Help:    "Duration of chaos experiments in seconds",
			Buckets: prometheus.DefBuckets,
		},
	)
	ActionExecutionTime = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "mayhem_action_execution_time_seconds",
			Help:    "Execution time of chaos actions in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"action_type"},
	)
)

func init() {
	crmetrics.Registry.MustRegister(
		ActiveExperiments,
		CompletedExperimentsTotal,
		FailedExperimentsTotal,
		RollbackTotal,
		ExperimentDuration,
		ActionExecutionTime,
	)
}
