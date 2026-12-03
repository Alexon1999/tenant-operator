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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/metrics"
	"platform.capgemini.com/tenant-operator/internal/network"
	"platform.capgemini.com/tenant-operator/internal/policy"
	"platform.capgemini.com/tenant-operator/internal/storage"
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
	Policy   policy.PolicyEngine
	// ResourcePolicy fournit le ResourceQuotaSpec du profil (size) du tenant.
	ResourcePolicy policy.ResourcePolicy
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

	if err := r.Policy.Validate(ctx, tenant); err != nil {
		r.Recorder.Eventf(tenant, nil, corev1.EventTypeWarning, "PolicyViolation", "Validate", "%s", err.Error())
		tenant.Status.Phase = "Failed"
		tenant.Status.Ready = false
		tenant.Status.Message = err.Error()
		if uerr := r.Status().Update(ctx, tenant); uerr != nil {
			return ctrl.Result{}, fmt.Errorf("failed to update failed status: %w", uerr)
		}
		return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
	}

	if err := r.step(ctx, "EnsureNamespace", func(ctx context.Context) error {
		_, err := r.ensureNamespace(ctx, tenant)
		return err
	}); err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to ensure namespace :%w", err)
	}
	if err := r.step(ctx, "EnsureResourceQuota", func(ctx context.Context) error {
		_, err := r.ensureQuota(ctx, tenant)
		return err
	}); err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to ensure quota :%w", err)
	}

	// ensure Network
	networkSvc := network.NewService(r.Client)
	if err := r.step(ctx, "EnsureNetworkPolicy", func(ctx context.Context) error {
		_, err := networkSvc.EnsureNetworkPolicy(ctx, tenant, tenant.Name)
		return err
	}); err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to ensure NetworkPolicy: %w", err)
	}

	// ensure storage
	storageSvc := storage.NewService(r.Client)
	// dans Reconcile, après ensureQuota :
	var bound bool
	if err := r.step(ctx, "EnsurePVC", func(ctx context.Context) (err error) {
		_, bound, err = storageSvc.EnsurePVC(ctx, tenant, "tenant-storage")
		return err
	}); err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to ensure PVC: %w", err)
	}

	if !bound {
		tenant.Status.Phase = "Provisioning"
		tenant.Status.Ready = false
		tenant.Status.Message = "Waiting for PVC binding"
		if err := r.Status().Update(ctx, tenant); err != nil {
			return ctrl.Result{}, fmt.Errorf("failed to update tenant status: %w", err)
		}
		return ctrl.Result{RequeueAfter: time.Second * 5}, nil
	}

	tenant.Status.Phase = "Ready"
	tenant.Status.Ready = true
	tenant.Status.Message = "Tenant provisioned"
	if err := r.Status().Update(ctx, tenant); err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to update tenant status: %w", err)
	}

	log.Info("Tenant provisioned", "name", tenant.Name)
	return ctrl.Result{}, nil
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

func (r *TenantReconciler) ensureNamespace(ctx context.Context, tenant *platformv1.Tenant) (bool, error) {
	log := logf.FromContext(ctx)
	log.Info("Ensuring namespace and resource quota for tenant", "name", tenant.Name)

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: tenant.Name,
		},
	}

	// TODO: Reconcile Error
	if err := ctrl.SetControllerReference(tenant, ns, r.Scheme); err != nil {
		return false, err
	}

	err := r.Get(ctx, client.ObjectKeyFromObject(ns), ns)
	if err == nil {
		log.Info("Namespace already exists", "namespace", ns.Name)
		return false, nil
	}
	if !k8serrors.IsNotFound(err) {
		return false, err
	}

	if err := r.Create(ctx, ns); err != nil {
		if k8serrors.IsAlreadyExists(err) {
			log.Info("Namespace created concurrently", "namespace", ns.Name)
			return false, nil
		}
		return false, err
	}

	log.Info("Ensured namespace", "namespace", ns.Name)
	return true, nil
}

func (r *TenantReconciler) ensureQuota(ctx context.Context, tenant *platformv1.Tenant) (bool, error) {
	log := logf.FromContext(ctx)

	log.Info("Ensuring resource quota for tenant", "name", tenant.Name)
	quotaSpec, err := r.ResourcePolicy.QuotaFor(tenant)
	if err != nil {
		return false, fmt.Errorf("quota for tenant: %w", err)
	}
	quota := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tenant-quota",
			Namespace: tenant.Name,
		},
		Spec: quotaSpec,
	}

	// TODO: Reconcile Error
	if err := ctrl.SetControllerReference(tenant, quota, r.Scheme); err != nil {
		return false, err
	}

	err = r.Get(ctx, client.ObjectKeyFromObject(quota), quota)
	if err == nil {
		log.Info("Resource quota already exists", "namespace", quota.Namespace)
		return false, nil
	}
	if !k8serrors.IsNotFound(err) {
		return false, err
	}

	if err := r.Create(ctx, quota); err != nil {
		if k8serrors.IsAlreadyExists(err) {
			log.Info("Resource quota created concurrently", "namespace", quota.Namespace)
			return false, nil
		}
		return false, err
	}

	log.Info("Ensured resource quota", "namespace", quota.Namespace)
	return true, nil
}
