// Package profile définit le catalog des profils de la plateforme.
package profile

import (
	"fmt"

	"k8s.io/apimachinery/pkg/api/resource"
)

// Profile est le « paquet » complet d'un tenant.
type Profile struct {
	Name       string
	CPU        resource.Quantity
	Memory     resource.Quantity
	StorageMax resource.Quantity
	Isolation  string
	Secure     bool
}

var Profiles = []Profile{
	{
		Name: "small", CPU: q("4"), Memory: q("16Gi"),
		StorageMax: q("100Gi"), Isolation: "open", Secure: false,
	},
	{
		Name: "medium", CPU: q("8"), Memory: q("32Gi"),
		StorageMax: q("500Gi"), Isolation: "strict", Secure: true,
	},
	{
		Name: "large", CPU: q("32"), Memory: q("128Gi"),
		StorageMax: q("1Ti"), Isolation: "strict", Secure: true,
	},
}

func q(s string) resource.Quantity { return resource.MustParse(s) }

// Get retourne le profil demandé.
func Get(name string) (*Profile, bool) {
	for i := range Profiles {
		if Profiles[i].Name == name {
			return &Profiles[i], true
		}
	}
	return nil, false
}

// MustGet panique si le profil est inconnu (usage programmatique).
func MustGet(name string) (Profile, error) {
	if p, ok := Get(name); ok {
		return *p, nil
	}
	return Profile{}, fmt.Errorf("profile %q not found", name)
}
