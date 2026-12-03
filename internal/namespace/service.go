// Package namespace provisionne le Namespace et le ResourceQuota des tenants.
package namespace

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/policy"
	"platform.capgemini.com/tenant-operator/internal/profile"
)

// Service provisionne le Namespace du tenant et son ResourceQuota.
type Service struct {
	client    client.Client
	scheme    *runtime.Scheme
	resources policy.ResourcePolicy
}

// NewService construit le service avec le client, le scheme (owner references) et la policy de quota.
func NewService(c client.Client, scheme *runtime.Scheme, resources policy.ResourcePolicy) *Service {
	return &Service{client: c, scheme: scheme, resources: resources}
}

// Provision est la façade utilisée par le ProvisioningEngine : Namespace puis ResourceQuota.
func (s *Service) Provision(ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile) error {
	if _, err := s.ensureNamespace(ctx, tenant, prof); err != nil {
		return fmt.Errorf("failed to ensure namespace: %w", err)
	}
	if _, err := s.ensureQuota(ctx, tenant, prof); err != nil {
		return fmt.Errorf("failed to ensure quota: %w", err)
	}
	return nil
}

// SecurityBaselineLabel marque les namespaces dont le profil exige la baseline de sécurité.
// L'intention est portée par le profil ; le détail (SA, automount token, etc.) relève du thème J8.
const SecurityBaselineLabel = "platform.capgemini.com/security-baseline"

func (s *Service) ensureNamespace(
	ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile,
) (bool, error) {
	log := logf.FromContext(ctx)
	log.Info("Ensuring namespace and resource quota for tenant", "name", tenant.Name)

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: tenant.Name,
		},
	}

	if prof.Secure {
		log.Info("Profile is secure, applying security baseline", "tenant", tenant.Name, "profile", prof.Name)
		ns.Labels = map[string]string{SecurityBaselineLabel: "true"}
	}

	// TODO: Reconcile Error
	if err := ctrl.SetControllerReference(tenant, ns, s.scheme); err != nil {
		return false, err
	}

	err := s.client.Get(ctx, client.ObjectKeyFromObject(ns), ns)
	if err == nil {
		log.Info("Namespace already exists", "namespace", ns.Name)
		return false, nil
	}
	if !k8serrors.IsNotFound(err) {
		return false, err
	}

	if err := s.client.Create(ctx, ns); err != nil {
		if k8serrors.IsAlreadyExists(err) {
			log.Info("Namespace created concurrently", "namespace", ns.Name)
			return false, nil
		}
		return false, err
	}

	log.Info("Ensured namespace", "namespace", ns.Name)
	return true, nil
}

func (s *Service) ensureQuota(
	ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile,
) (bool, error) {
	log := logf.FromContext(ctx)

	log.Info("Ensuring resource quota for tenant", "name", tenant.Name)
	quota := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tenant-quota",
			Namespace: tenant.Name,
		},
		Spec: s.resources.QuotaFor(prof),
	}

	// TODO: Reconcile Error
	if err := ctrl.SetControllerReference(tenant, quota, s.scheme); err != nil {
		return false, err
	}

	existing := &corev1.ResourceQuota{}
	err := s.client.Get(ctx, client.ObjectKeyFromObject(quota), existing)
	if err == nil {
		// Drift / bascule de profil : on met à jour l'objet déjà présent, on ne le recrée pas.
		if apiequality.Semantic.DeepEqual(existing.Spec.Hard, quota.Spec.Hard) {
			log.Info("Resource quota already up to date", "namespace", quota.Namespace)
			return false, nil
		}
		existing.Spec.Hard = quota.Spec.Hard
		if err := s.client.Update(ctx, existing); err != nil {
			return false, fmt.Errorf("update resource quota: %w", err)
		}
		log.Info("Updated resource quota", "namespace", quota.Namespace, "profile", prof.Name)
		return true, nil
	}
	if !k8serrors.IsNotFound(err) {
		return false, err
	}

	if err := s.client.Create(ctx, quota); err != nil {
		if k8serrors.IsAlreadyExists(err) {
			log.Info("Resource quota created concurrently", "namespace", quota.Namespace)
			return false, nil
		}
		return false, err
	}

	log.Info("Ensured resource quota", "namespace", quota.Namespace)
	return true, nil
}
