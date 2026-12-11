package kube

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func csiPV(name, driver string) corev1.PersistentVolume {
	return corev1.PersistentVolume{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: corev1.PersistentVolumeSpec{PersistentVolumeSource: corev1.PersistentVolumeSource{
			CSI: &corev1.CSIPersistentVolumeSource{Driver: driver, VolumeHandle: "v1"},
		}},
	}
}

func nfsPV(name string) corev1.PersistentVolume {
	return corev1.PersistentVolume{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: corev1.PersistentVolumeSpec{PersistentVolumeSource: corev1.PersistentVolumeSource{
			NFS: &corev1.NFSVolumeSource{Server: "s", Path: "/p"},
		}},
	}
}

func page(cont string, items ...corev1.PersistentVolume) *corev1.PersistentVolumeList {
	return &corev1.PersistentVolumeList{ListMeta: metav1.ListMeta{Continue: cont}, Items: items}
}

func testPVC() *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{
		Name: "data-0", Namespace: "db",
		Annotations: map[string]string{"democratic-csi.org/config": "zfs: {}"},
	}}
}

// pagedClientset serves pages keyed by Continue token and records the tokens seen.
// A non-nil listErr is returned for every list call.
func pagedClientset(t *testing.T, pages map[string]*corev1.PersistentVolumeList, listErr error) (*fake.Clientset, *[]string) {
	t.Helper()
	cs := fake.NewClientset()
	seen := &[]string{}
	cs.PrependReactor("list", "persistentvolumes", func(action k8stesting.Action) (bool, runtime.Object, error) {
		la, ok := action.(k8stesting.ListActionImpl)
		if !ok {
			t.Errorf("list action type = %T, want ListActionImpl", action)
			return true, nil, errors.New("unexpected action type")
		}
		token := la.ListOptions.Continue
		*seen = append(*seen, token)
		if listErr != nil {
			return true, nil, listErr
		}
		return true, pages[token], nil
	})
	return cs, seen
}

func TestLazyClient(t *testing.T) {
	ctx := context.Background()

	t.Run("not built until used", func(t *testing.T) {
		n := 0
		New(func() (kubernetes.Interface, error) { n++; return fake.NewClientset(), nil })
		if n != 0 {
			t.Errorf("factory calls = %d, want 0", n)
		}
	})

	t.Run("built once", func(t *testing.T) {
		n := 0
		cs := fake.NewClientset(testPVC())
		c := New(func() (kubernetes.Interface, error) { n++; return cs, nil })
		for range 2 {
			if _, err := c.GetPVC(ctx, "data-0", "db"); err != nil {
				t.Fatalf("GetPVC() error = %v", err)
			}
		}
		if n != 1 {
			t.Errorf("factory calls = %d, want 1", n)
		}
	})

	t.Run("factory error retried", func(t *testing.T) {
		n := 0
		noCluster := errors.New("no cluster")
		cs := fake.NewClientset(testPVC())
		c := New(func() (kubernetes.Interface, error) {
			n++
			if n == 1 {
				return nil, noCluster
			}
			return cs, nil
		})
		if _, err := c.GetPVC(ctx, "data-0", "db"); !errors.Is(err, noCluster) {
			t.Errorf("first GetPVC() error = %v, want wrapping %v", err, noCluster)
		}
		if _, err := c.GetPVC(ctx, "data-0", "db"); err != nil {
			t.Errorf("second GetPVC() error = %v, want nil", err)
		}
	})
}

