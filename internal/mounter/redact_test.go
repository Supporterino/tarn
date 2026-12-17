package mounter

import "testing"

// scenario: mount command logging with password redaction
func TestRedactPasswords(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{
			"unquoted value",
			"mount -t cifs -o username=u,password=s3cr3t,vers=3.0 //srv/share /mnt/s",
			"mount -t cifs -o username=u,password=redacted,vers=3.0 //srv/share /mnt/s",
		},
		{"quoted value with comma and space, case-insensitive", `-o PASSWORD="a,b c",uid=0`, `-o PASSWORD=redacted,uid=0`},
		{"single quoted", `password='x y'`, `password=redacted`},
		{"two passwords", `password=a password=b`, `password=redacted password=redacted`},
		{"empty before comma", `password=,x`, `password=,x`},
		{"empty before space", `password= x`, `password= x`},
		{"empty at end", `password=`, `password=`},
		{"prefix text", `mypassword=x`, `mypassword=redacted`},
		{"escaped quote", `password="a\"b",x`, `password=redacted,x`},
		{"unterminated quote", `password="abc def`, `password=redacted def`},
		{"unterminated after escaped quote", `password="a\"b c`, `password=redactedb c`},
		{"quote not closed across a line break", "password=\"a\nb\" c", "password=redacted\nb\" c"},
		{"no password", `mount -t nfs srv:/x /mnt`, `mount -t nfs srv:/x /mnt`},
		{"empty input", ``, ``},
		{"non-ASCII value", `password=pässwörd,x`, `password=redacted,x`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactPasswords(tc.in); got != tc.want {
				t.Errorf("redactPasswords(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
