package policy

import (
	"context"
	"fmt"
	"slices"
	"strings"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
)

// CostCodeLabel est le label qui porte le cost-code d'un Tenant.
const CostCodeLabel = "platform.capgemini.com/cost-code"

// CostPolicy exige un cost-code (label CostCodeLabel) pour les profils coûteux.
type CostPolicy struct {
	// RequiredForSizes liste les tailles pour lesquelles le cost-code est obligatoire.
	// Si nil, seule la taille "large" l'exige.
	RequiredForSizes []string
}

func (p CostPolicy) required(size string) bool {
	sizes := p.RequiredForSizes
	if sizes == nil {
		sizes = []string{SizeLarge}
	}
	return slices.Contains(sizes, size)
}

func (p CostPolicy) Validate(_ context.Context, tenant *platformv1.Tenant) error {
	if !p.required(tenant.Spec.Size) {
		return nil
	}
	if strings.TrimSpace(tenant.Labels[CostCodeLabel]) == "" {
		return fmt.Errorf("label %q is required for profile %q", CostCodeLabel, tenant.Spec.Size)
	}
	return nil
}
