package chat

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdChat returns the top-level "chat" command that groups chat subcommands.
func NewCmdChat(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "chat <command>",
		Short: "Manage ClickUp Chat messages",
		Long:  "Send messages to ClickUp Chat channels.",
	}

	cmd.AddCommand(NewCmdSend(f))
	cmd.AddCommand(NewCmdList(f))
	cmd.AddCommand(NewCmdMessages(f))
	cmd.AddCommand(NewCmdReply(f))
	cmd.AddCommand(NewCmdReact(f))
	cmd.AddCommand(NewCmdDelete(f))

	return cmdutil.GroupCommand(cmd)
}
