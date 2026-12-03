// Package platform assemble le moteur de provisioning de la plateforme.
package platform

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	policy "platform.capgemini.com/tenant-operator/internal/policy"
	"platform.capgemini.com/tenant-operator/internal/profile"
)

// Phases exposées dans Tenant.Status.Phase.
const (
	PhaseProvisioning = "Provisioning"
	PhaseReady        = "Ready"
	PhaseFailed       = "Failed"
)

// ErrPending signale qu'un service a appliqué sa ressource mais qu'elle n'est pas encore prête
// (ex. PVC non Bound). Ce n'est pas un échec : le moteur traduit l'erreur en phase Provisioning + requeue.
var ErrPending = errors.New("provisioning pending")

const (
	pendingRequeue = 5 * time.Second
	failedRequeue  = 30 * time.Second
)

type NamespaceService interface {
	Provision(ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile) error
}

type StorageService interface {
	Provision(ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile) error
}

type NetworkService interface {
	Provision(ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile) error
}

// Result est le statut calculé par le moteur ; le controller se contente de l'écrire sur le Tenant.
type Result struct {
	Phase        string
	Ready        bool
	Message      string
	RequeueAfter time.Duration
}

// ApplyTo reporte le résultat dans le status du Tenant (sans l'enregistrer).
func (r Result) ApplyTo(t *platformv1.Tenant) {
	t.Status.Phase = r.Phase
	t.Status.Ready = r.Ready
	t.Status.Message = r.Message
}

// ProvisioningEngine coordonne l'ordre de provisioning.
type ProvisioningEngine struct {
	Namespace NamespaceService
	Storage   StorageService
	Network   NetworkService
	// Policy est validée en tête de Provision ; elle reste accessible via engine.Policy.
	Policy policy.PolicyEngine
	// Tracer est optionnel ; à défaut, le provider global est utilisé.
	Tracer trace.Tracer
}

func NewProvisioningEngine(namespace NamespaceService, storage StorageService, network NetworkService, policyEngine policy.PolicyEngine) *ProvisioningEngine {
	return &ProvisioningEngine{Namespace: namespace, Storage: storage, Network: network, Policy: policyEngine}
}

// Provision valide la policy (violation => Result Failed, sans erreur), puis exécute Namespace/Quota,
// Network et Storage dans cet ordre, et retourne le statut résultant.
// Une erreur non nil est une erreur technique (le controller relance via backoff) ;
// un service « pas encore prêt » (ErrPending) donne Provisioning + requeue, sans erreur.
func (e *ProvisioningEngine) Provision(ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile) (Result, error) {
	if err := e.Policy.Validate(ctx, tenant); err != nil {
		return Result{Phase: PhaseFailed, Message: err.Error(), RequeueAfter: failedRequeue}, nil
	}

	steps := []struct {
		name string
		fn   func(context.Context, *platformv1.Tenant, *profile.Profile) error
	}{
		{"EnsureNamespace", e.Namespace.Provision},
		{"EnsureNetworkPolicy", e.Network.Provision},
		{"EnsurePVC", e.Storage.Provision},
	}

	var pending []error
	for _, s := range steps {
		err := e.step(ctx, s.name, func(ctx context.Context) error { return s.fn(ctx, tenant, prof) })
		switch {
		case err == nil:
		case errors.Is(err, ErrPending):
			pending = append(pending, err)
		default:
			return Result{}, fmt.Errorf("%s: %w", s.name, err)
		}
	}

	if len(pending) > 0 {
		return Result{
			Phase:        PhaseProvisioning,
			Message:      errors.Join(pending...).Error(),
			RequeueAfter: pendingRequeue,
		}, nil
	}
	return Result{Phase: PhaseReady, Ready: true, Message: "Tenant provisioned"}, nil
}

func (e *ProvisioningEngine) step(ctx context.Context, name string, fn func(context.Context) error) error {
	tr := e.Tracer
	if tr == nil {
		tr = otel.Tracer("tenant-operator")
	}
	ctx, span := tr.Start(ctx, name)
	defer span.End()
	err := fn(ctx)
	if err != nil && !errors.Is(err, ErrPending) {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return err
}
