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
	"context"
	"fmt"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/profile"
)

// nolint:unused
// log is for logging in this package.
var tenantlog = logf.Log.WithName("tenant-resource")

// SetupTenantWebhookWithManager registers the webhook for Tenant in the manager.
func SetupTenantWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr, &platformv1.Tenant{}).
		WithValidator(&TenantValidator{}).
		Complete()
}

// TODO(user): EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!

// TODO(user): change verbs to "verbs=create;update;delete" if you want to enable deletion validation.
// NOTE: If you want to customise the 'path', use the flags '--defaulting-path' or '--validation-path'.
// +kubebuilder:webhook:path=/validate-platform-capgemini-com-v1-tenant,mutating=false,failurePolicy=fail,sideEffects=None,groups=platform.capgemini.com,resources=tenants,verbs=create;update,versions=v1,name=vtenant-v1.kb.io,admissionReviewVersions=v1

// TenantValidator struct is responsible for validating the Tenant resource
// when it is created, updated, or deleted.
//
// NOTE: The +kubebuilder:object:generate=false marker prevents controller-gen from generating DeepCopy methods,
// as this struct is used only for temporary operations and does not need to be deeply copied.
type TenantValidator struct {
	// TODO(user): Add more fields as needed for validation
}

var validIsolations = []string{"strict", "open"}

// validSizes lists the profile names from the single source of truth (internal/profile).
func validSizes() []string {
	names := make([]string, 0, len(profile.Profiles))
	for _, p := range profile.Profiles {
		names = append(names, p.Name)
	}
	return names
}

// validateTenant checks every field of the Tenant spec and returns all errors found.
func (v *TenantValidator) validateTenant(t *platformv1.Tenant) field.ErrorList {
	var allErrs field.ErrorList
	specPath := field.NewPath("spec")

	prof, sizeValid := profile.Get(t.Spec.Size)
	if !sizeValid {
		allErrs = append(allErrs, field.NotSupported(specPath.Child("size"), t.Spec.Size, validSizes()))
	}

	storagePath := specPath.Child("storage", "size")
	if t.Spec.Storage.Size == "" {
		allErrs = append(allErrs, field.Required(storagePath, "storage size is required (e.g. 100Gi)"))
	} else if req, err := resource.ParseQuantity(t.Spec.Storage.Size); err != nil {
		allErrs = append(allErrs, field.Invalid(storagePath, t.Spec.Storage.Size,
			fmt.Sprintf("invalid quantity: %v", err)))
	} else if req.Sign() <= 0 {
		allErrs = append(allErrs, field.Invalid(storagePath, t.Spec.Storage.Size, "must be greater than 0"))
	} else if sizeValid {
		if max := prof.StorageMax; req.Cmp(max) > 0 {
			allErrs = append(allErrs, field.Invalid(storagePath, t.Spec.Storage.Size,
				fmt.Sprintf("storage %s exceeds maximum %s for profile %s",
					t.Spec.Storage.Size, max.String(), t.Spec.Size)))
		}
	}

	if !slices.Contains(validIsolations, t.Spec.Network.Isolation) {
		allErrs = append(allErrs, field.NotSupported(
			specPath.Child("network", "isolation"), t.Spec.Network.Isolation, validIsolations))
	}

	return allErrs
}

func (v *TenantValidator) toError(t *platformv1.Tenant, errs field.ErrorList) error {
	if len(errs) == 0 {
		return nil
	}
	return apierrors.NewInvalid(
		schema.GroupKind{Group: platformv1.GroupVersion.Group, Kind: "Tenant"}, t.Name, errs)
}

// ValidateCreate implements admission.Validator so a webhook will be registered for the type Tenant.
func (v *TenantValidator) ValidateCreate(_ context.Context, obj *platformv1.Tenant) (admission.Warnings, error) {
	tenantlog.Info("Validation for Tenant upon creation", "name", obj.GetName())
	return nil, v.toError(obj, v.validateTenant(obj))
}

// ValidateUpdate implements admission.Validator so a webhook will be registered for the type Tenant.
func (v *TenantValidator) ValidateUpdate(_ context.Context, _, newObj *platformv1.Tenant) (admission.Warnings, error) {
	tenantlog.Info("Validation for Tenant upon update", "name", newObj.GetName())
	return nil, v.toError(newObj, v.validateTenant(newObj))
}

// ValidateDelete implements admission.Validator so a webhook will be registered for the type Tenant.
func (v *TenantValidator) ValidateDelete(_ context.Context, obj *platformv1.Tenant) (admission.Warnings, error) {
	tenantlog.Info("Validation for Tenant upon deletion", "name", obj.GetName())
	return nil, nil
}
