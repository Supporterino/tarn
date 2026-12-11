package locking

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"strings"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/Supporterino/tarn/internal/kube"
	"github.com/Supporterino/tarn/internal/oplock"
	lockkube "github.com/Supporterino/tarn/internal/oplock/kube"
)

const (
	warnPrefix = "using the memory operation lock backend ("
	warnSuffix = "): running more than one controller replica is unsafe"
)

var inCluster = map[string]string{
	"KUBERNETES_SERVICE_HOST": "10.0.0.1",
	"KUBERNETES_SERVICE_PORT": "443",
	"POD_NAMESPACE":           "csi",
	"HOSTNAME":                "ctrl-0",
}

// env bundles a fake clientset, its factory call counter and the log buffer.
type env struct {
	cs    *fake.Clientset
	calls int
	logs  bytes.Buffer
}

// newEnv returns an env whose access reviews deny the listed verbs; a non-nil reviewErr fails them.
func newEnv(denied []string, reviewErr error) *env {
	e := &env{cs: fake.NewClientset()}
	e.cs.PrependReactor("create", "selfsubjectaccessreviews", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if reviewErr != nil {
			return true, nil, reviewErr
		}
		r := a.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview).DeepCopy()
		r.Status.Allowed = true
		for _, v := range denied {
			if r.Spec.ResourceAttributes.Verb == v {
				r.Status.Allowed = false
			}
		}
		return true, r, nil
	})
	return e
}

