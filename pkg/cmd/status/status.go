package status

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdStatus returns the top-level "status" command that groups set and list subcommands.
func NewCmdStatus(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status <command>",
		Short: "Manage task statuses",
		Long:  "Set task statuses and list available statuses for a space.",
	}

	cmd.AddCommand(NewCmdSet(f))
	cmd.AddCommand(NewCmdList(f))
	cmd.AddCommand(NewCmdAdd(f))

	return cmdutil.GroupCommand(cmd)
}
