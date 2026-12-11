package volumeid

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/tmpl"
)

// scenario: Golden vectors (src/utils/general.js crc8/crc16/crc32/md5)
func TestHashGoldenVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/upstream-golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Vectors []struct {
			Input string `json:"input"`
			MD5   string `json:"md5"`
			CRC8  string `json:"crc8"`
			CRC16 string `json:"crc16"`
			CRC32 string `json:"crc32"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("decode golden file: %v", err)
	}
	if len(golden.Vectors) == 0 {
		t.Fatal("golden file has no vectors")
	}
	for _, v := range golden.Vectors {
		for strategy, want := range map[string]string{"md5": v.MD5, "crc8": v.CRC8, "crc16": v.CRC16, "crc32": v.CRC32} {
			got, err := Hash(strategy, v.Input)
			if err != nil || got != want {
				t.Errorf("Hash(%q, %q) = %q, %v, want %q", strategy, v.Input, got, err, want)
			}
		}
	}
}

// scenario: Empty and non-ASCII input
// scenario: Case-insensitive strategy
func TestHashSpecific(t *testing.T) {
	tests := []struct{ strategy, in, want string }{
		{"md5", "", "d41d8cd98f00b204e9800998ecf8427e"},
		{"crc8", "", "0"},
		{"crc16", "", "0"},
		{"crc32", "", "0"},
		{"crc8", "ünïcødé-volume", "216"},
		{"crc16", "ünïcødé-volume", "18957"},
		{"crc32", "ünïcødé-volume", "543245592"},
		{"MD5", "a", "0cc175b9c0f1b6a831c399e269772661"},
		{"Crc32", "a", "3904355907"},
	}
	for _, tc := range tests {
		if got, err := Hash(tc.strategy, tc.in); err != nil || got != tc.want {
			t.Errorf("Hash(%q, %q) = %q, %v, want %q", tc.strategy, tc.in, got, err, tc.want)
		}
	}
}

// scenario: Unknown strategy
func TestHashUnknownStrategy(t *testing.T) {
	_, err := Hash("Sha1", "a")
	if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != "unkown hash strategy: Sha1" { //nolint:misspell // upstream message
		t.Errorf("Hash(%q, %q) error = %v, want InvalidArgument unkown hash strategy: Sha1", "Sha1", "a", err) //nolint:misspell // upstream message
	}
}

// scenario: Too large
// scenario: UTF-16 length
// scenario: Too small
// scenario: Valid id
// scenario: Valid characters
// scenario: De-duplicated list
// scenario: Non-ASCII characters
// scenario: Leading non-alphanumeric
// (src/driver/index.js getVolumeIdFromCall)
func TestValidate(t *testing.T) {
	long := strings.Repeat("a", 129)
	tests := []struct{ name, id, want string }{
		{"too large", long, "generated volume_id '" + long + "' is too large"},
		{"utf-16 length", strings.Repeat("ü", 64), "generated volume_id '" + strings.Repeat("ü", 64) + "' contains invalid characters: 'ü'"},
		{"too small", "", "generated volume_id '' is too small"},
		{"valid id", "pvc-1_a", ""},
		{"valid characters", "A9_-x", ""},
		{"deduplicated", "ns.name-[1].x[2]", "generated volume_id 'ns.name-[1].x[2]' contains invalid characters: '.[]'"},
		{"non-ascii", "ünïcødé-volume", "generated volume_id 'ünïcødé-volume' contains invalid characters: 'üïøé'"},
		{"leading underscore", "_abc", "generated volume_id '_abc' must begin with alphanumeric character"},
		{"leading dash", "-abc", "generated volume_id '-abc' must begin with alphanumeric character"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.id)
			if tc.want == "" {
				if err != nil {
					t.Errorf("Validate(%q) = %v, want nil", tc.id, err)
				}
				return
			}
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != tc.want {
				t.Errorf("Validate(%q) = %v, want InvalidArgument %q", tc.id, err, tc.want)
			}
		})
	}
}

// scenario: Name required
// scenario: Plain name
// scenario: Template then hash
// scenario: Empty template result
// scenario: Template produces invalid characters
// scenario: Hash rescues an invalid name
// (src/driver/index.js getVolumeIdFromCall)
func TestFromName(t *testing.T) {
	r := tmpl.NewRenderer()
	nsName := map[string]string{"csi.storage.k8s.io/pvc/namespace": "db", "csi.storage.k8s.io/pvc/name": "data-postgres-0"}
	hashed, err := Hash("crc32", "db-data-postgres-0")
	if err != nil {
		t.Fatal(err)
	}
	const pvc = "pvc-8f1b2c3d-4e5f-4a6b-9c7d-0e1f2a3b4c5d"
	tests := []struct {
		name     string
		in       string
		params   map[string]string
		opts     Options
		want     string // id on success, else error message
		wantCode codes.Code
	}{
		{"name required", "", nil, Options{}, "volume name is required", codes.InvalidArgument},
		{"plain name", pvc, nil, Options{}, pvc, codes.OK},
		{"template then hash", "pvc-1", nsName, Options{
			IDTemplate:   "{{ parameters.[csi.storage.k8s.io/pvc/namespace] }}-{{ parameters.[csi.storage.k8s.io/pvc/name] }}",
			HashStrategy: "crc32", Renderer: r,
		}, hashed, codes.OK},
		{"empty template result", "pvc-1", nil, Options{IDTemplate: "{{ parameters.missing }}", Renderer: r},
			"generated volume_id is empty, idTemplate may be invalid", codes.InvalidArgument},
		{"template invalid characters", "pvc-1", nsName, Options{
			IDTemplate: "{{ parameters.[csi.storage.k8s.io/pvc/namespace] }}/{{ name }}", Renderer: r,
		}, "generated volume_id 'db/pvc-1' contains invalid characters: '/'", codes.InvalidArgument},
		{"hash rescues invalid name", "ns-name-[1]", nil, Options{HashStrategy: "md5"}, "b9cb2177fc3ee07dbfd3f8021fd2e706", codes.OK},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := FromName(tc.in, tc.params, tc.opts)
			if tc.wantCode == codes.OK {
				if err != nil || got != tc.want {
					t.Errorf("FromName(%q) = %q, %v, want %q", tc.in, got, err, tc.want)
				}
				return
			}
			if status.Code(err) != tc.wantCode || status.Convert(err).Message() != tc.want {
				t.Errorf("FromName(%q) = %q, %v, want %v %q", tc.in, got, err, tc.wantCode, tc.want)
			}
		})
	}
}
