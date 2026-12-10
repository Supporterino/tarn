package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/logging"
	"github.com/Supporterino/tarn/internal/oplock"
)

// chain holds what the unary interceptors share. Ported from bin/democratic-csi
// requestHandlerProxy.
type chain struct {
	label    string
	log      *slog.Logger
	locker   oplock.Locker
	recorder VolumeContextRecorder
}

// methodName returns the bare RPC name: "/csi.v1.Controller/CreateVolume" gives "CreateVolume".
func methodName(info *grpc.UnaryServerInfo) string {
	return info.FullMethod[strings.LastIndex(info.FullMethod, "/")+1:]
}

// recoverInterceptor turns a panic into codes.Internal. The log interceptor is unwound by the
// panic, so this writes the handler error line itself.
func (c *chain) recoverInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer func() {
		if r := recover(); r != nil {
			method := methodName(info)
			msg := fmt.Sprintf("panic: %v", r)
			c.log.Error(fmt.Sprintf("handler error - driver: %s method: %s error: %s", c.label, method, msg),
				"driver", c.label, "method", method, "stack", string(debug.Stack()))
			resp, err = nil, status.Error(codes.Internal, msg)
		}
	}()
	return handler(ctx, req)
}

// logInterceptor writes the request line, then the response line or one handler error line.
func (c *chain) logInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	method := methodName(info)
	attrs := []any{"driver", c.label, "method", method}
	c.log.Info(fmt.Sprintf("new request - driver: %s method: %s call: {\"request\":%s}", c.label, method, logging.Redact(req)), attrs...)
	resp, err := handler(ctx, req)
	if err != nil {
		c.log.Error(fmt.Sprintf("handler error - driver: %s method: %s error: %s", c.label, method, status.Convert(err).Message()), attrs...)
		return nil, err
	}
	c.log.Info(fmt.Sprintf("new response - driver: %s method: %s response: %s", c.label, method, logging.Redact(resp)), attrs...)
	return resp, nil
}

// lockInterceptor takes the request's operation lock keys for the duration of the call and
// answers codes.Aborted when any is held.
func (c *chain) lockInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	keys := oplock.KeysFor(methodName(info), req)
	if len(keys) == 0 {
		return handler(ctx, req)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(keys); err == nil {
		c.log.Debug("operation lock keys: "+strings.TrimSuffix(buf.String(), "\n"), "driver", c.label, "method", methodName(info))
	}
	release, err := c.locker.TryLock(ctx, keys...)
	if errors.Is(err, oplock.ErrLocked) {
		return nil, oplock.AbortedError(keys)
	}
	if err != nil {
		return nil, err
	}
	defer release()
	return handler(ctx, req)
}

// volumeContextInterceptor records volume_context before NodeStageVolume and NodePublishVolume
// and after a successful CreateVolume.
func (c *chain) volumeContextInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if c.recorder == nil {
		return handler(ctx, req)
	}
	switch r := req.(type) {
	case *csi.NodeStageVolumeRequest:
		if err := c.recorder.Set(ctx, r.GetVolumeId(), r.GetVolumeContext()); err != nil {
			return nil, mapError(err)
		}
	case *csi.NodePublishVolumeRequest:
		if err := c.recorder.Set(ctx, r.GetVolumeId(), r.GetVolumeContext()); err != nil {
			return nil, mapError(err)
		}
	}
	resp, err := handler(ctx, req)
	if err != nil {
		return nil, err
	}
	if r, ok := resp.(*csi.CreateVolumeResponse); ok {
		v := r.GetVolume()
		if err := c.recorder.Set(ctx, v.GetVolumeId(), v.GetVolumeContext()); err != nil {
			return nil, mapError(err)
		}
	}
	return resp, nil
}

// errorMapInterceptor sits next to the handler: status errors pass, anything else becomes
// codes.Internal with the error text.
func (c *chain) errorMapInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	resp, err := handler(ctx, req)
	return resp, mapError(err)
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	// errors.As, not status.FromError: for a wrapped status error FromError would put the
	// wrapper's text ("rpc error: code = ...") in the message; upstream's code and message stay as is.
	var se interface{ GRPCStatus() *status.Status }
	if errors.As(err, &se) {
		return se.GRPCStatus().Err()
	}
	return status.Error(codes.Internal, err.Error())
}
