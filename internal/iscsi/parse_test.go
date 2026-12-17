package iscsi

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
)

var update = flag.Bool("update", false, "rewrite the .golden.json files")

// readFixture returns testdata/name without its first line, the version comment.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	_, rest, ok := bytes.Cut(data, []byte("\n"))
	if !ok {
		t.Fatalf("fixture %s has no version comment line", name)
	}
	return rest
}

// Ported from src/utils/iscsi.js listInterfaces.
func TestParseIfaceList(t *testing.T) {
	tests := []struct {
		name    string
		in      []byte
		want    []Interface
		wantErr bool
	}{
		// scenario: Recorded iface list
		{"recorded", readFixture(t, "iface-show.txt"), []Interface{
			{Name: "default", Transport: "tcp"},
			{Name: "iser", Transport: "iser"},
		}, false},
		{"values", []byte("eth0 tcp,00:11:22:33:44:55,10.0.0.5,eth0,iqn.x:init\n"), []Interface{
			{Name: "eth0", Transport: "tcp", HWAddress: "00:11:22:33:44:55", IPAddress: "10.0.0.5", NetIfaceName: "eth0", InitiatorName: "iqn.x:init"},
		}, false},
		{"empty", []byte(" \n"), nil, false},
		{"malformed", []byte("default\n"), nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseIfaceList(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseIfaceList(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ParseIfaceList(%q) mismatch (-want +got):\n%s", tc.in, diff)
			}
		})
	}
}

// Ported from src/utils/iscsi.js showInterface.
func TestParseIfaceShow(t *testing.T) {
	t.Run("recorded", func(t *testing.T) { // scenario: Recorded iface detail
		got := ParseIfaceShow(readFixture(t, "iface-show-default.txt"))
		if v, ok := got["iface.iscsi_ifacename"]; !ok || v != "default" {
			t.Errorf("iface.iscsi_ifacename = %q, %v, want default", v, ok)
		}
		if v, ok := got["iface.hwaddress"]; !ok || v != "" {
			t.Errorf("iface.hwaddress = %q, %v, want empty string present", v, ok)
		}
		if v, ok := got["iface.transport_name"]; !ok || v != "tcp" {
			t.Errorf("iface.transport_name = %q, %v, want tcp", v, ok)
		}
		for k := range got {
			if k == "" || k[0] == '#' {
				t.Errorf("ParseIfaceShow has comment key %q", k)
			}
		}
	})
	t.Run("line without equals is skipped", func(t *testing.T) {
		got := ParseIfaceShow([]byte("iface.a = 1\nnot a record\n\niface.b = <empty>\n"))
		want := map[string]string{"iface.a": "1", "iface.b": ""}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("ParseIfaceShow mismatch (-want +got):\n%s", diff)
		}
	})
}

// Ported from src/utils/iscsi.js getSessions.
func TestParseSessions(t *testing.T) {
	tests := []struct {
		name    string
		in      []byte
		want    []Session
		wantErr bool
	}{
		// scenario: Recorded sessions incl. IPv6
		{"recorded incl IPv6", readFixture(t, "session.txt"), []Session{
			{Protocol: "tcp", ID: 1, Portal: "10.0.0.1:3260", TargetPortalGroupTag: "1", IQN: "iqn.x:v1"},
			{Protocol: "tcp", ID: 3, Portal: "[fd00::1]:3260", TargetPortalGroupTag: "1", IQN: "iqn.x:v2"},
		}, false},
		{"empty", nil, nil, false},
		{"too few fields", []byte("tcp: [1]\n"), nil, true},
		{"bad id", []byte("tcp: [x] 10.0.0.1:3260,1 iqn.x:v1\n"), nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseSessions(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseSessions(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ParseSessions(%q) mismatch (-want +got):\n%s", tc.in, diff)
			}
		})
	}
}

// Ported from src/utils/iscsi.js discoverTargets.
func TestParseDiscovery(t *testing.T) {
	tests := []struct {
		name    string
		in      []byte
		want    []Target
		wantErr bool
	}{
		// scenario: DiscoverTargets parsing
		{"recorded", readFixture(t, "discovery.txt"), []Target{
			{Portal: "10.0.0.1:3260", TPGT: "1", IQN: "iqn.2005-10.org.freenas.ctl", Target: "vol1"},
		}, false},
		// Upstream keeps only the segment between the first and second colon.
		{"two colons", []byte("10.0.0.1:3260,2 iqn.x:a:b\n"), []Target{
			{Portal: "10.0.0.1:3260", TPGT: "2", IQN: "iqn.x", Target: "a"},
		}, false},
		{"empty", nil, nil, false},
		{"no name", []byte("10.0.0.1:3260,1\n"), nil, true},
		{"no tpgt", []byte("10.0.0.1:3260 iqn.x:a\n"), nil, true},
		{"no colon in name", []byte("10.0.0.1:3260,1 iqn.x\n"), nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseDiscovery(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseDiscovery(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ParseDiscovery(%q) mismatch (-want +got):\n%s", tc.in, diff)
			}
		})
	}
}

