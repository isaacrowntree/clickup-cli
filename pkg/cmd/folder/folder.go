package folder

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdFolder returns the folder parent command.
func NewCmdFolder(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "folder",
		Short: "Manage folders",
		Long:  "List and select ClickUp folders in a space.",
	}

	cmd.AddCommand(NewCmdFolderList(f))
	cmd.AddCommand(NewCmdFolderSelect(f))
	cmd.AddCommand(NewCmdFolderCreate(f))
	cmd.AddCommand(NewCmdFolderDelete(f))

	return cmdutil.GroupCommand(cmd)
}
