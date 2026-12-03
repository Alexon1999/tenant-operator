// Package storage provisionne le stockage des tenants.
package storage

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	platformv1 "platform.capgemini.com/tenant-operator/api/v1"
	"platform.capgemini.com/tenant-operator/internal/platform"
	"platform.capgemini.com/tenant-operator/internal/profile"
)

// PVCName est le nom du PVC provisionné pour chaque tenant.
const PVCName = "tenant-storage"

// Service provisionne un PersistentVolumeClaim pour un tenant.
type Service struct {
	client client.Client
}

// NewService construit le service avec le client injecté.
func NewService(c client.Client) *Service {
	return &Service{client: c}
}

// EnsurePVC applique le pattern Ensure au PVC du tenant.
// La taille demandée est plafonnée à prof.StorageMax (min(demande, plafond)) : le profil pilote le PVC
// même si la policy a déjà validé la demande. Un PVC déjà créé dont la taille est inférieure est étendu
// (update, jamais recréé) ; il n'est jamais réduit.
// Il retourne le PVC, l'état bound (= status.phase == Bound) et l'erreur.
func (s *Service) EnsurePVC(
	ctx context.Context,
	tenant *platformv1.Tenant,
	prof *profile.Profile,
	pvcName string,
) (*corev1.PersistentVolumeClaim, bool, error) {
	logger := log.FromContext(ctx)

	size, err := resource.ParseQuantity(tenant.Spec.Storage.Size)
	if err != nil {
		return nil, false, fmt.Errorf("invalid storage size %q: %w", tenant.Spec.Storage.Size, err)
	}
	if size.Cmp(prof.StorageMax) > 0 {
		logger.Info("Storage request capped to profile maximum",
			"requested", size.String(), "max", prof.StorageMax.String(), "profile", prof.Name)
		size = prof.StorageMax.DeepCopy()
	}

	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pvcName,
			Namespace: tenant.Name,
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{
				corev1.ReadWriteOnce,
			},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceStorage: size},
			},
		},
	}

	existing := &corev1.PersistentVolumeClaim{}
	err = s.client.Get(ctx, client.ObjectKeyFromObject(pvc), existing)
	if err == nil {
		if existing.Spec.Resources.Requests.Storage().Cmp(size) < 0 {
			if existing.Spec.Resources.Requests == nil {
				existing.Spec.Resources.Requests = corev1.ResourceList{}
			}
			existing.Spec.Resources.Requests[corev1.ResourceStorage] = size
			if err := s.client.Update(ctx, existing); err != nil {
				return nil, false, fmt.Errorf("failed to expand PVC: %w", err)
			}
			logger.Info("Expanded PVC", "pvc", existing.Name, "size", size.String())
		} else {
			logger.Info("PVC already exists", "pvc", existing.Name, "namespace", existing.Namespace)
		}
		return existing, existing.Status.Phase == corev1.ClaimBound, nil
	}
	if !apierrors.IsNotFound(err) {
		return nil, false, err
	}

	if err := s.client.Create(ctx, pvc); err != nil {
		if apierrors.IsAlreadyExists(err) {
			logger.Info("PVC created concurrently", "pvc", pvc.Name)
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("failed to create PVC: %w", err)
	}

	logger.Info("Ensured PVC", "pvc", pvc.Name, "namespace", pvc.Namespace, "size", size.String())
	return nil, false, nil
}

// Provision est la façade utilisée par le ProvisioningEngine autour d'EnsurePVC.
// Un PVC pas encore Bound est remonté via platform.ErrPending (phase Provisioning, pas un échec).
func (s *Service) Provision(ctx context.Context, tenant *platformv1.Tenant, prof *profile.Profile) error {
	_, bound, err := s.EnsurePVC(ctx, tenant, prof, PVCName)
	if err != nil {
		return err
	}
	if !bound {
		return fmt.Errorf("%w: waiting for PVC binding", platform.ErrPending)
	}
	return nil
}
