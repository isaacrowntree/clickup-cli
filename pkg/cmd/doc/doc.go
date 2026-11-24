package doc

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdDoc returns the top-level "doc" command that groups Docs subcommands.
func NewCmdDoc(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "doc <command>",
		Short: "Manage ClickUp Docs",
		Long:  "List, view, and create ClickUp Docs and their pages.",
	}

	cmd.AddCommand(NewCmdList(f))
	cmd.AddCommand(NewCmdView(f))
	cmd.AddCommand(NewCmdCreate(f))
	cmd.AddCommand(NewCmdPage(f))

	return cmdutil.GroupCommand(cmd)
}
