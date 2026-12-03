/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/namespace"
	"platform.capgemini.com/tenant-operator/internal/network"
	"platform.capgemini.com/tenant-operator/internal/platform"
	"platform.capgemini.com/tenant-operator/internal/policy"
	"platform.capgemini.com/tenant-operator/internal/storage"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	// +kubebuilder:scaffold:imports
)

// These tests use Ginkgo (BDD-style Go testing framework). Refer to
// http://onsi.github.io/ginkgo/ to learn more about Ginkgo.

var (
	ctx       context.Context
	cancel    context.CancelFunc
	testEnv   *envtest.Environment
	cfg       *rest.Config
	k8sClient client.Client
)

func TestControllers(t *testing.T) {
	RegisterFailHandler(Fail)

	RunSpecs(t, "Controller Suite")
}

var _ = BeforeSuite(func() {
	logf.SetLogger(zap.New(zap.WriteTo(GinkgoWriter), zap.UseDevMode(true)))

	ctx, cancel = context.WithCancel(context.TODO())

	var err error
	Expect(platformv1.AddToScheme(scheme.Scheme)).To(Succeed())
	// +kubebuilder:scaffold:scheme

	By("bootstrapping test environment")
	testEnv = &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing: false,
	}

	// Retrieve the first found binary directory to allow running tests from IDEs
	if getFirstFoundEnvTestBinaryDir() != "" {
		testEnv.BinaryAssetsDirectory = getFirstFoundEnvTestBinaryDir()
	}

	// cfg is defined in this file globally.
	cfg, err = testEnv.Start()
	Expect(err).NotTo(HaveOccurred())
	Expect(cfg).NotTo(BeNil())

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient).NotTo(BeNil())

	By("starting the controller manager")
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme:  scheme.Scheme,
		Metrics: metricsserver.Options{BindAddress: "0"},
	})
	Expect(err).NotTo(HaveOccurred())
	policyCfg := policy.ConfigFromProfiles()
	Expect((&TenantReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
		Engine: platform.NewProvisioningEngine(
			namespace.NewService(mgr.GetClient(), mgr.GetScheme(), policy.ResourcePolicy{}),
			storage.NewService(mgr.GetClient()), network.NewService(mgr.GetClient()),
			*policy.NewPolicyEngine(policyCfg)),
	}).SetupWithManager(mgr)).To(Succeed())
	go func() {
		defer GinkgoRecover()
		Expect(mgr.Start(ctx)).To(Succeed())
	}()
})

var _ = AfterSuite(func() {
	By("tearing down the test environment")
	cancel()
	err := testEnv.Stop()
	Expect(err).NotTo(HaveOccurred())
})

// getFirstFoundEnvTestBinaryDir locates the first binary in the specified path.
// ENVTEST-based tests depend on specific binaries, usually located in paths set by
// controller-runtime. When running tests directly (e.g., via an IDE) without using
// Makefile targets, the 'BinaryAssetsDirectory' must be explicitly configured.
//
// This function streamlines the process by finding the required binaries, similar to
// setting the 'KUBEBUILDER_ASSETS' environment variable. To ensure the binaries are
// properly set up, run 'make setup-envtest' beforehand.
func getFirstFoundEnvTestBinaryDir() string {
	basePath := filepath.Join("..", "..", "bin", "k8s")
	entries, err := os.ReadDir(basePath)
	if err != nil {
		logf.Log.Error(err, "Failed to read directory", "path", basePath)
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return filepath.Join(basePath, entry.Name())
		}
	}
	return ""
}

