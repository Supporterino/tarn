package kube

import (
	"context"
	"errors"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func reviewClient(deny ...string) *fake.Clientset {
	cs := fake.NewClientset()
	cs.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		out := a.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview).DeepCopy()
		out.Status.Allowed = true
		for _, d := range deny {
			if out.Spec.ResourceAttributes.Verb == d {
				out.Status.Allowed = false
			}
		}
		return true, out, nil
	})
	return cs
}

func reviews(cs *fake.Clientset) []*authorizationv1.SelfSubjectAccessReview {
	var out []*authorizationv1.SelfSubjectAccessReview
	for _, a := range cs.Actions() {
		if a.Matches("create", "selfsubjectaccessreviews") {
			out = append(out, a.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview))
		}
	}
	return out
}

// TestCheckAccess covers scenarios "All allowed", "Delete denied" and "Update and delete denied".
func TestCheckAccess(t *testing.T) {
	const prefix = `operation lock backend "kubernetes" needs RBAC rule: apiGroups: ["coordination.k8s.io"], resources: ["leases"], verbs: `
	tests := []struct {
		name string
		deny []string
		want string
	}{
		{"all allowed", nil, ""},
		{"delete denied", []string{"delete"}, prefix + `["delete"], namespace: csi`},
		{"update and delete denied", []string{"delete", "update"}, prefix + `["update","delete"], namespace: csi`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cs := reviewClient(tc.deny...)
			err := CheckAccess(context.Background(), cs, "csi")
			if tc.want == "" {
				if err != nil {
					t.Errorf("CheckAccess() = %v, want nil", err)
				}
			} else {
				if !errors.Is(err, ErrAccessDenied) {
					t.Fatalf("CheckAccess() = %v, want ErrAccessDenied", err)
				}
				if err.Error() != tc.want {
					t.Errorf("CheckAccess() = %q, want %q", err.Error(), tc.want)
				}
			}
			rs := reviews(cs)
			if len(rs) != 4 {
				t.Fatalf("CheckAccess() made %d reviews, want 4", len(rs))
			}
			for i, verb := range []string{"get", "create", "update", "delete"} {
				ra := rs[i].Spec.ResourceAttributes
				if ra.Verb != verb || ra.Group != "coordination.k8s.io" || ra.Resource != "leases" || ra.Namespace != "csi" {
					t.Errorf("review %d = %+v, want %s leases coordination.k8s.io in csi", i, ra, verb)
				}
			}
		})
	}

	t.Run("api failure", func(t *testing.T) {
		cs := fake.NewClientset()
		apiErr := apierrors.NewInternalError(errors.New("boom"))
		cs.PrependReactor("create", "selfsubjectaccessreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apiErr
		})
		err := CheckAccess(context.Background(), cs, "csi")
		if !errors.Is(err, apiErr) || errors.Is(err, ErrAccessDenied) {
			t.Errorf("CheckAccess() = %v, want wrapped API error and not ErrAccessDenied", err)
		}
		if n := len(reviews(cs)); n != 1 {
			t.Errorf("CheckAccess() made %d reviews after API error, want 1", n)
		}
	})
}
