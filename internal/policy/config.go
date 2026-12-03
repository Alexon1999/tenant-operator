package policy

import "platform.capgemini.com/tenant-operator/internal/profile"

// ConfigFromProfiles construit la Config à partir du catalogue internal/profile (source unique).
func ConfigFromProfiles() Config {
	cfg := Config{MaxStorageForProfile: make(map[string]string, len(profile.Profiles))}
	for _, p := range profile.Profiles {
		cfg.MaxStorageForProfile[p.Name] = p.StorageMax.String()
	}
	return cfg
}