var _ = Describe("Reconciliation complète (envtest)", func() {
	It("provisionne Namespace, Quota, PVC et NetworkPolicy", func() {
		tenant := &platformv1.Tenant{}
		tenant_name := "team-integration"
		tenant.Name = tenant_name
		tenant.Spec.Size = testSizeMedium
		tenant_storage_size := testStorageSize
		tenant.Spec.Storage.Size = tenant_storage_size
		tenant.Spec.Network.Isolation = testIsolation
		Expect(k8sClient.Create(ctx, tenant)).To(Succeed())

		Eventually(func() bool {
			ns := &corev1.Namespace{}
			return k8sClient.Get(ctx, types.NamespacedName{Name: tenant_name}, ns) == nil
		}, 10*time.Second, 250*time.Millisecond).Should(BeTrue())

		Eventually(func() bool {
			pvc := &corev1.PersistentVolumeClaim{}
			return k8sClient.Get(ctx, types.NamespacedName{Name: testPVCName, Namespace: tenant_name}, pvc) == nil
		}, 10*time.Second, 250*time.Millisecond).Should(BeTrue())

		Eventually(func() bool {
			pol := &networkingv1.NetworkPolicy{}
			return k8sClient.Get(ctx, types.NamespacedName{Name: testPolicyName, Namespace: tenant_name}, pol) == nil
		}, 10*time.Second, 250*time.Millisecond).Should(BeTrue())
	})

	It("passe en Failed et ne crée pas de PVC quand le storage dépasse le profil", func() {
		tenant := &platformv1.Tenant{}
		tenant.Name = "team-too-big"
		tenant.Spec.Size = "small"
		tenant.Spec.Storage.Size = "300Gi"
		tenant.Spec.Network.Isolation = testIsolation
		Expect(k8sClient.Create(ctx, tenant)).To(Succeed())

		Eventually(func() string {
			got := &platformv1.Tenant{}
			if err := k8sClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, got); err != nil {
				return ""
			}
			return got.Status.Phase
		}, 10*time.Second, 250*time.Millisecond).Should(Equal("Failed"))

		Consistently(func() bool {
			pvc := &corev1.PersistentVolumeClaim{}
			return k8sClient.Get(ctx, types.NamespacedName{Name: testPVCName, Namespace: tenant.Name}, pvc) == nil
		}, 2*time.Second, 250*time.Millisecond).Should(BeFalse())
	})

	It("bascule medium → large : le quota est mis à jour en place (pas recréé)", func() {
		name := "team-switch"
		tenant := &platformv1.Tenant{}
		tenant.Name = name
		tenant.Spec.Size = testSizeMedium
		tenant.Spec.Storage.Size = "500Gi"
		tenant.Spec.Network.Isolation = testIsolation
		Expect(k8sClient.Create(ctx, tenant)).To(Succeed())

		quotaKey := types.NamespacedName{Name: "tenant-quota", Namespace: name}
		hard := func(res corev1.ResourceName) func() string {
			return func() string {
				q := &corev1.ResourceQuota{}
				if err := k8sClient.Get(ctx, quotaKey, q); err != nil {
					return ""
				}
				v := q.Spec.Hard[res]
				return v.String()
			}
		}

		By("medium : quota cpu 8 / mem 32Gi / storage 500Gi, PVC 500Gi, NetworkPolicy strict")
		Eventually(hard(corev1.ResourceRequestsCPU), 10*time.Second, 250*time.Millisecond).Should(Equal("8"))
		Expect(hard(corev1.ResourceRequestsMemory)()).To(Equal("32Gi"))
		Expect(hard(corev1.ResourceRequestsStorage)()).To(Equal("500Gi"))
		Eventually(func() string {
			pvc := &corev1.PersistentVolumeClaim{}
			if err := k8sClient.Get(ctx, types.NamespacedName{Name: testPVCName, Namespace: name}, pvc); err != nil {
				return ""
			}
			return pvc.Spec.Resources.Requests.Storage().String()
		}, 10*time.Second, 250*time.Millisecond).Should(Equal("500Gi"))
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Name: testPolicyName, Namespace: name},
				&networkingv1.NetworkPolicy{})
		}, 10*time.Second, 250*time.Millisecond).Should(Succeed())

		before := &corev1.ResourceQuota{}
		Expect(k8sClient.Get(ctx, quotaKey, before)).To(Succeed())

		By("bascule en large (cost-code requis par la policy)")
		Eventually(func() error {
			t := &platformv1.Tenant{}
			if err := k8sClient.Get(ctx, types.NamespacedName{Name: name}, t); err != nil {
				return err
			}
			t.Spec.Size = "large"
			t.Labels = map[string]string{policy.CostCodeLabel: "CC-1234"}
			return k8sClient.Update(ctx, t)
		}, 10*time.Second, 250*time.Millisecond).Should(Succeed())

		Eventually(hard(corev1.ResourceRequestsCPU), 10*time.Second, 250*time.Millisecond).Should(Equal("32"))
		Expect(hard(corev1.ResourceRequestsMemory)()).To(Equal("128Gi"))
		Expect(hard(corev1.ResourceRequestsStorage)()).To(Equal("1Ti"))

		By("updater ≠ recréer : même objet (UID), un seul quota dans le namespace")
		after := &corev1.ResourceQuota{}
		Expect(k8sClient.Get(ctx, quotaKey, after)).To(Succeed())
		Expect(after.UID).To(Equal(before.UID))
		quotas := &corev1.ResourceQuotaList{}
		Expect(k8sClient.List(ctx, quotas, client.InNamespace(name))).To(Succeed())
		Expect(quotas.Items).To(HaveLen(1))

		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testPolicyName, Namespace: name},
			&networkingv1.NetworkPolicy{})).To(Succeed())
	})
})
