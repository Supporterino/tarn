package mounter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// scenario: findmnt output parsing
func TestParseFindmnt(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want []MountDetails
	}{
		{
			name: "recorded output with sizes",
			in:   readFixture(t, "findmnt-J-mountpoint-avail.json"),
			want: []MountDetails{{
				Source: "/dev/sdb", Target: "/mnt/v", FsType: "xfs",
				Options: "rw,relatime,attr2,inode64,logbufs=8,logbsize=32k,noquota",
				Avail:   1020104704, Size: 1063256064, Used: 43151360,
			}},
		},
		{
			name: "mountpoint without sizes",
			in:   readFixture(t, "findmnt-J-mountpoint.json"),
			want: []MountDetails{{
				Source: "/dev/sdb", Target: "/mnt/v", FsType: "xfs",
				Options: "rw,relatime,attr2,inode64,logbufs=8,logbsize=32k,noquota",
			}},
		},
		{
			name: "source with a bind mount",
			in:   readFixture(t, "findmnt-J-source.json"),
			want: []MountDetails{
				{
					Source: "/dev/loop0", FsType: "ext4", Label: "vol-data", Options: "rw,relatime",
					Target: "/var/lib/kubelet/plugins/kubernetes.io/csi/example/globalmount",
				},
				{
					Source: "/dev/loop0", FsType: "ext4", Label: "vol-data", Options: "rw,relatime",
					Target: "/var/lib/kubelet/pods/0a1b2c3d/volumes/kubernetes.io~csi/pvc-1/mount",
				},
			},
		},
		{
			name: "older util-linux strings and null label",
			in:   []byte(`{"filesystems":[{"source":"/dev/sdb","target":"/mnt/v","fstype":"xfs","label":null,"options":"rw","size":"1073741824"}]}`),
			want: []MountDetails{{Source: "/dev/sdb", Target: "/mnt/v", FsType: "xfs", Options: "rw", Size: 1073741824}},
		},
		{
			name: "string and number sizes mixed, null size",
			in:   []byte(`{"filesystems":[{"source":"a","avail":"5","size":7,"used":null}]}`),
			want: []MountDetails{{Source: "a", Avail: 5, Size: 7}},
		},
		{
			name: "tree output flattened depth first",
			in:   readFixture(t, "findmnt-J-tree.json"),
			want: []MountDetails{
				{Source: "/dev/sda1", Target: "/", FsType: "ext4", Options: "rw,relatime,errors=remount-ro"},
				{Source: "/dev/sdb", Target: "/mnt/v", FsType: "xfs", Label: "data", Options: "rw,relatime,attr2,inode64,noquota"},
				{Source: "/dev/sdb", Target: "/mnt/v/bind", FsType: "xfs", Label: "data", Options: "rw,relatime,attr2,inode64,noquota"},
				{Source: "tmpfs", Target: "/run", FsType: "tmpfs", Options: "rw,nosuid,nodev,size=1618828k,mode=755"},
			},
		},
		{
			name: "tree with one child",
			in:   []byte(`{"filesystems":[{"target":"/","children":[{"target":"/mnt/v"}]}]}`),
			want: []MountDetails{{Target: "/"}, {Target: "/mnt/v"}},
		},
		{name: "no filesystems", in: []byte(`{"filesystems":[]}`), want: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseFindmnt(tc.in)
			if err != nil {
				t.Fatalf("ParseFindmnt() error = %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ParseFindmnt() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestParseFindmntErrors(t *testing.T) {
	for name, in := range map[string]string{
		"invalid JSON":      `{"filesystems":[`,
		"empty input":       ``,
		"non numeric count": `{"filesystems":[{"size":"big"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := ParseFindmnt([]byte(in)); err == nil {
				t.Errorf("ParseFindmnt(%q) = %v, want error", in, got)
			}
		})
	}
}
