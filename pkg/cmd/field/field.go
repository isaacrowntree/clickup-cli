package field

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdField returns the top-level "field" command.
func NewCmdField(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "field <command>",
		Short: "Manage custom fields",
		Long:  "Discover and inspect custom fields available in your ClickUp lists.",
	}

	cmd.AddCommand(NewCmdFieldList(f))

	return cmdutil.GroupCommand(cmd)
}
