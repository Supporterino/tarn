package kube

import (
	"fmt"
	"uuid"
)

// HolderIdentity returns "<pod name>_<uuid v7>". The pod name is HOSTNAME, else hostname().
// Each call generates a fresh uuid; callers call it once per process.
func HolderIdentity(lookupEnv func(string) (string, bool), hostname func() (string, error)) (string, error) {
	name, ok := lookupEnv("HOSTNAME")
	if !ok || name == "" {
		var err error
		if name, err = hostname(); err != nil {
			return "", fmt.Errorf("operation lock holder identity: read hostname: %w", err)
		}
	}
	return name + "_" + uuid.NewV7().String(), nil
}
