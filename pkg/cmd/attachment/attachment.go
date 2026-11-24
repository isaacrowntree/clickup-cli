package attachment

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdAttachment returns the top-level "attachment" command that groups list and add.
func NewCmdAttachment(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attachment <command>",
		Short: "Manage attachments on ClickUp tasks",
		Long:  "List and upload attachments on ClickUp tasks.",
	}

	cmd.AddCommand(NewCmdList(f))
	cmd.AddCommand(NewCmdAdd(f))

	return cmdutil.GroupCommand(cmd)
}
