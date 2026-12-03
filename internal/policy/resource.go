package policy

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
)

// ResourcePolicy calcule le quota du profil et valide la demande.
type ResourcePolicy struct {
	Profiles map[string]ResourceProfile
}

// QuotaFor retourne le ResourceQuotaSpec du profil du tenant.
func (p ResourcePolicy) QuotaFor(tenant *platformv1.Tenant) (corev1.ResourceQuotaSpec, error) {
	profile, ok := p.Profiles[tenant.Spec.Size]
	if !ok {
		return corev1.ResourceQuotaSpec{}, fmt.Errorf("no profile for size %q", tenant.Spec.Size)
	}
	return corev1.ResourceQuotaSpec{
		Hard: corev1.ResourceList{
			corev1.ResourceRequestsCPU:     resource.MustParse(profile.CPU),
			corev1.ResourceRequestsMemory:  resource.MustParse(profile.Memory),
			corev1.ResourceRequestsStorage: resource.MustParse(profile.MaxStorage),
		},
	}, nil
}

func (p ResourcePolicy) Validate(ctx context.Context, tenant *platformv1.Tenant) error {
	_, err := p.QuotaFor(tenant)
	return err
}