func TestFindPVByVolumeHandle(t *testing.T) {
	ctx := context.Background()
	const drv = "org.democratic-csi.nfs"

	t.Run("found on the second page", func(t *testing.T) {
		cs, seen := pagedClientset(t, map[string]*corev1.PersistentVolumeList{
			"":   page("t1", csiPV("a", "other"), nfsPV("n")),
			"t1": page("", csiPV("b", drv)),
		}, nil)
		got, err := NewForClientset(cs).FindPVByVolumeHandle(ctx, drv, "v1")
		if err != nil {
			t.Fatalf("FindPVByVolumeHandle() error = %v", err)
		}
		if got == nil || got.Name != "b" {
			t.Errorf("FindPVByVolumeHandle() = %v, want PV b", got)
		}
		if diff := cmp.Diff([]string{"", "t1"}, *seen); diff != "" {
			t.Errorf("continue tokens (-want +got):\n%s", diff)
		}
	})

	t.Run("stops at first match", func(t *testing.T) {
		cs, seen := pagedClientset(t, map[string]*corev1.PersistentVolumeList{
			"": page("t1", csiPV("a", drv)),
		}, nil)
		got, err := NewForClientset(cs).FindPVByVolumeHandle(ctx, drv, "v1")
		if err != nil || got == nil || got.Name != "a" {
			t.Errorf("FindPVByVolumeHandle() = %v, %v, want PV a", got, err)
		}
		if len(*seen) != 1 {
			t.Errorf("list calls = %d, want 1", len(*seen))
		}
	})

	t.Run("not found", func(t *testing.T) {
		cs, seen := pagedClientset(t, map[string]*corev1.PersistentVolumeList{
			"":   page("t1", csiPV("a", "other")),
			"t1": page("", nfsPV("n")),
		}, nil)
		got, err := NewForClientset(cs).FindPVByVolumeHandle(ctx, drv, "v1")
		if got != nil || err != nil {
			t.Errorf("FindPVByVolumeHandle() = %v, %v, want nil, nil", got, err)
		}
		if len(*seen) != 2 {
			t.Errorf("list calls = %d, want 2", len(*seen))
		}
	})

	t.Run("empty arguments", func(t *testing.T) {
		for _, tc := range []struct{ name, driver, handle string }{
			{"empty driver", "", "v1"},
			{"empty handle", drv, ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				cs, seen := pagedClientset(t, nil, nil)
				got, err := NewForClientset(cs).FindPVByVolumeHandle(ctx, tc.driver, tc.handle)
				if got != nil || err != nil {
					t.Errorf("FindPVByVolumeHandle(%q, %q) = %v, %v, want nil, nil", tc.driver, tc.handle, got, err)
				}
				if len(*seen) != 0 {
					t.Errorf("list calls = %d, want 0", len(*seen))
				}
			})
		}
	})

	t.Run("list error", func(t *testing.T) {
		boom := errors.New("boom")
		cs, _ := pagedClientset(t, nil, boom)
		got, err := NewForClientset(cs).FindPVByVolumeHandle(ctx, drv, "v1")
		if got != nil || !errors.Is(err, boom) {
			t.Errorf("FindPVByVolumeHandle() = %v, %v, want nil, error wrapping %v", got, err, boom)
		}
	})
}

func TestGetPVC(t *testing.T) {
	ctx := context.Background()
	c := NewForClientset(fake.NewClientset(testPVC()))

	t.Run("claim with annotation", func(t *testing.T) {
		got, err := c.GetPVC(ctx, "data-0", "db")
		if err != nil {
			t.Fatalf("GetPVC() error = %v", err)
		}
		if v := got.Annotations["democratic-csi.org/config"]; v != "zfs: {}" {
			t.Errorf("GetPVC() annotation = %q, want %q", v, "zfs: {}")
		}
	})

	t.Run("missing claim", func(t *testing.T) {
		if _, err := c.GetPVC(ctx, "nope", "db"); !apierrors.IsNotFound(err) {
			t.Errorf("GetPVC() error = %v, want NotFound", err)
		}
	})
}

func TestClientset(t *testing.T) {
	t.Run("same clientset as wrapped", func(t *testing.T) {
		cs := fake.NewClientset()
		got, err := NewForClientset(cs).Clientset()
		if err != nil || got != kubernetes.Interface(cs) {
			t.Errorf("NewForClientset(cs).Clientset() = %v, %v, want cs, nil", got, err)
		}
	})

	t.Run("shared with other calls", func(t *testing.T) {
		n := 0
		cs := fake.NewClientset(testPVC())
		c := New(func() (kubernetes.Interface, error) { n++; return cs, nil })
		got, err := c.Clientset()
		if err != nil || got != kubernetes.Interface(cs) {
			t.Errorf("Clientset() = %v, %v, want cs, nil", got, err)
		}
		if _, err := c.GetPVC(context.Background(), "data-0", "db"); err != nil {
			t.Fatalf("GetPVC() error = %v", err)
		}
		if n != 1 {
			t.Errorf("factory calls = %d, want 1", n)
		}
	})

	t.Run("factory error", func(t *testing.T) {
		noCluster := errors.New("no cluster")
		c := New(func() (kubernetes.Interface, error) { return nil, noCluster })
		got, err := c.Clientset()
		if got != nil || !errors.Is(err, noCluster) {
			t.Errorf("Clientset() = %v, %v, want nil, error wrapping %v", got, err, noCluster)
		}
	})

	t.Run("nil client", func(t *testing.T) {
		var c *Client
		got, err := c.Clientset()
		if got != nil || err == nil {
			t.Errorf("(*Client)(nil).Clientset() = %v, %v, want nil and an error", got, err)
		}
	})
}

func TestNilClientReturnsError(t *testing.T) {
	var c *Client
	pv, err := c.FindPVByVolumeHandle(context.Background(), "d", "h")
	if err == nil || pv != nil {
		t.Errorf("(*Client)(nil).FindPVByVolumeHandle = %v, %v, want nil and an error", pv, err)
	}
}
