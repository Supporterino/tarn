package base

import (
	"context"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

func TestNewIdentityReused(t *testing.T) {
	// scenario: Identity reused
	b, err := New(loadConfig(t, "driver: nfs-client\n"), Options{Identity: IdentityOptions{Name: "org.democratic-csi.nfs", Version: "0.1.0"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.GetPluginInfo(context.Background(), &csi.GetPluginInfoRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetName() != "org.democratic-csi.nfs" || got.GetVendorVersion() != "0.1.0" {
		t.Errorf("GetPluginInfo = %q %q, want org.democratic-csi.nfs 0.1.0", got.GetName(), got.GetVendorVersion())
	}
}

func TestNewAccessModes(t *testing.T) {
	// scenario: Invalid access mode list
	_, err := New(loadConfig(t, "csi:\n  access_modes: SINGLE_NODE_WRITER\n"), Options{})
	if err == nil || !strings.Contains(err.Error(), "csi.access_modes") {
		t.Errorf("New with string access_modes error = %v, want one naming csi.access_modes", err)
	}
	b, err := New(loadConfig(t, "csi:\n  access_modes: [SINGLE_NODE_WRITER]\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !b.accessModesSet || len(b.accessModes) != 1 {
		t.Errorf("New access modes = %v set=%v, want one mode set", b.accessModes, b.accessModesSet)
	}
	b, err = New(loadConfig(t, "driver: x\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if b.accessModesSet {
		t.Error("New without csi.access_modes: accessModesSet = true, want false")
	}
}
