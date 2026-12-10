package cli

import (
	"fmt"
	"net"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/voiceflow/cli/internal/config"
)

// A hosted terminal delegates browser authorization to its owning host. The
// private socket carries intent only; credentials never enter terminal output.
// Standalone CLI execution retains its normal OAuth and keychain behavior.
func addHostedAuth(root *cobra.Command) {
	path := os.Getenv("VF_HOSTED_AUTH_SOCKET")
	if path == "" {
		return
	}
	for _, action := range []string{"login", "signup", "logout"} {
		cmd, _, err := root.Find([]string{"auth", action})
		if err != nil || cmd == nil {
			continue
		}
		action := action
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			for _, flag := range []string{"token", "manual"} {
				if cmd.Flags().Changed(flag) {
					return fmt.Errorf("use browser sign-in in this hosted shell: vf auth login")
				}
			}
			conn, err := net.DialTimeout("unixgram", path, time.Second)
			if err != nil {
				return fmt.Errorf("browser authorization is unavailable: %w", err)
			}
			defer conn.Close()
			if _, err = fmt.Fprint(conn, action); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Continue in your browser to complete authentication.")
			return err
		}
	}
}

// The host renders its sign-in button in place of the composer. No prompt or
// command reader exists while this gate is active. The host atomically replaces
// the private credential file after verifying OAuth; no network polling occurs.
func waitHostedAuthentication(cmd *cobra.Command) error {
	if os.Getenv("VF_HOSTED_AUTH_REQUIRED") != "1" || signInState(cmd).signed {
		return nil
	}
	if _, err := fmt.Fprint(cmd.OutOrStdout(), "\x1b[?25l"); err != nil {
		return err
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-cmd.Context().Done():
			return cmd.Context().Err()
		case <-ticker.C:
			config.Reset()
			if err := config.Init("vf", "VF"); err != nil {
				return err
			}
			if signInState(cmd).signed {
				return nil
			}
		}
	}
}
