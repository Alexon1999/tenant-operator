// Package metrics expose les métriques métier de l'operator.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

var (
	// TenantReconciliations total par tenant.
	TenantReconciliations = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "tenant_reconciliation_total",
			Help: "Total tenant reconciliations",
		},
		[]string{"tenant"},
	)

	// TenantReconciliationErrors échecs de réconciliation par tenant.
	TenantReconciliationErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "tenant_reconciliation_errors_total",
			Help: "Total tenant reconciliation errors",
		},
		[]string{"tenant"},
	)

	// TenantProvisioningDuration distribution des durées de provisioning.
	TenantProvisioningDuration = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "tenant_provisioning_duration_seconds",
			Help:    "Provisioning duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
	)
)

func init() {
	// Registre de controller-runtime : exposé par l'endpoint /metrics du manager.
	ctrlmetrics.Registry.MustRegister(
		TenantReconciliations,
		TenantReconciliationErrors,
		TenantProvisioningDuration,
	)
}
