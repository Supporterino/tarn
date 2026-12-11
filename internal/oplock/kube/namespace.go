package kube

import (
	"errors"
	"fmt"
	"strings"
)

const namespaceFile = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"

// ResolveNamespace returns the namespace that holds the lock Leases: the first non-empty of
// TARN_LOCK_NAMESPACE, POD_NAMESPACE and the service account namespace file.
func ResolveNamespace(lookupEnv func(string) (string, bool), readFile func(string) ([]byte, error)) (string, error) {
	for _, name := range []string{"TARN_LOCK_NAMESPACE", "POD_NAMESPACE"} {
		if v, ok := lookupEnv(name); ok && v != "" {
			return v, nil
		}
	}
	b, err := readFile(namespaceFile)
	if err != nil {
		return "", fmt.Errorf("operation lock namespace unknown: set TARN_LOCK_NAMESPACE or POD_NAMESPACE: %w", err)
	}
	if ns := strings.TrimSpace(string(b)); ns != "" {
		return ns, nil
	}
	return "", errors.New("operation lock namespace unknown: set TARN_LOCK_NAMESPACE or POD_NAMESPACE")
}
