// Package policy applique les règles de gouvernance de la plateforme.
package policy

import (
	"context"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
)

// Policy est une règle métier évaluée avant provisioning.
type Policy interface {
	Validate(ctx context.Context, tenant *platformv1.Tenant) error
}

// Config transporte les plafonds par profil, dérivés de internal/profile (cf. ConfigFromProfiles).
type Config struct {
	MaxStorageForProfile map[string]string
}

// PolicyEngine enchaîne les politiques avec short-circuit.
type PolicyEngine struct {
	policies []Policy
}

// NewPolicyEngine assemble les policies à partir d'une config.
func NewPolicyEngine(cfg Config) *PolicyEngine {
	return &PolicyEngine{
		policies: []Policy{
			StoragePolicy(cfg),
			NetworkPolicy{},
			ResourcePolicy{},
			CostPolicy{},
		},
	}
}

func (e *PolicyEngine) Validate(ctx context.Context, tenant *platformv1.Tenant) error {
	for _, p := range e.policies {
		if err := p.Validate(ctx, tenant); err != nil {
			return err
		}
	}
	return nil
}

// SizeLarge est le profil le plus coûteux.
const SizeLarge = "large"
