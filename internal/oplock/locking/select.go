package locking

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/kube"
	"github.com/Supporterino/tarn/internal/oplock"
	lockkube "github.com/Supporterino/tarn/internal/oplock/kube"
)

// accessTimeout bounds the RBAC check done while selecting the backend.
const accessTimeout = 10 * time.Second

// errNotInCluster is the reason reported when the in-cluster environment is missing.
var errNotInCluster = errors.New("not running in a Kubernetes cluster")

// Params are the inputs of [Select].
type Params struct {
	// Controller reports whether the controller service runs; node-only processes use memory.
	Controller bool
	// Config is the loaded driver config.
	Config *config.Config
	// EnvBackend is cli.Options.LockBackend (TARN_LOCK_BACKEND), already validated.
	EnvBackend string
	// CSIName is the CSI driver name, used to name the Leases.
	CSIName string
	// LookupEnv reads environment variables.
	LookupEnv func(string) (string, bool)
	// ReadFile reads files (the service account namespace file).
	ReadFile func(string) ([]byte, error)
	// Hostname returns the host name, the fallback pod name for the holder identity.
	Hostname func() (string, error)
	// Kube is the shared lazy Kubernetes client.
	Kube *kube.Client
	// Logger receives the auto fallback warning.
	Logger *slog.Logger
}

// Result is the selected operation lock.
type Result struct {
	// Locker is the lock to hand to the server.
	Locker oplock.Locker
	// Backend is memory or kubernetes, never auto.
	Backend oplock.Backend
	// Close releases what the backend holds; it is idempotent and a no-op for memory.
	Close func()
}

// Select picks the operation lock backend (ADR 0016).
//
// Ported from bin/democratic-csi operationLock; the kubernetes backend is Tarn-only.
func Select(ctx context.Context, p Params) (Result, error) {
	if !p.Controller {
		return memory()
	}
	s, err := LoadSettings(p.Config, p.EnvBackend)
	if err != nil {
		return Result{}, err
	}
	if s.Backend == oplock.BackendMemory {
		return memory()
	}

	l, err := newKubernetes(ctx, p, s)
	if err == nil {
		return Result{Locker: l, Backend: oplock.BackendKubernetes, Close: sync.OnceFunc(l.Close)}, nil
	}
	if s.Backend == oplock.BackendKubernetes {
		if errors.Is(err, lockkube.ErrAccessDenied) {
			return Result{}, err
		}
		return Result{}, fmt.Errorf("operation lock backend %q: %w", string(oplock.BackendKubernetes), err)
	}
	log := p.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	log.Warn("using the memory operation lock backend (" + err.Error() + "): running more than one controller replica is unsafe")
	return memory()
}

func memory() (Result, error) {
	l, err := oplock.New(oplock.BackendMemory)
	if err != nil {
		return Result{}, err
	}
	return Result{Locker: l, Backend: oplock.BackendMemory, Close: func() {}}, nil
}

// newKubernetes checks every precondition of the kubernetes backend and builds it.
func newKubernetes(ctx context.Context, p Params, s Settings) (*lockkube.Locker, error) {
	host, _ := p.LookupEnv("KUBERNETES_SERVICE_HOST")
	port, _ := p.LookupEnv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		if s.Backend == oplock.BackendKubernetes {
			return nil, fmt.Errorf("%w (KUBERNETES_SERVICE_HOST and KUBERNETES_SERVICE_PORT are not set)", errNotInCluster)
		}
		return nil, errNotInCluster
	}
	cs, err := p.Kube.Clientset()
	if err != nil {
		return nil, err
	}
	ns, err := lockkube.ResolveNamespace(p.LookupEnv, p.ReadFile)
	if err != nil {
		return nil, err
	}
	holder, err := lockkube.HolderIdentity(p.LookupEnv, p.Hostname)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, accessTimeout)
	defer cancel()
	if err := lockkube.CheckAccess(ctx, cs, ns); err != nil {
		return nil, err
	}
	return lockkube.New(cs, lockkube.Options{
		Namespace: ns, CSIName: p.CSIName, Holder: holder,
		LeaseDuration: s.LeaseDuration, RenewInterval: s.RenewInterval, MaxClockSkew: s.MaxClockSkew,
		Logger: p.Logger,
	})
}
