package policy

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
)

func tenant(size, storage, isolation string) *platformv1.Tenant {
	t := &platformv1.Tenant{}
	t.Name = "acme"
	t.Spec.Size = size
	t.Spec.Storage.Size = storage
	t.Spec.Network.Isolation = isolation
	return t
}

func TestStoragePolicy(t *testing.T) {
	p := StoragePolicy{MaxStorageForProfile: DefaultConfig().MaxStorageForProfile}
	tests := []struct {
		name    string
		tenant  *platformv1.Tenant
		wantErr bool
	}{
		{"small + 100Gi accepté", tenant("small", "100Gi", "strict"), false},
		{"small + 1Ti refusé", tenant("small", "1Ti", "strict"), true},
		{"profil inconnu refusé", tenant("huge", "10Gi", "strict"), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := p.Validate(context.Background(), tc.tenant)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestNetworkPolicy(t *testing.T) {
	tests := []struct {
		name    string
		tenant  *platformv1.Tenant
		wantErr bool
	}{
		{"strict/large OK", tenant("large", "10Gi", "strict"), false},
		{"open/medium OK", tenant("medium", "10Gi", "open"), false},
		{"open/large REJECT", tenant("large", "10Gi", "open"), true},
		{"bogus REJECT", tenant("small", "10Gi", "bogus"), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := NetworkPolicy{}.Validate(context.Background(), tc.tenant)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestResourcePolicy_QuotaFor(t *testing.T) {
	p := ResourcePolicy{Profiles: map[string]ResourceProfile{
		"medium": {CPU: "8", Memory: "32Gi", MaxStorage: "500Gi"},
	}}

	t.Run("medium → cpu 8, mem 32Gi", func(t *testing.T) {
		spec, err := p.QuotaFor(tenant("medium", "10Gi", "strict"))
		if err != nil {
			t.Fatal(err)
		}
		checks := map[corev1.ResourceName]string{
			corev1.ResourceRequestsCPU:     "8",
			corev1.ResourceRequestsMemory:  "32Gi",
			corev1.ResourceRequestsStorage: "500Gi",
		}
		for name, want := range checks {
			got := spec.Hard[name]
			if got.Cmp(resource.MustParse(want)) != 0 {
				t.Errorf("%s = %s, want %s", name, got.String(), want)
			}
		}
	})

	t.Run("profil inconnu → erreur", func(t *testing.T) {
		if _, err := p.QuotaFor(tenant("huge", "10Gi", "strict")); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestCostPolicy(t *testing.T) {
	withLabel := func(size, code string) *platformv1.Tenant {
		tn := tenant(size, "10Gi", "strict")
		if code != "" {
			tn.Labels = map[string]string{CostCodeLabel: code}
		}
		return tn
	}
	tests := []struct {
		name    string
		tenant  *platformv1.Tenant
		wantErr bool
	}{
		{"large sans cost-code REJECT", withLabel("large", ""), true},
		{"large avec cost-code vide REJECT", withLabel("large", "  "), true},
		{"large avec cost-code OK", withLabel("large", "CC-1234"), false},
		{"medium sans cost-code OK", withLabel("medium", ""), false},
		{"small sans cost-code OK", withLabel("small", ""), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := CostPolicy{}.Validate(context.Background(), tc.tenant)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestPolicyEngine_ShortCircuit(t *testing.T) {
	e := NewPolicyEngine(DefaultConfig())
	if err := e.Validate(context.Background(), tenant("medium", "100Gi", "strict")); err != nil {
		t.Fatalf("tenant valide refusé: %v", err)
	}
	if err := e.Validate(context.Background(), tenant("small", "300Gi", "strict")); err == nil {
		t.Fatal("small + 300Gi doit être refusé")
	}
	// CostPolicy est bien dans l'engine : large valide par ailleurs, mais sans cost-code.
	if err := e.Validate(context.Background(), tenant("large", "10Gi", "strict")); err == nil {
		t.Fatal("large sans cost-code doit être refusé par l'engine")
	}
}
