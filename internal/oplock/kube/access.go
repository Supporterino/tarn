package kube

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// ErrAccessDenied is matched by the error CheckAccess returns when RBAC denies a Lease verb.
var ErrAccessDenied = errors.New("operation lock access denied")

// accessDeniedError carries the user-facing RBAC message and matches ErrAccessDenied.
type accessDeniedError struct{ msg string }

func (e *accessDeniedError) Error() string { return e.msg }

func (e *accessDeniedError) Unwrap() error { return ErrAccessDenied }

// CheckAccess verifies with SelfSubjectAccessReviews that the service account may get, create,
// update and delete Leases in namespace. All four verbs are always asked so the error names
// every denied one.
func CheckAccess(ctx context.Context, cs kubernetes.Interface, namespace string) error {
	var denied []string
	for _, verb := range []string{"get", "create", "update", "delete"} {
		review := &authorizationv1.SelfSubjectAccessReview{Spec: authorizationv1.SelfSubjectAccessReviewSpec{
			ResourceAttributes: &authorizationv1.ResourceAttributes{
				Namespace: namespace, Verb: verb, Group: "coordination.k8s.io", Resource: "leases",
			},
		}}
		res, err := cs.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, review, metav1.CreateOptions{})
		if err != nil {
			return fmt.Errorf("operation lock access review %s leases in %s: %w", verb, namespace, err)
		}
		if !res.Status.Allowed {
			denied = append(denied, strconv.Quote(verb))
		}
	}
	if len(denied) == 0 {
		return nil
	}
	return &accessDeniedError{msg: fmt.Sprintf(
		`operation lock backend "kubernetes" needs RBAC rule: apiGroups: ["coordination.k8s.io"], resources: ["leases"], verbs: [%s], namespace: %s`,
		strings.Join(denied, ","), namespace)}
}
