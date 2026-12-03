/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/metrics"
	"platform.capgemini.com/tenant-operator/internal/platform"
	"platform.capgemini.com/tenant-operator/internal/profile"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// TenantReconciler reconciles a Tenant object
type TenantReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// Tracer est injecté depuis main.go ; si nil, on utilise le provider global (no-op par défaut).
	Tracer   trace.Tracer
	Recorder events.EventRecorder // k8s.io/client-go/tools/events
	// Engine orchestre policy, network et storage et calcule le status du Tenant.
	Engine *platform.ProvisioningEngine
}

func (r *TenantReconciler) tracer() trace.Tracer {
	if r.Tracer != nil {
		return r.Tracer
	}
	return otel.Tracer("tenant-operator")
}

// step exécute fn dans un span enfant nommé name, y enregistre l'erreur éventuelle, puis le termine.
func (r *TenantReconciler) step(ctx context.Context, name string, fn func(ctx context.Context) error) error {
	ctx, span := r.tracer().Start(ctx, name)
	defer span.End()
	if err := fn(ctx); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}

// +kubebuilder:rbac:groups=platform.capgemini.com,resources=tenants,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=platform.capgemini.com,resources=tenants/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=platform.capgemini.com,resources=tenants/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=resourcequotas,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the Tenant object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.25.0/pkg/reconcile
func (r *TenantReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	ctx, span := r.tracer().Start(ctx, "reconcile.tenant")
	span.SetAttributes(attribute.String("tenant", req.Name))
	defer span.End()

	metrics.TenantReconciliations.WithLabelValues(req.Name).Inc()
	start := time.Now()
	defer func() {
		metrics.TenantProvisioningDuration.Observe(time.Since(start).Seconds())
	}()

	res, err := r.reconcile(ctx, req)
	if err != nil {
		metrics.TenantReconciliationErrors.WithLabelValues(req.Name).Inc()
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return res, err
}

func (r *TenantReconciler) reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling tenant", "name", req.Name)

	// TODO(user): your logic here
	// Récupérer le Tenant, créer le Namespace/Quota (J3 après-midi)

	tenant := &platformv1.Tenant{}
	if err := r.step(ctx, "GetTenant", func(ctx context.Context) error {
		return r.Get(ctx, req.NamespacedName, tenant)
	}); err != nil {
		if k8serrors.IsNotFound(err) {
			log.Info("Tenant resource not found. Ignoring since object must be deleted.")
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, fmt.Errorf("failed to get tenant: %w", err)
	}

	// Un seul profil résolu en tête, propagé ensuite à tous les services.
	prof, ok := profile.Get(tenant.Spec.Size)
	if !ok {
		if err := r.recordFailure(ctx, tenant, "UnknownProfile", fmt.Sprintf("unknown profile %q", tenant.Spec.Size)); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: failedRequeue}, nil
	}

	// Policy, namespace, quota, network et storage : orchestrés par le moteur (la policy y vit désormais).
	res, err := r.Engine.Provision(ctx, tenant, prof)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to provision tenant: %w", err)
	}

	switch res.Phase {
	case platform.PhaseFailed:
		err = r.recordFailure(ctx, tenant, "PolicyViolation", res.Message)
	case platform.PhaseReady:
		err = r.setReady(ctx, tenant)
	default: // Provisioning : en attente d'une ressource (ex. PVC non Bound)
		res.ApplyTo(tenant)
		err = r.updateStatus(ctx, tenant)
	}
	if err != nil {
		return ctrl.Result{}, err
	}

	log.Info("Tenant reconciled", "name", tenant.Name, "phase", tenant.Status.Phase)
	return ctrl.Result{RequeueAfter: res.RequeueAfter}, nil
}

const failedRequeue = 30 * time.Second

// recordFailure passe le Tenant en Failed (Phase, Ready=false, Message), émet un event Warning et persiste le status.
func (r *TenantReconciler) recordFailure(ctx context.Context, tenant *platformv1.Tenant, reason, msg string) error {
	r.Recorder.Eventf(tenant, nil, corev1.EventTypeWarning, reason, "Reconcile", "%s", msg)
	tenant.Status.Phase = platform.PhaseFailed
	tenant.Status.Ready = false
	tenant.Status.Message = msg
	return r.updateStatus(ctx, tenant)
}

// setReady passe le Tenant en Ready (Phase=Ready, Ready=true) et persiste le status.
func (r *TenantReconciler) setReady(ctx context.Context, tenant *platformv1.Tenant) error {
	tenant.Status.Phase = platform.PhaseReady
	tenant.Status.Ready = true
	tenant.Status.Message = "Tenant provisioned"
	return r.updateStatus(ctx, tenant)
}

func (r *TenantReconciler) updateStatus(ctx context.Context, tenant *platformv1.Tenant) error {
	if err := r.Status().Update(ctx, tenant); err != nil {
		return fmt.Errorf("failed to update tenant status: %w", err)
	}
	return nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *TenantReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.Recorder = mgr.GetEventRecorder("tenant-controller")
	return ctrl.NewControllerManagedBy(mgr).
		// Uncomment the following line adding a pointer to an instance of the controlled resource as an argument
		For(&platformv1.Tenant{}).
		Owns(&corev1.Namespace{}).
		Owns(&corev1.ResourceQuota{}).
		Owns(&networkingv1.NetworkPolicy{}).
		Complete(r)
}
