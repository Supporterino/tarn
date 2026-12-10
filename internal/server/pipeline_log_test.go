package server

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
)

// record returns the first log record whose message starts with prefix, failing the test when
// none was written.
func (s *syncBuf) record(t *testing.T, prefix string) map[string]any {
	t.Helper()
	rec, ok := s.find(t, prefix)
	if !ok {
		t.Fatalf("no log record starting with %q in %q", prefix, s.messages(t))
	}
	return rec
}

// TestPipelineRequestLineLevelAndAttributes covers request-pipeline "Request line" and
// "Response line": info records, the request record carries the driver and method attributes.
// Ported from bin/democratic-csi requestHandlerProxy.
func TestPipelineRequestLineLevelAndAttributes(t *testing.T) {
	r := start(t, Config{})
	if _, err := csiIdentity(t, r).Probe(callCtx(t), &csi.ProbeRequest{}); err != nil {
		t.Fatal(err)
	}
	req := r.logs.record(t, "new request - driver: "+label+" method: Probe call: ")
	resp := r.logs.record(t, "new response - driver: "+label+" method: Probe response: ")
	for name, rec := range map[string]map[string]any{"request": req, "response": resp} {
		if rec["level"] != "info" {
			t.Errorf("%s record level = %v, want info", name, rec["level"])
		}
		if rec["driver"] != label || rec["method"] != "Probe" {
			t.Errorf("%s record attributes driver=%v method=%v, want %q and Probe", name, rec["driver"], rec["method"], label)
		}
	}
}

// TestPipelineLockKeysRecordIsDebug covers request-pipeline "Operation lock in the chain": the
// keys are logged at debug, before the lock is tried, so a held key still produces the record.
func TestPipelineLockKeysRecordIsDebug(t *testing.T) {
	ctrl := &testController{deleteVolume: func(context.Context, *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
		return &csi.DeleteVolumeResponse{}, nil
	}}
	r := start(t, Config{Controller: true, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl}})
	release, err := r.locker.TryLock(context.Background(), "volume_id_v1")
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	_, err = csiController(t, r).DeleteVolume(callCtx(t), &csi.DeleteVolumeRequest{VolumeId: "v1"})
	wantCode(t, "DeleteVolume while key held", err, codes.Aborted, `["volume_id_v1"]`)

	rec := r.logs.record(t, `operation lock keys: ["volume_id_v1"]`)
	if rec["level"] != "debug" {
		t.Errorf("operation lock keys record level = %v, want debug", rec["level"])
	}
	if rec["message"] != `operation lock keys: ["volume_id_v1"]` {
		t.Errorf("operation lock keys message = %q, want exactly the JSON array", fmt.Sprint(rec["message"]))
	}
	if strings.Contains(r.logs.String(), "new response") {
		t.Errorf("logs hold a response line for an aborted call: %s", r.logs.String())
	}
}

func csiIdentity(t *testing.T, r *running) csi.IdentityClient {
	t.Helper()
	return csi.NewIdentityClient(r.conn(t))
}

func csiController(t *testing.T, r *running) csi.ControllerClient {
	t.Helper()
	return csi.NewControllerClient(r.conn(t))
}
