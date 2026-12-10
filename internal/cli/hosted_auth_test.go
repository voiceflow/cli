package cli

import (
	"bytes"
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
