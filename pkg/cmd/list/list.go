package list

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdList returns the list parent command.
func NewCmdList(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Manage lists",
		Long:  "List and select ClickUp lists in a folder or space.",
	}

	cmd.AddCommand(NewCmdListList(f))
	cmd.AddCommand(NewCmdListSelect(f))
	cmd.AddCommand(NewCmdListCreate(f))
	cmd.AddCommand(NewCmdListDelete(f))

	return cmdutil.GroupCommand(cmd)
}
