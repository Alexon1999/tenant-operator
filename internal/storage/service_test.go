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

	pvc, bound, err := svc.EnsurePVC(context.Background(), tenant, "tenant-storage")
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

	if _, _, err := svc.EnsurePVC(context.Background(), tenant, "tenant-storage"); err != nil {
		t.Fatalf("first EnsurePVC() error = %v", err)
	}
	if _, _, err := svc.EnsurePVC(context.Background(), tenant, "tenant-storage"); err != nil {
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