// Ported from src/utils/iscsi.js getSessionsDetails.
func TestParseSessionsDetails(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		if got := ParseSessionsDetails(nil); len(got) != 0 {
			t.Errorf("ParseSessionsDetails(nil) = %v, want none", got)
		}
	})

	t.Run("grouping two sessions of one target", func(t *testing.T) { // scenario: Two sessions of one target
		got := ParseSessionsDetails(readFixture(t, "session-P3-multipath.txt"))
		if len(got) != 2 {
			t.Fatalf("ParseSessionsDetails(multipath) = %d sessions, want 2", len(got))
		}
		for i, portal := range []string{"10.0.0.1:3260,1", "10.0.0.2:3260,1"} {
			if got[i].Target() != "iqn.x:v1" {
				t.Errorf("session %d Target() = %q, want iqn.x:v1", i, got[i].Target())
			}
			if got[i].PersistentPortal() != portal {
				t.Errorf("session %d PersistentPortal() = %q, want %q", i, got[i].PersistentPortal(), portal)
			}
		}
		if disks := []string{got[0].AttachedDisks()[0], got[1].AttachedDisks()[0]}; !slices.Equal(disks, []string{"sdb", "sdc"}) {
			t.Errorf("attached disks = %v, want [sdb sdc]", disks)
		}
	})

	t.Run("sections and devices", func(t *testing.T) { // scenario: Attached disk parsed
		got := ParseSessionsDetails(readFixture(t, "session-P3.txt"))
		if len(got) != 1 {
			t.Fatalf("ParseSessionsDetails(P3) = %d sessions, want 1", len(got))
		}
		s := got[0]
		wantHost := &SCSIHost{Number: "2", State: "running", Devices: []SCSIDevice{
			{Channel: "00", ID: "0", LUN: "0", AttachedSCSIDisk: "sdb", State: "running"},
		}}
		if diff := cmp.Diff(wantHost, s.Host); diff != "" {
			t.Errorf("Host mismatch (-want +got):\n%s", diff)
		}
		wantParams := map[string]string{
			"header_digest": "None", "data_digest": "None",
			"max_recv_data_segment_length": "262144", "max_xmit_data_segment_length": "131072",
			"first_burst_length": "131072", "max_burst_length": "16776192",
			"immediate_data": "Yes", "initial_r2_t": "Yes", "max_outstanding_r2_t": "1", // upstream snake-cases the capital T
		}
		if diff := cmp.Diff(wantParams, s.Sections["negotiated_iscsi_params"]); diff != "" {
			t.Errorf("negotiated_iscsi_params mismatch (-want +got):\n%s", diff)
		}
		// Upstream quirk: SID and the state lines follow the Interface section.
		if got := s.Sections["interface"]["sid"]; got != "2" {
			t.Errorf(`Sections["interface"]["sid"] = %q, want 2`, got)
		}
		if got := s.Fields["target"]; got != "iqn.x:v1" {
			t.Errorf(`Fields["target"] = %q, want iqn.x:v1 (without "(non-flash)")`, got)
		}
		if got := s.Fields["current_portal"]; got != "10.0.0.1:3260,1" {
			t.Errorf(`Fields["current_portal"] = %q, want 10.0.0.1:3260,1`, got)
		}
		if got := s.Sections["timeouts"]["recovery_timeout"]; got != "120" {
			t.Errorf(`Sections["timeouts"]["recovery_timeout"] = %q, want 120`, got)
		}
	})

	t.Run("two LUNs", func(t *testing.T) {
		got := ParseSessionsDetails(readFixture(t, "session-P3-two-luns.txt"))
		if len(got) != 1 {
			t.Fatalf("ParseSessionsDetails(two-luns) = %d sessions, want 1", len(got))
		}
		if disks := got[0].AttachedDisks(); !slices.Equal(disks, []string{"sdb", "sdc"}) {
			t.Errorf("AttachedDisks() = %v, want [sdb sdc]", disks)
		}
		if lun := got[0].Host.Devices[1].LUN; lun != "1" {
			t.Errorf("second device LUN = %q, want 1", lun)
		}
	})

	t.Run("no host", func(t *testing.T) {
		if disks := (SessionDetails{}).AttachedDisks(); disks != nil {
			t.Errorf("AttachedDisks() with nil Host = %v, want nil", disks)
		}
	})
}

// scenario: Golden parse
func TestParseSessionsDetailsGolden(t *testing.T) {
	for _, name := range []string{"session-P3", "session-P3-multipath", "session-P3-two-luns"} {
		t.Run(name, func(t *testing.T) {
			got := ParseSessionsDetails(readFixture(t, name+".txt"))
			goldenPath := filepath.Join("testdata", name+".golden.json")
			if *update {
				data, err := json.MarshalIndent(got, "", "  ")
				if err != nil {
					t.Fatalf("marshal %s: %v", name, err)
				}
				if err := os.WriteFile(goldenPath, append(data, '\n'), 0o644); err != nil {
					t.Fatalf("write %s: %v", goldenPath, err)
				}
			}
			data, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read %s: %v (run with -update)", goldenPath, err)
			}
			var want []SessionDetails
			if err := json.Unmarshal(data, &want); err != nil {
				t.Fatalf("decode %s: %v", goldenPath, err)
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("ParseSessionsDetails(%s) mismatch (-want +got):\n%s", name, diff)
			}
		})
	}
}
