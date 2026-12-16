package sshexec

import (
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestRemoteLine(t *testing.T) {
	tests := []struct {
		name     string
		sudoPath string
		cmd      command.Cmd
		want     string
	}{
		{"plain", "", command.Cmd{Name: "zfs", Args: []string{"list"}}, "zfs list"},
		{"args quoted", "", command.Cmd{Name: "echo", Args: []string{"a b", "it's", ""}}, `echo 'a b' 'it'\''s' ''`},
		{"sudo", "", command.Cmd{Name: "zfs", Sudo: true}, "sudo -n zfs"},
		{"custom sudo path", "/usr/local/bin/doas", command.Cmd{Name: "zfs", Sudo: true}, "/usr/local/bin/doas -n zfs"},
		{"env", "", command.Cmd{Name: "zfs", Env: []string{"LANG=C", "X=a b"}}, "env LANG=C 'X=a b' zfs"},
		{"dir", "", command.Cmd{Name: "ls", Dir: "/tmp/x y"}, "cd '/tmp/x y' && ls"},
		{
			"sudo env dir args", "",
			command.Cmd{Name: "zfs", Args: []string{"list", "a b"}, Sudo: true, Env: []string{"LANG=C"}, Dir: "/tmp/x y"},
			"cd '/tmp/x y' && sudo -n env LANG=C zfs list 'a b'",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { // scenario: Remote command line
			if got := remoteLine(tc.sudoPath, tc.cmd); got != tc.want {
				t.Errorf("remoteLine(%q, %+v) = %q, want %q", tc.sudoPath, tc.cmd, got, tc.want)
			}
		})
	}
}

func TestValidateCmd(t *testing.T) {
	tests := []struct {
		name    string
		cmd     command.Cmd
		wantErr bool
	}{
		{"ok", command.Cmd{Name: "zfs", Args: []string{"list"}, Env: []string{"LANG=C", "_A1=", "a=b=c"}, Dir: "/x"}, false},
		{"env digit first", command.Cmd{Name: "zfs", Env: []string{"1BAD=x"}}, true},
		{"env empty name", command.Cmd{Name: "zfs", Env: []string{"=x"}}, true},
		{"env dash", command.Cmd{Name: "zfs", Env: []string{"A-B=x"}}, true},
		{"env no equals", command.Cmd{Name: "zfs", Env: []string{"NOVALUE"}}, true},
		{"NUL in name", command.Cmd{Name: "zf\x00s"}, true},
		{"NUL in arg", command.Cmd{Name: "zfs", Args: []string{"a\x00b"}}, true},
		{"NUL in env", command.Cmd{Name: "zfs", Env: []string{"A=b\x00"}}, true},
		{"NUL in dir", command.Cmd{Name: "zfs", Dir: "/x\x00"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { // scenario: NUL and Remote command line
			err := validateCmd(tc.cmd)
			if (err != nil) != tc.wantErr {
				t.Errorf("validateCmd(%+v) = %v, wantErr %v", tc.cmd, err, tc.wantErr)
			}
		})
	}
}
