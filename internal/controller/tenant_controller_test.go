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
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ = Describe("Tenant Controller", func() {
	var reconciler *TenantReconciler

	BeforeEach(func() {
		reconciler = &TenantReconciler{
			Client: k8sClient,
			Scheme: k8sClient.Scheme(),
		}
	})

	Context("Quand le tenant n'existe pas", func() {
		It("retourne sans erreur et ne crée aucun namespace", func() {
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: "non-existent-tenant"}})
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Requeue).To(BeFalse())

			ns := &corev1.Namespace{}
			err = k8sClient.Get(ctx, types.NamespacedName{Name: "non-existent-tenant"}, ns)
			Expect(err).To(HaveOccurred())
			Expect(k8serrors.IsNotFound(err)).To(BeTrue())
		})
	})

	Context("Quand le namespace n'existe pas", func() {
		It("retourne sans erreur et crée le namespace", func() {
			tenant := &platformv1.Tenant{
				ObjectMeta: metav1.ObjectMeta{
					Name: "tenant-without-namespace",
				},
				Spec: platformv1.TenantSpec{
					Size:    "small",
					Storage: platformv1.StorageSpec{Size: "100Gi"},
					Network: platformv1.NetworkSpec{Isolation: "strict"},
				},
			}
			Expect(k8sClient.Create(ctx, tenant)).To(Succeed())

			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Requeue).To(BeFalse())

			ns := &corev1.Namespace{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, ns)).To(Succeed())
			Expect(metav1.IsControlledBy(ns, tenant)).To(BeTrue())

			quota := &corev1.ResourceQuota{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "tenant-quota", Namespace: tenant.Name}, quota)).To(Succeed())
			Expect(metav1.IsControlledBy(quota, tenant)).To(BeTrue())

			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, tenant)).To(Succeed())
			Expect(tenant.Status.Ready).To(BeTrue())
			Expect(tenant.Status.Phase).To(Equal("Ready"))
		})
	})

	Context("Quand le namespace existe déjà", func() {
		It("conserve le namespace et réconcilie le tenant", func() {
			tenant := &platformv1.Tenant{
				ObjectMeta: metav1.ObjectMeta{Name: "tenant-with-namespace"},
				Spec: platformv1.TenantSpec{
					Size:    "small",
					Storage: platformv1.StorageSpec{Size: "100Gi"},
					Network: platformv1.NetworkSpec{Isolation: "strict"},
				},
			}
			Expect(k8sClient.Create(ctx, tenant)).To(Succeed())

			ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: tenant.Name}}
			Expect(k8sClient.Create(ctx, ns)).To(Succeed())
			originalUID := ns.UID

			request := ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())

			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, ns)).To(Succeed())
			Expect(ns.UID).To(Equal(originalUID))
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "tenant-quota", Namespace: tenant.Name}, &corev1.ResourceQuota{})).To(Succeed())
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, tenant)).To(Succeed())
			Expect(tenant.Status.Ready).To(BeTrue())
		})
	})

	// client en erreur, reconcilie renvoie une erreur
	Context("Quand le client retourne une erreur", func() {
		It("retourne une erreur", func() {
			tenant := &platformv1.Tenant{
				ObjectMeta: metav1.ObjectMeta{Name: "tenant-client-error"},
				Spec: platformv1.TenantSpec{
					Size:    "small",
					Storage: platformv1.StorageSpec{Size: "100Gi"},
					Network: platformv1.NetworkSpec{Isolation: "strict"},
				},
			}
			Expect(k8sClient.Create(ctx, tenant)).To(Succeed())

			errorClient := &erroringClient{Client: k8sClient}
			reconciler.Client = errorClient

			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).To(HaveOccurred())
		})
	})

	// réconciliation réussie
	Context("Quand la réconciliation réussit", func() {
		It("met à jour le statut du tenant", func() {
			tenant := &platformv1.Tenant{
				ObjectMeta: metav1.ObjectMeta{Name: "tenant-success"},
				Spec: platformv1.TenantSpec{
					Size:    "small",
					Storage: platformv1.StorageSpec{Size: "100Gi"},
					Network: platformv1.NetworkSpec{Isolation: "strict"},
				},
			}
			Expect(k8sClient.Create(ctx, tenant)).To(Succeed())

			request := ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())

			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, tenant)).To(Succeed())
			Expect(tenant.Status.Ready).To(BeTrue())
		})
	})
})

type erroringClient struct {
	client.Client
}

func (c *erroringClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	return fmt.Errorf("simulated client error")
}

func (c *erroringClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	return fmt.Errorf("simulated client error")
}

func (c *erroringClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	return fmt.Errorf("simulated client error")
}

func (c *erroringClient) Delete(ctx context.Context, obj client.Object, opts ...client.DeleteOption) error {
	return fmt.Errorf("simulated client error")
}
