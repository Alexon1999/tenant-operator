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

package v1

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	// TODO (user): Add any additional imports if needed
)

var _ = Describe("Tenant Webhook", func() {
	var (
		obj       *platformv1.Tenant
		oldObj    *platformv1.Tenant
		validator TenantValidator
	)

	BeforeEach(func() {
		obj = &platformv1.Tenant{}
		oldObj = &platformv1.Tenant{}
		validator = TenantValidator{}
		Expect(validator).NotTo(BeNil(), "Expected validator to be initialized")
		Expect(oldObj).NotTo(BeNil(), "Expected oldObj to be initialized")
		Expect(obj).NotTo(BeNil(), "Expected obj to be initialized")
	})

	AfterEach(func() {
		// TODO (user): Add any teardown logic common to all tests
	})

	Context("Validation du Tenant", func() {
		valid := func() *platformv1.Tenant {
			return &platformv1.Tenant{
				ObjectMeta: metav1.ObjectMeta{Name: "acme"},
				Spec: platformv1.TenantSpec{
					Size:    "medium",
					Storage: platformv1.StorageSpec{Size: "100Gi"},
					Network: platformv1.NetworkSpec{Isolation: "strict"},
				},
			}
		}

		It("admet un Tenant valide à la création et à la mise à jour", func() {
			Expect(validator.ValidateCreate(ctx, valid())).Error().NotTo(HaveOccurred())
			Expect(validator.ValidateUpdate(ctx, valid(), valid())).Error().NotTo(HaveOccurred())
		})

		It("refuse une size inconnue", func() {
			obj = valid()
			obj.Spec.Size = "huge"
			Expect(validator.ValidateCreate(ctx, obj)).Error().To(MatchError(ContainSubstring("spec.size")))
		})

		It("refuse un storage supérieur au plafond du profil", func() {
			obj = valid()
			obj.Spec.Size = "small"
			obj.Spec.Storage.Size = "200Gi"
			Expect(validator.ValidateCreate(ctx, obj)).Error().To(MatchError(ContainSubstring("exceeds maximum")))
		})

		It("refuse un storage vide, illisible ou nul sans paniquer", func() {
			for _, v := range []string{"", "abc", "0"} {
				obj = valid()
				obj.Spec.Storage.Size = v
				Expect(validator.ValidateCreate(ctx, obj)).Error().To(MatchError(ContainSubstring("spec.storage.size")), v)
			}
		})

		It("refuse une isolation réseau inconnue", func() {
			obj = valid()
			obj.Spec.Network.Isolation = "none"
			Expect(validator.ValidateUpdate(ctx, oldObj, obj)).Error().To(MatchError(ContainSubstring("spec.network.isolation")))
		})

		It("cumule les erreurs", func() {
			obj = valid()
			obj.Spec.Size = "x"
			obj.Spec.Network.Isolation = "x"
			_, err := validator.ValidateCreate(ctx, obj)
			Expect(err).To(MatchError(And(ContainSubstring("spec.size"), ContainSubstring("spec.network.isolation"))))
		})
	})

})
