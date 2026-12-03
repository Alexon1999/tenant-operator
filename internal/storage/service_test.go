package storage

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/profile"
)

const (
	testTenantName  = "team-a"
	testStorageSize = "100Gi"
)

// go test ./internal/storage/...
func TestService_EnsurePVC_CreatesWithSize(t *testing.T) {
	tenant := &platformv1.Tenant{}
	tenant.Name = testTenantName
	tenant.Spec.Storage.Size = testStorageSize

	svc := NewService(fake.NewClientBuilder().Build())

	pvc, bound, err := svc.EnsurePVC(context.Background(), tenant, testProfile(t, "medium"), "tenant-storage")
	if err != nil {
		t.Fatalf("EnsurePVC() error = %v", err)
	}
	if bound != false {
		t.Fatalf("bound = %v, want false (fake client)", bound)
	}
	if pvc != nil && pvc.Spec.Resources.Requests.Storage().String() != testStorageSize {
		t.Fatalf("storage request = %v, want 100Gi", pvc.Spec.Resources.Requests.Storage())
	}

	got := &corev1.PersistentVolumeClaim{}
	err = svc.client.Get(context.Background(),
		types.NamespacedName{Name: "tenant-storage", Namespace: testTenantName}, got)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if size := got.Spec.Resources.Requests.Storage().String(); size != testStorageSize {
		t.Fatalf("size = %v, want 100Gi", size)
	}
}

func TestService_EnsurePVC_DoesNotRecreate(t *testing.T) {
	tenant := &platformv1.Tenant{}
	tenant.Name = testTenantName
	tenant.Spec.Storage.Size = testStorageSize

	svc := NewService(fake.NewClientBuilder().Build())

	if _, _, err := svc.EnsurePVC(context.Background(), tenant, testProfile(t, "medium"), "tenant-storage"); err != nil {
		t.Fatalf("first EnsurePVC() error = %v", err)
	}
	if _, _, err := svc.EnsurePVC(context.Background(), tenant, testProfile(t, "medium"), "tenant-storage"); err != nil {
		t.Fatalf("second EnsurePVC() error = %v", err)
	}

	pvcs := &corev1.PersistentVolumeClaimList{}
	if err := svc.client.List(context.Background(), pvcs, client.InNamespace(testTenantName)); err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(pvcs.Items) != 1 {
		t.Fatalf("got %d pvcs, want exactly 1 (idempotence)", len(pvcs.Items))
	}
	if !apierrors.IsNotFound(nil) {
		_ = apierrors.IsNotFound // garde l'import utilisé si besoin
	}
}

func testProfile(t *testing.T, name string) *profile.Profile {
	t.Helper()
	p, ok := profile.Get(name)
	if !ok {
		t.Fatalf("profile %q not found", name)
	}
	return p
}

func TestService_EnsurePVC_CapsToProfileMax(t *testing.T) {
	tenant := &platformv1.Tenant{}
	tenant.Name = testTenantName
	tenant.Spec.Storage.Size = "1Ti" // > 500Gi (medium)

	svc := NewService(fake.NewClientBuilder().Build())
	if _, _, err := svc.EnsurePVC(context.Background(), tenant, testProfile(t, "medium"), "tenant-storage"); err != nil {
		t.Fatalf("EnsurePVC() error = %v", err)
	}
	got := &corev1.PersistentVolumeClaim{}
	if err := svc.client.Get(context.Background(),
		types.NamespacedName{Name: "tenant-storage", Namespace: testTenantName}, got); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if size := got.Spec.Resources.Requests.Storage().String(); size != "500Gi" {
		t.Fatalf("size = %v, want 500Gi (profile cap)", size)
	}
}

func TestService_EnsurePVC_ExpandsExistingInPlace(t *testing.T) {
	tenant := &platformv1.Tenant{}
	tenant.Name = testTenantName
	tenant.Spec.Storage.Size = "100Gi"
	svc := NewService(fake.NewClientBuilder().Build())
	ctx := context.Background()

	if _, _, err := svc.EnsurePVC(ctx, tenant, testProfile(t, "large"), "tenant-storage"); err != nil {
		t.Fatal(err)
	}
	tenant.Spec.Storage.Size = "200Gi"
	if _, _, err := svc.EnsurePVC(ctx, tenant, testProfile(t, "large"), "tenant-storage"); err != nil {
		t.Fatal(err)
	}
	pvcs := &corev1.PersistentVolumeClaimList{}
	if err := svc.client.List(ctx, pvcs, client.InNamespace(testTenantName)); err != nil {
		t.Fatal(err)
	}
	if len(pvcs.Items) != 1 || pvcs.Items[0].Spec.Resources.Requests.Storage().String() != "200Gi" {
		t.Fatalf("want 1 PVC at 200Gi, got %+v", pvcs.Items)
	}
}
