package lima_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

func TestSSHQuote(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: "''"},
		{name: "space", in: "a b", want: "'a b'"},
		{name: "single quote", in: "it's", want: `'it'\''s'`},
		{name: "multiple single quotes", in: "a'b'c", want: `'a'\''b'\''c'`},
		{name: "dollar expansion", in: "$HOME", want: "'$HOME'"},
		{name: "double quote", in: `a"b`, want: `'a"b'`},
		{name: "newline", in: "a\nb", want: "'a\nb'"},
		{name: "semicolon", in: "; rm -rf /", want: "'; rm -rf /'"},
		{name: "command substitution", in: "$(x)", want: "'$(x)'"},
		{name: "backticks", in: "`x`", want: "'`x`'"},
		{name: "glob", in: "a*b", want: "'a*b'"},
		{name: "pipe", in: "a|b", want: "'a|b'"},
		{name: "ampersand", in: "a&b", want: "'a&b'"},
		{name: "backslash", in: `a\b`, want: `'a\b'`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := lima.SSHQuote(test.in)
			if got != test.want {
				t.Errorf("SSHQuote(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}

func TestNewSSHTransportTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		user    string
		target  string
		want    string
		wantErr error
	}{
		{name: "plain host", user: "", target: testRemoteHost, want: testRemoteHost, wantErr: nil},
		{name: "user prepended", user: "u", target: testRemoteHost, want: "u@" + testRemoteHost, wantErr: nil},
		{
			name:    "user conflicts with user@host target",
			user:    "u",
			target:  "u2@" + testRemoteHost,
			want:    "",
			wantErr: lima.ErrSSHUserTargetConflict,
		},
		{name: "empty target", user: "", target: "", want: "", wantErr: lima.ErrSSHTargetRequired},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			opts := testSSHTransportOptions()
			opts.User = test.user
			opts.Target = test.target

			transport, err := lima.NewSSHTransport(opts)

			if test.wantErr != nil {
				if err == nil {
					t.Fatalf("NewSSHTransport() error = nil, want %v", test.wantErr)
				}

				if !errors.Is(err, test.wantErr) {
					t.Errorf("NewSSHTransport() error = %v, want %v", err, test.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("NewSSHTransport() error = %v", err)
			}

			if got := lima.SSHTransportTarget(transport); got != test.want {
				t.Errorf("target = %q, want %q", got, test.want)
			}
		})
	}
}

func TestNewSSHTransportUserConflictMessage(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testSSHTransportOptions()
	opts.User = "alice"
	opts.Target = "bob@" + testRemoteHost

	_, err := lima.NewSSHTransport(opts)
	if err == nil {
		t.Fatal("NewSSHTransport() error = nil, want conflict error")
	}

	if !errors.Is(err, lima.ErrSSHUserTargetConflict) {
		t.Errorf("NewSSHTransport() error = %v, want ErrSSHUserTargetConflict", err)
	}

	for _, want := range []string{"alice", "bob@" + testRemoteHost} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("NewSSHTransport() error = %q, want it to contain %q", err.Error(), want)
		}
	}
}

func TestNewSSHTransportDefaults(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testSSHTransportOptions()
	opts.Target = testRemoteHost

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	if got := lima.SSHTransportSSHPath(transport); got != "ssh" {
		t.Errorf("sshPath = %q, want %q", got, "ssh")
	}

	if got := lima.SSHTransportWaitDelay(transport); got != lima.LimactlWaitDelay {
		t.Errorf("waitDelay = %v, want %v", got, lima.LimactlWaitDelay)
	}
}

func TestNewSSHTransportExplicitSSHPath(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	opts := testSSHTransportOptions()
	opts.Target = testRemoteHost
	opts.SSHPath = "/opt/custom/bin/ssh"
	opts.WaitDelay = 5 * time.Second

	transport, err := lima.NewSSHTransport(opts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	if got := lima.SSHTransportSSHPath(transport); got != "/opt/custom/bin/ssh" {
		t.Errorf("sshPath = %q, want %q", got, "/opt/custom/bin/ssh")
	}

	if got := lima.SSHTransportWaitDelay(transport); got != 5*time.Second {
		t.Errorf("waitDelay = %v, want %v", got, 5*time.Second)
	}
}
