package policy

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/api/resource"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
)

// StoragePolicy vérifie que le stockage respective le profil.
type StoragePolicy struct {
	MaxStorageForProfile map[string]string
}

func (p StoragePolicy) Validate(ctx context.Context, tenant *platformv1.Tenant) error {
	maxStr, ok := p.MaxStorageForProfile[tenant.Spec.Size]
	if !ok {
		return fmt.Errorf("no storage limit for profile %q", tenant.Spec.Size)
	}
	max := resource.MustParse(maxStr)
	req := resource.MustParse(tenant.Spec.Storage.Size)
	if req.Cmp(max) > 0 {
		return fmt.Errorf("storage exceeds limit for profile %s: %s > %s",
			tenant.Spec.Size, req.String(), max.String())
	}
	return nil
}
