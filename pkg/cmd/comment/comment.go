package comment

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdComment returns the top-level "comment" command that groups add, list, and edit.
func NewCmdComment(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "comment <command>",
		Short: "Manage comments on ClickUp tasks",
		Long:  "Add, list, edit, and delete comments on ClickUp tasks.",
	}

	cmd.AddCommand(NewCmdAdd(f))
	cmd.AddCommand(NewCmdList(f))
	cmd.AddCommand(NewCmdEdit(f))
	cmd.AddCommand(NewCmdDelete(f))
	cmd.AddCommand(NewCmdReply(f))

	return cmdutil.GroupCommand(cmd)
}
