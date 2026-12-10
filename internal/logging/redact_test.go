package logging

import (
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestRedact(t *testing.T) {
	tests := []struct {
		name     string
		in       any
		want     string   // exact output when non-empty
		contains []string // substrings that must be present
		absent   []string // substrings that must not be present
	}{
		{
			name:     "plain secrets field",
			in:       &csi.CreateVolumeRequest{Name: "n", Secrets: map[string]string{"k": "s3cr3t"}},
			contains: []string{`"name":"n"`},
			absent:   []string{"s3cr3t"},
		},
		{
			name:     "node stage secrets",
			in:       &csi.NodeStageVolumeRequest{VolumeId: "v1", Secrets: map[string]string{"password": "hunter2"}},
			contains: []string{`"volume_id":"v1"`, `"secrets":"redacted"`},
			absent:   []string{"hunter2"},
		},
		{
			name: "custom field containing secret",
			in:   map[string]any{"custom_secret_field": "x-token-9", "name": "n"},
			want: `{"custom_secret_field":"redacted","name":"n"}`,
		},
		{
			name: "no html escaping",
			in:   map[string]any{"a": "<&>"},
			want: `{"a":"<&>"}`,
		},
		{
			name: "empty request",
			in:   &csi.ProbeRequest{},
			want: `{}`,
		},
		{
			name:     "response message",
			in:       &csi.ProbeResponse{Ready: wrapperspb.Bool(true)},
			contains: []string{"ready"},
		},
		{
			name: "unloggable value hides input",
			in:   map[string]any{"secret": make(chan int)},
			want: unloggable,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Redact(tc.in)
			if tc.want != "" && got != tc.want {
				t.Errorf("Redact(%s) = %s, want %s", tc.name, got, tc.want)
			}
			for _, s := range tc.contains {
				if !strings.Contains(got, s) {
					t.Errorf("Redact(%s) = %s, want it to contain %s", tc.name, got, s)
				}
			}
			for _, s := range tc.absent {
				if strings.Contains(got, s) {
					t.Errorf("Redact(%s) = %s, must not contain %s", tc.name, got, s)
				}
			}
		})
	}
}
