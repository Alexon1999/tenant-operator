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

// ResourceProfile définit les limites d'un profil.
type ResourceProfile struct {
	CPU        string
	Memory     string
	MaxStorage string
}

// Config centralise le tableau des profils (une seule source de vérité).
type Config struct {
	MaxStorageForProfile map[string]string
	Profiles             map[string]ResourceProfile
}

// PolicyEngine enchaîne les politiques avec short-circuit.
type PolicyEngine struct {
	policies []Policy
}

// NewPolicyEngine assemble les policies à partir d'une config.
func NewPolicyEngine(cfg Config) *PolicyEngine {
	return &PolicyEngine{
		policies: []Policy{
			StoragePolicy{MaxStorageForProfile: cfg.MaxStorageForProfile},
			NetworkPolicy{},
			ResourcePolicy{Profiles: cfg.Profiles},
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

// DefaultProfiles est la source de vérité des profils par taille (small|medium|large).
func DefaultProfiles() map[string]ResourceProfile {
	return map[string]ResourceProfile{
		"small":   {CPU: "1", Memory: "4Gi", MaxStorage: "100Gi"},
		"medium":  {CPU: "2", Memory: "8Gi", MaxStorage: "500Gi"},
		SizeLarge: {CPU: "4", Memory: "16Gi", MaxStorage: "1Ti"},
	}
}

// DefaultConfig construit la Config complète (profils + plafonds de storage) à partir de DefaultProfiles.
func DefaultConfig() Config {
	profiles := DefaultProfiles()
	maxStorage := make(map[string]string, len(profiles))
	for size, p := range profiles {
		maxStorage[size] = p.MaxStorage
	}
	return Config{MaxStorageForProfile: maxStorage, Profiles: profiles}
}
