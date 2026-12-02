package status

import (
	"context"
	"fmt"
	"strings"

	clickupv2 "github.com/isaacrowntree/clickup-cli/api/clickupv2"
	"github.com/isaacrowntree/clickup-cli/internal/apiv2"
	"github.com/isaacrowntree/clickup-cli/internal/git"
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

type setOptions struct {
	factory      *cmdutil.Factory
	targetStatus string
	taskIDs      []string
}

// NewCmdSet returns the "status set" command.
func NewCmdSet(f *cmdutil.Factory) *cobra.Command {
	opts := &setOptions{
		factory: f,
	}

	cmd := &cobra.Command{
		Use:   "set <status> [<task>...]",
		Short: "Set the status of one or more tasks",
		Long: `Change a task's status using fuzzy matching.

The STATUS argument is matched against available statuses for the task's list (or space if the list has no custom statuses).
Matching priority: exact match, then case-insensitive contains, then fuzzy match.

If no TASK is provided, the task ID is auto-detected from the current git branch.

Several task IDs can be given to set them all to the same status. Each task
is matched against its own list's statuses and updated independently; a
failure on one is reported and does not stop the rest. The command exits
non-zero if any task failed.`,
		Example: `  # Set status using auto-detected task from branch
  clickup status set "in progress"

  # Set status for a specific task
  clickup status set "done" CU-abc123

  # Fuzzy matching works too
  clickup status set "prog" CU-abc123

  # Set several tasks at once
  clickup status set done 86abc1 86abc2 86abc3`,
		Args:              cobra.MinimumNArgs(1),
		PersistentPreRunE: cmdutil.NeedsAuth(f),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.targetStatus = args[0]
			opts.taskIDs = cmdutil.ExpandIDArgs(args[1:])
			if err := cmdutil.ValidateTaskIDArgs(opts.taskIDs); err != nil {
				return err
			}
			return setRun(opts)
		},
	}

	return cmd
}

// statusChange is the outcome of setting one task's status.
type statusChange struct {
	from, to string
}

func setRun(opts *setOptions) error {
	ios := opts.factory.IOStreams
	cs := ios.ColorScheme()

	// No task given: resolve the one task from the git branch.
	if len(opts.taskIDs) == 0 {
		gitCtx, err := opts.factory.GitContext()
		if err != nil {
			return fmt.Errorf("failed to detect git context: %w\n\n%s", err, git.BranchNamingSuggestion(""))
		}
		if gitCtx.TaskID == nil {
			return fmt.Errorf("no task ID provided and none detected from branch\n\n%s", git.BranchNamingSuggestion(gitCtx.Branch))
		}
		fmt.Fprintf(ios.ErrOut, "Detected task %s from branch %s\n", cs.Cyan(gitCtx.TaskID.ID), cs.Cyan(gitCtx.Branch))
		return setOne(opts, gitCtx.TaskID.ID, gitCtx.TaskID.IsCustomID)
	}

	if len(opts.taskIDs) == 1 {
		parsed := git.ParseTaskID(opts.taskIDs[0])
		return setOne(opts, parsed.ID, parsed.IsCustomID)
	}

	return setMany(opts)
}

// setOne keeps the single-task output: the change, then quick actions.
func setOne(opts *setOptions, taskID string, isCustomID bool) error {
	ios := opts.factory.IOStreams
	cs := ios.ColorScheme()

	change, err := setTaskStatus(opts, taskID, isCustomID)
	if err != nil {
		return err
	}

	fmt.Fprintf(ios.Out, "Status changed: %s\n", formatStatusChange(opts, change))

	// Quick actions footer
	fmt.Fprintln(ios.Out)
	fmt.Fprintln(ios.Out, cs.Gray("---"))
	fmt.Fprintln(ios.Out, cs.Gray("Quick actions:"))
	fmt.Fprintf(ios.Out, "  %s  clickup task view %s\n", cs.Gray("View:"), taskID)
	fmt.Fprintf(ios.Out, "  %s  clickup comment add %s \"@user text\" (supports @mentions)\n", cs.Gray("Comment:"), taskID)
	fmt.Fprintf(ios.Out, "  %s  clickup task view %s --json\n", cs.Gray("JSON:"), taskID)

	return nil
}

// setMany updates each task independently, in the same shape as the other
// batch commands (task edit, task list-add): progress per task on stdout,
// failures on stderr, a summary, and a non-zero exit if anything failed.
func setMany(opts *setOptions) error {
	ios := opts.factory.IOStreams
	cs := ios.ColorScheme()

	total := len(opts.taskIDs)
	var updated int
	for i, rawID := range opts.taskIDs {
		parsed := git.ParseTaskID(rawID)
		change, err := setTaskStatus(opts, parsed.ID, parsed.IsCustomID)
		if err != nil {
			fmt.Fprintf(ios.ErrOut, "%s (%d/%d) %s: %v\n", cs.Red("✗"), i+1, total, rawID, err)
			continue
		}
		updated++
		fmt.Fprintf(ios.Out, "%s (%d/%d) %s: %s\n", cs.Green("✓"), i+1, total, cs.Bold(rawID), formatStatusChange(opts, change))
	}

	fmt.Fprintf(ios.Out, "\n%s Updated %d/%d tasks\n", cs.Green("!"), updated, total)
	if failed := total - updated; failed > 0 {
		return &cmdutil.SilentError{Err: fmt.Errorf("%d of %d tasks failed", failed, total)}
	}
	return nil
}

// setTaskStatus fetches the task, matches the target status against its
// list (with space fallback), and updates it.
func setTaskStatus(opts *setOptions, taskID string, isCustomID bool) (statusChange, error) {
	ios := opts.factory.IOStreams

	cfg, err := opts.factory.Config()
	if err != nil {
		return statusChange{}, err
	}

	client, err := opts.factory.ApiClient()
	if err != nil {
		return statusChange{}, err
	}

	ctx := context.Background()

	// Fetch the task to determine its space.
	qs := cmdutil.CustomIDTaskQuery(cfg, isCustomID)
	task, err := apiv2.GetTaskLocal(ctx, client, taskID, qs)
	if err != nil {
		return statusChange{}, fmt.Errorf("failed to get task %s: %w", taskID, err)
	}

	// Validate status against the task's list (with space fallback).
	matched, err := cmdutil.ValidateStatusWithList(client, task.Space.ID, task.List.ID, opts.targetStatus, ios.ErrOut)
	if err != nil {
		return statusChange{}, err
	}

	// Update the task status.
	if _, err := apiv2.UpdateTask(ctx, client, task.ID, &clickupv2.UpdateTaskJSONRequest{Status: &matched}); err != nil {
		return statusChange{}, fmt.Errorf("failed to update task status: %w", err)
	}

	return statusChange{from: task.Status.Status, to: matched}, nil
}

func formatStatusChange(opts *setOptions, c statusChange) string {
	cs := opts.factory.IOStreams.ColorScheme()
	fromColor := cs.StatusColor(strings.ToLower(c.from))
	toColor := cs.StatusColor(strings.ToLower(c.to))
	return fmt.Sprintf("%s %s %s",
		fromColor(fmt.Sprintf("'%s'", c.from)),
		cs.Gray("\u2192"),
		toColor(fmt.Sprintf("'%s'", c.to)),
	)
}
