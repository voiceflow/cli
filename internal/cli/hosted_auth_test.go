package cli

import (
	"bytes"
	"context"
	"errors"
	"github.com/spf13/cobra"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHostedAuthDelegatesIntentWithoutCredentials(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "vf-auth-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "auth.sock")
	socket, err := net.ListenPacket("unixgram", path)
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	t.Setenv("VF_HOSTED_AUTH_SOCKET", path)
	for _, action := range []string{"login", "signup", "logout"} {
		root, err := NewRootCommand()
		if err != nil {
			t.Fatal(err)
		}
		addHostedAuth(root)
		var out bytes.Buffer
		root.SetOut(&out)
		cmd, _, err := root.Find([]string{"auth", action})
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.RunE(cmd, nil); err != nil {
			t.Fatal(err)
		}
		_ = socket.SetReadDeadline(time.Now().Add(time.Second))
		buf := make([]byte, 128)
		n, _, err := socket.ReadFrom(buf)
		if err != nil {
			t.Fatal(err)
		}
		if string(buf[:n]) != action {
			t.Fatalf("intent = %q", buf[:n])
		}
		if out.String() != "Continue in your browser to complete authentication.\n" {
			t.Fatalf("output = %q", out.String())
		}
	}
	root, _ := NewRootCommand()
	addHostedAuth(root)
	cmd, _, _ := root.Find([]string{"auth", "login"})
	if err := cmd.ParseFlags([]string{"--token", "private"}); err != nil {
		t.Fatal(err)
	}
	if cmd.RunE(cmd, nil) == nil {
		t.Fatal("hosted login accepted a token outside browser authorization")
	}
}

func TestHostedAuthenticationWaitsForVerifiedCredentialFile(t *testing.T) {
	home, _ := isolate(t)
	t.Setenv("VF_HOSTED_AUTH_REQUIRED", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var out bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetContext(ctx)
	cmd.SetOut(&out)
	done := make(chan error, 1)
	go func() { done <- waitHostedAuthentication(cmd) }()
	select {
	case err := <-done:
		t.Fatalf("signed-out gate returned before credentials: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	path := filepath.Join(home, ".config", "vf", "config.yaml")
	writeFile(t, path+".next", "security:\n  token: hosted-fixture\n")
	if err := os.Rename(path+".next", path); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if out.String() != "\x1b[?25l" {
		t.Fatalf("gate rendered a composer: %q", out.String())
	}
	if !signInState(cmd).signed {
		t.Fatal("verified credentials were not loaded")
	}
}

func TestHostedAuthenticationGateHonorsCancellationAndDoesNotAffectNativeCLI(t *testing.T) {
	isolate(t)
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := waitHostedAuthentication(cmd); err != nil || out.Len() != 0 {
		t.Fatal("ordinary native startup was gated", err)
	}
	t.Setenv("VF_HOSTED_AUTH_REQUIRED", "1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd.SetContext(ctx)
	if err := waitHostedAuthentication(cmd); !errors.Is(err, context.Canceled) {
		t.Fatalf("gate ignored cancellation: %v", err)
	}
	t.Setenv("VF_TOKEN", "native-fixture")
	out.Reset()
	if err := waitHostedAuthentication(cmd); err != nil || out.Len() != 0 {
		t.Fatal("signed-in startup was gated", err)
	}
}
