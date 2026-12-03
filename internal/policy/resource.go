package policy

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/profile"
)

// ResourcePolicy calcule le quota du profil et valide que le profil existe.
type ResourcePolicy struct{}

// QuotaFor retourne le ResourceQuotaSpec du profil (cpu, mémoire, storage).
func (ResourcePolicy) QuotaFor(p *profile.Profile) corev1.ResourceQuotaSpec {
	return corev1.ResourceQuotaSpec{
		Hard: corev1.ResourceList{
			corev1.ResourceRequestsCPU:     p.CPU.DeepCopy(),
			corev1.ResourceRequestsMemory:  p.Memory.DeepCopy(),
			corev1.ResourceRequestsStorage: p.StorageMax.DeepCopy(),
		},
	}
}

func (ResourcePolicy) Validate(_ context.Context, tenant *platformv1.Tenant) error {
	if _, ok := profile.Get(tenant.Spec.Size); !ok {
		return fmt.Errorf("no profile for size %q", tenant.Spec.Size)
	}
	return nil
}
