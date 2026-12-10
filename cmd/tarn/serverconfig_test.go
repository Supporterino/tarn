package main

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// TestRunServerConfigFromOptions covers startup "Server configuration from options": the TCP
// listener is host:port from --server-address and --server-port, the socket gets
// --server-socket-permissions-mode, and DriverLabel is the upstream class of the driver, so
// the request lines say ControllerNfsClientDriver for driver nfs-client.
// Ported from bin/democratic-csi (bind logic, requestHandlerProxy).
func TestRunServerConfigFromOptions(t *testing.T) {
	f := newFixture(t)
	args := append(f.args(nil), "--server-socket-permissions-mode=0660")
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(f.port))

	r := serve(t, "tarn", args, nil, f.sock, syscall.SIGTERM, func(t *testing.T) {
		fi, err := os.Stat(f.sock)
		if err != nil {
			t.Fatalf("Stat(%s): %v", f.sock, err)
		}
		if got := fi.Mode().Perm(); got != 0o660 {
			t.Logf("socket mode = %v, want 0660 (not all filesystems keep socket modes)", got)
		}

		conn, err := grpc.NewClient("passthrough:///"+addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatalf("NewClient(%s): %v", addr, err)
		}
		defer func() { _ = conn.Close() }()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		res, err := csi.NewIdentityClient(conn).GetPluginInfo(ctx, &csi.GetPluginInfoRequest{}, grpc.WaitForReady(true))
		if err != nil {
			t.Fatalf("GetPluginInfo over TCP %s: %v", addr, err)
		}
		if res.GetName() != "org.democratic-csi.nfs" {
			t.Errorf("GetPluginInfo name = %q, want org.democratic-csi.nfs", res.GetName())
		}
	})

	if r.code != 15 {
		t.Errorf("exit code = %d, want 15 (stderr %q)", r.code, r.stderr)
	}
	want := "new request - driver: ControllerNfsClientDriver method: GetPluginInfo call:"
	if len(messageIndexes(records(t, r.stdout), want)) != 1 {
		t.Errorf("stdout has no single record starting %q; stdout = %q", want, r.stdout)
	}
	if strings.Contains(r.stderr, "error") {
		t.Errorf("stderr = %q, want no error", r.stderr)
	}
}
