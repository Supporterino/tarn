package filesystem

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

// scenario: lsblk output parsing
func TestParseLsblk(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		input   string
		want    []BlockDevice
		wantErr bool
	}{
		{
			name:    "recorded util-linux output: disk with two partitions",
			fixture: "lsblk-abJO-sdb.json",
			want: []BlockDevice{{
				Name: "sdb", KName: "sdb", Path: "/dev/sdb", MajMin: "8:16", Type: "disk", PtType: "gpt",
				Size: 10737418240,
				Children: []BlockDevice{
					{Name: "sdb1", KName: "sdb1", Path: "/dev/sdb1", MajMin: "8:17", PKName: "sdb", Type: "part", FsType: "ext4", PtType: "gpt", Size: 5367660544},
					{Name: "sdb2", KName: "sdb2", Path: "/dev/sdb2", MajMin: "8:18", PKName: "sdb", Type: "part", FsType: "xfs", PtType: "gpt", Size: 5366611968},
				},
			}},
		},
		{
			name:    "iscsi disk",
			fixture: "lsblk-abJO-iscsi.json",
			want: []BlockDevice{{
				Name: "sdc", KName: "sdc", Path: "/dev/sdc", MajMin: "8:32", Type: "disk", Tran: "iscsi",
				FsType: "ext4", Size: 5368709120,
			}},
		},
		{
			name:    "nvme namespace",
			fixture: "lsblk-abJO-nvme.json",
			want: []BlockDevice{{
				Name: "nvme0n1", KName: "nvme0n1", Path: "/dev/nvme0n1", MajMin: "259:0", Type: "disk", Tran: "nvme",
				FsType: "xfs", Size: 10737418240,
			}},
		},
		{
			name:    "flat list keeps every device at top level",
			fixture: "lsblk-ablJO.json",
			want: []BlockDevice{
				{Name: "loop0", KName: "loop0", Path: "/dev/loop0", MajMin: "7:0", Type: "loop", FsType: "xfs", Size: 1073741824},
				{Name: "loop1", KName: "loop1", Path: "/dev/loop1", MajMin: "7:1", Type: "loop"},
				{Name: "vda", KName: "vda", Path: "/dev/vda", MajMin: "252:0", Type: "disk", PtType: "gpt", Size: 21474836480},
				{Name: "vda1", KName: "vda1", Path: "/dev/vda1", MajMin: "252:1", PKName: "vda", Type: "part", FsType: "vfat", PtType: "gpt", Size: 536870912},
				{Name: "vda2", KName: "vda2", Path: "/dev/vda2", MajMin: "252:2", PKName: "vda", Type: "part", FsType: "ext4", PtType: "gpt", Size: 20935868416},
			},
		},
		{
			name:  "size as string and null fields",
			input: `{"blockdevices":[{"name":"loop0","kname":"loop0","path":"/dev/loop0","size":"1048576","fstype":null,"pkname":null,"type":"loop"}]}`,
			want:  []BlockDevice{{Name: "loop0", KName: "loop0", Path: "/dev/loop0", Type: "loop", Size: 1048576}},
		},
		{
			name:  "size as number and null size",
			input: `{"blockdevices":[{"name":"a","size":2048},{"name":"b","size":null}]}`,
			want:  []BlockDevice{{Name: "a", Size: 2048}, {Name: "b"}},
		},
		{
			name:  "invalid UTF-8 in label and model is accepted",
			input: "{\"blockdevices\":[{\"name\":\"sda\",\"label\":\"caf\xe9\",\"model\":\"\xff\",\"size\":512}]}",
			want:  []BlockDevice{{Name: "sda", Size: 512}},
		},
		{
			name:  "no devices",
			input: `{"blockdevices":[]}`,
		},
		{name: "invalid JSON", input: `{"blockdevices":[`, wantErr: true},
		{name: "empty input", input: ``, wantErr: true},
		{name: "non-numeric size string", input: `{"blockdevices":[{"name":"a","size":"big"}]}`, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.input)
			if tc.fixture != "" {
				data = readFixture(t, tc.fixture)
			}
			got, err := ParseLsblk(data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseLsblk(%s) error = %v, wantErr %v", tc.name, err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ParseLsblk(%s) mismatch (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}

// scenario: blkid export parsing
func TestParseBlkidExport(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		input   string
		want    map[string]string
	}{
		{
			name:    "recorded ext4 partition",
			fixture: "blkid-p-o-export-ext4-part.txt",
			want: map[string]string{
				"devname":           "/dev/sdb1",
				"uuid":              "0b1f2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d",
				"block_size":        "4096",
				"type":              "ext4",
				"usage":             "filesystem",
				"part_entry_scheme": "gpt",
				"part_entry_uuid":   "e9a1c0de-8f5b-4d27-a1b3-6c7d8e9f0a11",
				"part_entry_type":   "0fc63daf-8483-4772-8e79-3d69d8477de4",
				"part_entry_number": "1",
				"part_entry_offset": "2048",
				"part_entry_size":   "10483712",
				"part_entry_disk":   "8:16",
			},
		},
		{
			name:    "recorded ext4 device",
			fixture: "blkid-p-o-export-ext4.txt",
			want: map[string]string{
				"devname": "/dev/loop0", "uuid": "4d5e6f70-8192-4a3b-b4c5-d6e7f8091a2b",
				"block_size": "4096", "type": "ext4", "usage": "filesystem",
			},
		},
		{
			name:    "recorded xfs device",
			fixture: "blkid-p-o-export-xfs.txt",
			want: map[string]string{
				"devname": "/dev/loop0", "uuid": "2f1e0d0c-0b0a-4908-8706-050403020100",
				"block_size": "512", "type": "xfs", "usage": "filesystem",
			},
		},
		{name: "value containing equals sign is cut", input: "LABEL=a=b\n", want: map[string]string{"label": "a"}},
		{name: "empty lines skipped", input: "\nTYPE=xfs\n\n\nUSAGE=filesystem\n\n", want: map[string]string{"type": "xfs", "usage": "filesystem"}},
		{name: "line without equals sign", input: "TYPE\n", want: map[string]string{"type": ""}},
		{name: "empty input", input: "", want: map[string]string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.input)
			if tc.fixture != "" {
				data = readFixture(t, tc.fixture)
			}
			if diff := cmp.Diff(tc.want, ParseBlkidExport(data)); diff != "" {
				t.Errorf("ParseBlkidExport(%s) mismatch (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}

func ExampleParseBlkidExport() {
	props := ParseBlkidExport([]byte("DEVNAME=/dev/sdb1\nTYPE=ext4\n"))
	fmt.Println(props["devname"], props["type"])
	// Output: /dev/sdb1 ext4
}

// scenario: inode statistics parsing
func TestParseDfInodes(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		input   string
		want    InodeInfo
		wantErr bool
	}{
		{
			name:    "recorded ext4 output",
			fixture: "df-i-ext4.txt",
			want:    InodeInfo{Device: "/dev/loop0", MountPath: "/mnt/v", InodesTotal: 65536, InodesUsed: 11, InodesFree: 65525},
		},
		{
			name:    "recorded nfs output without inode counts",
			fixture: "df-i-nfs.txt",
			want:    InodeInfo{Device: "192.168.1.10:/export/data", MountPath: "/mnt/nfs"},
		},
		{
			name:  "filesystem without inodes",
			input: "Filesystem Inodes IUsed IFree IUse% Mounted on\nserver:/export  -  -  -  -  /mnt/nfs\n",
			want:  InodeInfo{Device: "server:/export", MountPath: "/mnt/nfs"},
		},
		{
			name:  "missing mount path field",
			input: "h\n/dev/sda1  10  4  6\n",
			want:  InodeInfo{Device: "/dev/sda1", InodesTotal: 10, InodesUsed: 4, InodesFree: 6},
		},
		{name: "one line only", input: "Filesystem Inodes IUsed IFree IUse% Mounted on", wantErr: true},
		{name: "header and blank line", input: "Filesystem Inodes IUsed IFree IUse% Mounted on\n", wantErr: true},
		{name: "empty input", input: "", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.input)
			if tc.fixture != "" {
				data = readFixture(t, tc.fixture)
			}
			got, err := ParseDfInodes(data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseDfInodes(%s) error = %v, wantErr %v", tc.name, err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ParseDfInodes(%s) mismatch (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}

// scenario: xfs_info output parsing
// scenario: xfs_info errors (parser part)
func TestParseXfsInfo(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		input   string
		want    XfsInfo
		wantErr bool
	}{
		{
			name:    "recorded xfsprogs output",
			fixture: "xfs_info-loop.txt",
			want: XfsInfo{
				Device: "/dev/loop0", InodeSize: 512, AgCount: 4, AgSize: 65536, SectorSize: 512,
				BlockSize: 4096, DataBlocks: 262144, LogBlocks: 16384,
			},
		},
		{
			name: "continuation lines keep their section",
			input: "meta-data=/dev/sdb isize=512 agcount=4, agsize=65536 blks\n" +
				"         =   sectsz=512   attr=2\n" +
				"data     =   bsize=4096   blocks=262144, imaxpct=25\n" +
				"log      =internal log   bsize=4096   blocks=16384, version=2\n",
			want: XfsInfo{
				Device: "/dev/sdb", InodeSize: 512, AgCount: 4, AgSize: 65536, SectorSize: 512,
				BlockSize: 4096, DataBlocks: 262144, LogBlocks: 16384,
			},
		},
		{
			name:  "log sectsz and other sections do not override meta-data",
			input: "meta-data=/dev/sdb isize=256 sectsz=4096\ndata =  bsize=4096 blocks=10\nnaming =version 2 bsize=8192\nlog =internal log bsize=512 blocks=5\n  = sectsz=512\n",
			want:  XfsInfo{Device: "/dev/sdb", InodeSize: 256, SectorSize: 4096, BlockSize: 4096, DataBlocks: 10, LogBlocks: 5},
		},
		{
			name:  "optional fields missing stay zero",
			input: "data = bsize=4096 blocks=100\n",
			want:  XfsInfo{BlockSize: 4096, DataBlocks: 100},
		},
		{name: "not xfs_info output", input: "xfs_info: /mnt/v is not a mounted XFS filesystem\n", wantErr: true},
		{name: "empty input", input: "", wantErr: true},
		{name: "data without bsize", input: "data = blocks=100\n", wantErr: true},
		{name: "data without blocks", input: "data = bsize=4096\n", wantErr: true},
		{name: "non-numeric field", input: "data     =   bsize=4k   blocks=262144\n", wantErr: true},
		{name: "non-numeric optional field", input: "meta-data=/dev/sdb isize=big\ndata = bsize=4096 blocks=1\n", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.input)
			if tc.fixture != "" {
				data = readFixture(t, tc.fixture)
			}
			got, err := ParseXfsInfo(data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseXfsInfo(%s) error = %v, wantErr %v", tc.name, err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ParseXfsInfo(%s) mismatch (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}
