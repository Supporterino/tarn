package kube

import (
	"context"
	"errors"
	"fmt"
	"sync"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// Factory builds the Kubernetes clientset on first use.
type Factory func() (kubernetes.Interface, error)

// Client reads PersistentVolumes and PersistentVolumeClaims. The clientset is
// built lazily on the first API call, so a driver running outside Kubernetes
// never needs a cluster configuration. It is safe for concurrent use.
//
// Ported from src/driver/index.js getDefaultKubernetsConfigInstance.
type Client struct {
	factory Factory

	mu sync.Mutex
	cs kubernetes.Interface
}

// New returns a Client that calls factory on first use. A nil factory uses the
// in-cluster configuration.
func New(factory Factory) *Client {
	if factory == nil {
		factory = inCluster
	}
	return &Client{factory: factory}
}

// NewForClientset returns a Client that uses cs.
func NewForClientset(cs kubernetes.Interface) *Client {
	return &Client{cs: cs}
}

func inCluster() (kubernetes.Interface, error) {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return nil, err
	}
	return kubernetes.NewForConfig(cfg)
}

// Clientset returns the cached clientset, building it if needed, so the Lease
// lock backend and the PV/PVC reads share one clientset. A factory error is
// not cached, so the next call retries. A nil Client returns an error.
//
// Ported from src/driver/index.js getDefaultKubernetsConfigInstance.
func (c *Client) Clientset() (kubernetes.Interface, error) {
	if c == nil {
		return nil, errors.New("kube: client is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cs != nil {
		return c.cs, nil
	}
	cs, err := c.factory()
	if err != nil {
		return nil, fmt.Errorf("kube: build clientset: %w", err)
	}
	c.cs = cs
	return cs, nil
}

// FindPVByVolumeHandle returns the PersistentVolume whose CSI source has the
// given driver and volume handle, or nil if there is none. Empty arguments
// return nil without calling the API.
//
// Ported from src/driver/index.js getDerivedVolumeContext (findPVByDriverHandle).
// Unlike upstream it skips PVs that have no CSI source.
func (c *Client) FindPVByVolumeHandle(ctx context.Context, driverName, handle string) (*corev1.PersistentVolume, error) {
	if driverName == "" || handle == "" {
		return nil, nil
	}
	cs, err := c.Clientset()
	if err != nil {
		return nil, err
	}
	var token string
	for {
		list, err := cs.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{Continue: token})
		if err != nil {
			return nil, fmt.Errorf("kube: list persistent volumes: %w", err)
		}
		for i := range list.Items {
			if csi := list.Items[i].Spec.CSI; csi != nil && csi.Driver == driverName && csi.VolumeHandle == handle {
				return &list.Items[i], nil
			}
		}
		if list.Continue == "" {
			return nil, nil
		}
		token = list.Continue
	}
}

// GetPVC returns the named PersistentVolumeClaim. The error wraps the API
// error, so apierrors.IsNotFound still works.
//
// Ported from src/driver/index.js getPersistentVolumeClaim.
func (c *Client) GetPVC(ctx context.Context, name, namespace string) (*corev1.PersistentVolumeClaim, error) {
	cs, err := c.Clientset()
	if err != nil {
		return nil, err
	}
	pvc, err := cs.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("kube: get persistent volume claim %s/%s: %w", namespace, name, err)
	}
	return pvc, nil
}