func (e *env) params(t *testing.T, controller bool, yaml, envBackend string, vars map[string]string) Params {
	t.Helper()
	return Params{
		Controller: controller,
		Config:     loadConfig(t, yaml),
		EnvBackend: envBackend,
		CSIName:    "org.example.tarn",
		LookupEnv:  func(k string) (string, bool) { v, ok := vars[k]; return v, ok },
		ReadFile:   func(string) ([]byte, error) { return nil, fs.ErrNotExist },
		Hostname:   func() (string, error) { return "host", nil },
		Kube: kube.New(func() (kubernetes.Interface, error) {
			e.calls++
			return e.cs, nil
		}),
		Logger: slog.New(slog.NewJSONHandler(&e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
}

// warnings returns the messages of the WARN records logged so far.
func (e *env) warnings(t *testing.T) []string {
	t.Helper()
	var msgs []string
	for line := range strings.SplitSeq(strings.TrimSpace(e.logs.String()), "\n") {
		if line == "" {
			continue
		}
		var rec struct{ Level, Msg string }
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if rec.Level == "WARN" {
			msgs = append(msgs, rec.Msg)
		}
	}
	return msgs
}

func selectOK(t *testing.T, p Params) Result {
	t.Helper()
	res, err := Select(t.Context(), p)
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	t.Cleanup(res.Close)
	return res
}

const noLocking = "driver: nfs-client\n"

func TestSelectNodeModeUsesMemory(t *testing.T) {
	e := newEnv(nil, nil)
	vars := map[string]string{"KUBERNETES_SERVICE_HOST": "10.0.0.1", "KUBERNETES_SERVICE_PORT": "443"}
	// scenario: Node-only with kubernetes requested
	res := selectOK(t, e.params(t, false, lockingYAML("      backend: etcd\n"), "kubernetes", vars))
	if res.Backend != oplock.BackendMemory {
		t.Errorf("Select().Backend = %q, want memory", res.Backend)
	}
	if e.logs.Len() != 0 {
		t.Errorf("Select() logged %q, want nothing", e.logs.String())
	}
	if n := len(e.cs.Actions()); n != 0 || e.calls != 0 {
		t.Errorf("Select() made %d API actions and %d clientset builds, want 0", n, e.calls)
	}
}

func TestSelectExplicitMemory(t *testing.T) {
	e := newEnv(nil, nil)
	// scenario: Explicit memory
	res := selectOK(t, e.params(t, true, lockingYAML("      backend: memory\n"), "", inCluster))
	if res.Backend != oplock.BackendMemory {
		t.Errorf("Select().Backend = %q, want memory", res.Backend)
	}
	if w := e.warnings(t); len(w) != 0 {
		t.Errorf("Select() warned %q, want none", w)
	}
	if n := len(e.cs.Actions()); n != 0 || e.calls != 0 {
		t.Errorf("Select() made %d API actions and %d clientset builds, want 0", n, e.calls)
	}
	res.Close()
	res.Close()
}

func TestSelectKubernetesWithRBAC(t *testing.T) {
	e := newEnv(nil, nil)
	// scenario: Kubernetes with RBAC
	res := selectOK(t, e.params(t, true, lockingYAML("      backend: kubernetes\n"), "", inCluster))
	if res.Backend != oplock.BackendKubernetes {
		t.Fatalf("Select().Backend = %q, want kubernetes", res.Backend)
	}
	if _, ok := res.Locker.(*lockkube.Locker); !ok {
		t.Fatalf("Select().Locker = %T, want *lockkube.Locker", res.Locker)
	}
	if _, err := res.Locker.TryLock(t.Context(), "volume_id_a"); err != nil {
		t.Fatalf("TryLock() error = %v", err)
	}
	leases := func() int {
		l, err := e.cs.CoordinationV1().Leases("csi").List(t.Context(), metav1.ListOptions{})
		if err != nil {
			t.Fatalf("list leases: %v", err)
		}
		return len(l.Items)
	}
	if n := leases(); n != 1 {
		t.Fatalf("leases while held = %d, want 1", n)
	}
	res.Close()
	res.Close()
	if n := leases(); n != 0 {
		t.Errorf("leases after Close = %d, want 0", n)
	}
}

func TestSelectKubernetesErrors(t *testing.T) {
	t.Run("without RBAC", func(t *testing.T) {
		e := newEnv([]string{"update", "delete"}, nil)
		// scenario: Kubernetes without RBAC
		res, err := Select(t.Context(), e.params(t, true, lockingYAML("      backend: kubernetes\n"), "", inCluster))
		want := `operation lock backend "kubernetes" needs RBAC rule: apiGroups: ["coordination.k8s.io"], resources: ["leases"], verbs: ["update","delete"], namespace: csi`
		if err == nil || err.Error() != want {
			t.Fatalf("Select() error = %v, want %q", err, want)
		}
		if !errors.Is(err, lockkube.ErrAccessDenied) {
			t.Errorf("Select() error does not match ErrAccessDenied")
		}
		if res.Locker != nil {
			t.Errorf("Select().Locker = %v, want nil", res.Locker)
		}
	})

	t.Run("outside a cluster", func(t *testing.T) {
		e := newEnv(nil, nil)
		// scenario: Kubernetes outside a cluster
		res, err := Select(t.Context(), e.params(t, true, lockingYAML("      backend: kubernetes\n"), "", nil))
		if err == nil || !strings.Contains(err.Error(), `operation lock backend "kubernetes"`) ||
			!strings.Contains(err.Error(), "KUBERNETES_SERVICE_HOST") {
			t.Fatalf("Select() error = %v, want kubernetes backend and KUBERNETES_SERVICE_HOST", err)
		}
		if res.Locker != nil {
			t.Errorf("Select().Locker = %v, want nil", res.Locker)
		}
		if e.calls != 0 {
			t.Errorf("clientset factory calls = %d, want 0", e.calls)
		}
	})

	t.Run("missing namespace", func(t *testing.T) {
		e := newEnv(nil, nil)
		vars := map[string]string{"KUBERNETES_SERVICE_HOST": "10.0.0.1", "KUBERNETES_SERVICE_PORT": "443"}
		_, err := Select(t.Context(), e.params(t, true, lockingYAML("      backend: kubernetes\n"), "", vars))
		if err == nil || !strings.HasPrefix(err.Error(), `operation lock backend "kubernetes": `) {
			t.Errorf("Select() error = %v, want kubernetes backend prefix", err)
		}
	})

	t.Run("invalid settings", func(t *testing.T) {
		e := newEnv(nil, nil)
		_, err := Select(t.Context(), e.params(t, true, lockingYAML("      backend: etcd\n"), "", inCluster))
		if err == nil || !strings.Contains(err.Error(), "tarn.controller.locking.backend") {
			t.Errorf("Select() error = %v, want it to name the backend key", err)
		}
	})
}

func TestSelectAuto(t *testing.T) {
	t.Run("in a cluster with RBAC", func(t *testing.T) {
		e := newEnv(nil, nil)
		// scenario: Auto in a cluster with RBAC
		res := selectOK(t, e.params(t, true, noLocking, "", inCluster))
		if res.Backend != oplock.BackendKubernetes {
			t.Errorf("Select().Backend = %q, want kubernetes", res.Backend)
		}
		if w := e.warnings(t); len(w) != 0 {
			t.Errorf("Select() warned %q, want none", w)
		}
	})

	fallbacks := []struct {
		name       string
		denied     []string
		reviewErr  error
		vars       map[string]string
		wantReason string // exact reason; empty means check only the shape
		wantIn     string
		wantNoCall bool
	}{
		{
			name:   "in a cluster without RBAC",
			denied: []string{"create"}, vars: inCluster, wantIn: `"create"`,
		},
		{
			name:       "outside a cluster",
			wantReason: "not running in a Kubernetes cluster", wantNoCall: true,
		},
		{
			name:      "with a failing access review",
			reviewErr: apierrors.NewInternalError(errors.New("boom")), vars: inCluster,
		},
	}
	for _, tc := range fallbacks {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(tc.denied, tc.reviewErr)
			// scenarios: Auto in a cluster without RBAC, Auto outside a cluster, Auto with a failing access review
			res := selectOK(t, e.params(t, true, noLocking, "", tc.vars))
			if res.Backend != oplock.BackendMemory {
				t.Errorf("Select().Backend = %q, want memory", res.Backend)
			}
			w := e.warnings(t)
			if len(w) != 1 {
				t.Fatalf("Select() warnings = %q, want exactly one", w)
			}
			if !strings.HasPrefix(w[0], warnPrefix) || !strings.HasSuffix(w[0], warnSuffix) {
				t.Errorf("warning = %q, want %q…%q", w[0], warnPrefix, warnSuffix)
			}
			if tc.wantReason != "" && w[0] != warnPrefix+tc.wantReason+warnSuffix {
				t.Errorf("warning = %q, want reason %q", w[0], tc.wantReason)
			}
			if tc.wantIn != "" && !strings.Contains(w[0], tc.wantIn) {
				t.Errorf("warning = %q, want it to contain %q", w[0], tc.wantIn)
			}
			if tc.wantNoCall && e.calls != 0 {
				t.Errorf("clientset factory calls = %d, want 0", e.calls)
			}
		})
	}
}
