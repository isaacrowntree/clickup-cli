package webhook

import (
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdWebhook returns the webhook parent command.
func NewCmdWebhook(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "webhook",
		Short: "Manage webhooks",
		Long:  "List, create, and delete ClickUp webhooks.",
	}

	cmd.AddCommand(NewCmdWebhookList(f))
	cmd.AddCommand(NewCmdWebhookCreate(f))
	cmd.AddCommand(NewCmdWebhookDelete(f))

	return cmdutil.GroupCommand(cmd)
}
