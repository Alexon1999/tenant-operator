package controller

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/namespace"
	"platform.capgemini.com/tenant-operator/internal/network"
	"platform.capgemini.com/tenant-operator/internal/platform"
	"platform.capgemini.com/tenant-operator/internal/policy"
	"platform.capgemini.com/tenant-operator/internal/storage"
)

const (
	testTenantName  = "team-a"
	testStorageSize = "100Gi"
	testIsolation   = "strict"
	testPVCName     = "tenant-storage"
	testSizeMedium  = "medium"
	testPolicyName  = "tenant-isolation"
)

func testScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = platformv1.AddToScheme(s)
	_ = corev1.AddToScheme(s)
	_ = networkingv1.AddToScheme(s)
	return s
}

func buildTenant() *platformv1.Tenant {
	tenant := &platformv1.Tenant{}
	tenant.Name = testTenantName
	tenant.Spec.Size = testSizeMedium
	tenant_storage_size := testStorageSize
	tenant.Spec.Storage.Size = tenant_storage_size
	tenant.Spec.Network.Isolation = testIsolation
	return tenant
}

func makeReconciler(c client.Client) *TenantReconciler {
	return &TenantReconciler{
		Client:   c,
		Scheme:   testScheme(),
		Recorder: events.NewFakeRecorder(10),
		Engine:   platform.NewProvisioningEngine(namespace.NewService(c, testScheme(), policy.ResourcePolicy{}), storage.NewService(c), network.NewService(c), *policy.NewPolicyEngine(policy.ConfigFromProfiles())),
	}
}

func TestReconcile_CreatesNamespace(t *testing.T) {
	c := fake.NewClientBuilder().
		WithScheme(testScheme()).
		WithStatusSubresource(&platformv1.Tenant{}).
		WithObjects(buildTenant()).
		Build()

	r := makeReconciler(c)
	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: testTenantName},
	})
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	ns := &corev1.Namespace{}
	if err := c.Get(context.Background(), types.NamespacedName{Name: testTenantName}, ns); err != nil {
		t.Fatalf("namespace not created: %v", err)
	}
	if len(ns.OwnerReferences) != 1 {
		t.Fatalf("ownerRefs = %d, want 1", len(ns.OwnerReferences))
	}
	if ref := ns.OwnerReferences[0]; ref.Kind != "Tenant" {
		t.Fatalf("ownerRef kind = %q, want Tenant", ref.Kind)
	}
}

func TestReconcile_CreatesPVC(t *testing.T) {
	c := fake.NewClientBuilder().
		WithScheme(testScheme()).
		WithStatusSubresource(&platformv1.Tenant{}).
		WithObjects(buildTenant()).
		Build()
	r := makeReconciler(c)

	if _, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: testTenantName},
	}); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	pvc := &corev1.PersistentVolumeClaim{}
	err := c.Get(context.Background(),
		types.NamespacedName{Name: testPVCName, Namespace: testTenantName}, pvc)
	if err != nil {
		t.Fatalf("pvc not created: %v", err)
	}
	if got := pvc.Spec.Resources.Requests.Storage().String(); got != testStorageSize {
		t.Fatalf("pvc size = %v, want 100Gi", got)
	}
}

func TestReconcile_CreatesNetworkPolicy(t *testing.T) {
	c := fake.NewClientBuilder().
		WithScheme(testScheme()).
		WithStatusSubresource(&platformv1.Tenant{}).
		WithObjects(buildTenant()).
		Build()
	r := makeReconciler(c)

	if _, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: testTenantName},
	}); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	pol := &networkingv1.NetworkPolicy{}
	err := c.Get(context.Background(),
		types.NamespacedName{Name: testPolicyName, Namespace: testTenantName}, pol)
	if err != nil {
		t.Fatalf("networkpolicy not created: %v", err)
	}
	// vérifier policyTypes contient Ingress et Egress
	if got := pol.Spec.PolicyTypes; len(got) != 2 || got[0] != networkingv1.PolicyTypeIngress || got[1] != networkingv1.PolicyTypeEgress {
		t.Fatalf("policyTypes = %v, want [Ingress Egress]", got)
	}
}

type failingClient struct {
	client.Client
}

func (f *failingClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	return errors.New("simulated API outage")
}

func TestReconcile_APIFailureReturnsError(t *testing.T) {
	base := fake.NewClientBuilder().
		WithScheme(testScheme()).
		WithStatusSubresource(&platformv1.Tenant{}).
		WithObjects(buildTenant()).
		Build()

	r := makeReconciler(&failingClient{base})
	_, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: testTenantName},
	})
	if err == nil {
		t.Fatal("Reconcile() = nil, want error (retry)")
	}
}
