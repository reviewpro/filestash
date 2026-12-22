package plg_backend_sftp

import (
	"testing"

	. "github.com/mickael-kerjean/filestash/server/common"
)

func TestIsAllowedTargetWithoutPinAllowsEveryHost(t *testing.T) {
	t.Setenv(allowedTargetsEnv, "")
	if !isAllowedTarget("anything.example", "2222") {
		t.Fatal("refused while no host is pinned")
	}
}

func TestIsAllowedTargetMatchesHostAndPort(t *testing.T) {
	t.Setenv(allowedTargetsEnv, " SFTP.qa1.reviewpro.com , backup.example:2022")
	cases := []struct {
		host, port string
		want       bool
	}{
		{"sftp.qa1.reviewpro.com", "", true},
		{"sftp.qa1.reviewpro.com", "22", true},
		{"SFTP.QA1.REVIEWPRO.COM", "22", true},
		{"sftp.qa1.reviewpro.com", "2222", false},
		{"backup.example", "2022", true},
		{"backup.example", "22", false},
		{"attacker.example", "22", false},
		{"", "", false},
	}
	for _, c := range cases {
		if got := isAllowedTarget(c.host, c.port); got != c.want {
			t.Errorf("isAllowedTarget(%q, %q) = %v, want %v", c.host, c.port, got, c.want)
		}
	}
}

// Regression test for the SSH/SFTP relay: with the destination pinned, a session for another
// host is refused before any connection is attempted.
func TestInitRefusesHostOutsideThePin(t *testing.T) {
	t.Setenv(allowedTargetsEnv, "sftp.qa1.reviewpro.com")
	_, err := Sftp{}.Init(map[string]string{
		"hostname": "attacker.invalid",
		"port":     "2222",
		"username": "u",
		"password": "p",
	}, &App{Session: map[string]string{}})
	if err != ErrNotAllowed {
		t.Fatalf("err = %v, want ErrNotAllowed", err)
	}
}
