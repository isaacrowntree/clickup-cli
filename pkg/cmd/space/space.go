package space

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdSpace returns the space parent command.
func NewCmdSpace(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "space",
		Short: "Manage spaces",
		Long:  "List and select ClickUp spaces in your workspace.",
	}

	cmd.AddCommand(NewCmdSpaceList(f))
	cmd.AddCommand(NewCmdSpaceSelect(f))
	cmd.AddCommand(NewCmdSpaceCreate(f))
	cmd.AddCommand(NewCmdSpaceDelete(f))

	return cmdutil.GroupCommand(cmd)
}
