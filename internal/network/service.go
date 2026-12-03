// Package network applique l'isolation réseau des tenants.
package network

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/profile"
)

// Service applique les NetworkPolicies des tenants.
type Service struct {
	client client.Client
}

// NewService construit le service avec le client injecté.
func NewService(c client.Client) *Service {
	return &Service{client: c}
}

// EnsureNetworkPolicy applique l'isolation du tenant.
// L'isolation demandée par le tenant fait foi ; à défaut, le profil fournit la valeur par défaut.
// strict → crée la policy ; open → ne crée rien.
func (s *Service) EnsureNetworkPolicy(
	ctx context.Context,
	tenant *platformv1.Tenant,
	prof *profile.Profile,
	ns string,
) (created bool, err error) {
	logger := log.FromContext(ctx)

	isolation := tenant.Spec.Network.Isolation
	if isolation == "" {
		isolation = prof.Isolation
	}
	if isolation != "strict" {
		logger.Info("Isolation is open, no NetworkPolicy", "tenant", tenant.Name)
		return false, nil
	}

	udp := corev1.ProtocolUDP
	dnsPort := intstr.FromInt32(53)

	pol := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tenant-isolation",
			Namespace: ns,
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{}, // vide : tout le namespace
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress,
				networkingv1.PolicyTypeEgress,
			},
			Ingress: []networkingv1.NetworkPolicyIngressRule{},
			Egress: []networkingv1.NetworkPolicyEgressRule{
				{
					To: []networkingv1.NetworkPolicyPeer{
						{
							NamespaceSelector: &metav1.LabelSelector{
								MatchLabels: map[string]string{
									"kubernetes.io/metadata.name": "kube-system",
								},
							},
						},
					},
					Ports: []networkingv1.NetworkPolicyPort{
						{
							Protocol: &udp,
							Port:     &dnsPort,
						},
					},
				},
			},
		},
	}

	// Get → Create with Ensure pattern
	err = s.client.Get(ctx, client.ObjectKeyFromObject(pol), &networkingv1.NetworkPolicy{})
	if err == nil {
		logger.Info("NetworkPolicy already exists", "namespace", ns)
		return false, nil
	}
	if !apierrors.IsNotFound(err) {
		return false, err
	}

	if err := s.client.Create(ctx, pol); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return false, nil
		}
		return false, fmt.Errorf("failed to create NetworkPolicy: %w", err)
	}
	logger.Info("Ensured NetworkPolicy", "namespace", ns)
	return true, nil
}

// Provision est la façade utilisée par le ProvisioningEngine autour d'EnsureNetworkPolicy
// (la NetworkPolicy vit dans le namespace du tenant).
func (s *Service) Provision(ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile) error {
	_, err := s.EnsureNetworkPolicy(ctx, tenant, prof, tenant.Name)
	return err
}
