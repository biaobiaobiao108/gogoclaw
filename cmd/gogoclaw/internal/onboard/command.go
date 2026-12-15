package onboard

import (
	"github.com/spf13/cobra"

	gogoclaw "github.com/biaobiaobiao108/gogoclaw"
)

var embeddedFiles = gogoclaw.OnboardWorkspace

// NewOnboardCommand is the unattended container bootstrap entrypoint. User
// configuration is performed in the Web console, so this command never reads
// from a terminal.
func NewOnboardCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "onboard",
		Short:  "Bootstrap missing configuration for container startup",
		Args:   cobra.NoArgs,
		Hidden: true,
		RunE: func(*cobra.Command, []string) error {
			return bootstrap()
		},
	}
}
