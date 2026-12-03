package policy

import (
	"context"
	"fmt"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
)

// NetworkPolicy vérifie le degré d'isolation demandé.
type NetworkPolicy struct{}

func (p NetworkPolicy) Validate(ctx context.Context, tenant *platformv1.Tenant) error {
	switch tenant.Spec.Network.Isolation {
	case "strict", "open":
	default:
		return fmt.Errorf("network.isolation %q not supported", tenant.Spec.Network.Isolation)
	}

	// Règle d'exemple : "open" interdit pour large.
	if tenant.Spec.Network.Isolation == "open" && tenant.Spec.Size == SizeLarge {
		return fmt.Errorf("isolation %q forbidden for profile %q", "open", SizeLarge)
	}

	return nil
}
