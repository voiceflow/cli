package cli

import (
	"fmt"
	"net"
	"os"
	"time"

	"github.com/spf13/cobra"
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
