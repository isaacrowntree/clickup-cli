package task

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	// Embedded zone database: --timezone has to resolve IANA names on Windows
	// and in minimal containers, where there is no system zoneinfo.
	_ "time/tzdata"

	clickupv2 "github.com/isaacrowntree/clickup-cli/api/clickupv2"
	"github.com/isaacrowntree/clickup-cli/internal/api"
	"github.com/isaacrowntree/clickup-cli/internal/apiv2"
	"github.com/isaacrowntree/clickup-cli/internal/clickup"
	"github.com/isaacrowntree/clickup-cli/internal/git"
	"github.com/isaacrowntree/clickup-cli/internal/prompter"
	"github.com/isaacrowntree/clickup-cli/internal/tableprinter"
	"github.com/isaacrowntree/clickup-cli/pkg/cmdutil"
	"github.com/spf13/cobra"
)

// NewCmdTime returns the parent command for time tracking subcommands.
func NewCmdTime(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "time <command>",
		Short: "Track time on ClickUp tasks",
		Long:  "Log time and view time entries for ClickUp tasks.",
	}

	cmd.AddCommand(NewCmdTimeLog(f))
	cmd.AddCommand(NewCmdTimeList(f))
	cmd.AddCommand(NewCmdTimeDelete(f))
	cmd.AddCommand(NewCmdTimeStart(f))
	cmd.AddCommand(NewCmdTimeStop(f))
	cmd.AddCommand(NewCmdTimeRunning(f))

	return cmd
}

// --- time log ---

type timeLogOptions struct {
	taskID      string
	duration    string
	description string
	date        string
	start       string
	timezone    string
	assignee    string
	billable    bool
	fromFile    string
}

// NewCmdTimeLog returns a command to log a time entry on a task.
func NewCmdTimeLog(f *cmdutil.Factory) *cobra.Command {
	opts := &timeLogOptions{}

	cmd := &cobra.Command{
		Use:   "log [<task-id>]",
		Short: "Log time to a task",
		Long: `Log a time entry against a ClickUp task.

If no task ID is provided, the command attempts to auto-detect the task ID
from the current git branch name.

The entry starts at --start (default 09:00) on --date (default today), both
read in --timezone (an IANA name such as Africa/Cairo; default the local
timezone). Set --timezone when logging for someone who works in another
timezone, so the entry lands on their working day rather than yours.

Use --from-file to bulk log time entries from a JSON file. The file should
contain an array of objects with task_id, duration, and optionally date,
start ("HH:MM"), timezone, description, assignee, and billable fields.
An entry's timezone, assignee and start fall back to --timezone, --assignee
and --start.

Entries without a start are stacked back to back: the first entry for a
date and assignee starts at --start (default 09:00), and each later one
starts where the previous entry for that date and assignee ended (whether
that one had an explicit start or not). Start times are planned from the
file, so an entry that fails to log leaves a gap rather than shifting the
entries after it.`,
		Example: `  # Log 2 hours to a specific task
  clickup task time log 86a3xrwkp --duration 2h

  # Log 1h30m with a description
  clickup task time log --duration 1h30m --description "Implemented auth flow"

  # Log time for a specific date, starting at 13:30
  clickup task time log 86a3xrwkp --duration 45m --date 2025-01-15 --start 13:30

  # Log billable time
  clickup task time log --duration 3h --billable

  # Log time for a team member in another timezone (09:00 their time)
  clickup task time log 86a3xrwkp --duration 2h --assignee 1234567 --timezone Africa/Cairo

  # Bulk log from a JSON file
  clickup task time log --from-file entries.json

  # entries.json: the second entry starts at 11:00 Cairo time, where the first ends
  [
    {"task_id": "86a3xrwkp", "duration": "2h", "date": "2025-01-15", "start": "09:00",
     "timezone": "Africa/Cairo", "assignee": "1234567", "description": "Feature work"},
    {"task_id": "86a3xrwkq", "duration": "1h", "date": "2025-01-15",
     "timezone": "Africa/Cairo", "assignee": "1234567", "description": "Code review"}
  ]`,
		Args:              cobra.MaximumNArgs(1),
		PersistentPreRunE: cmdutil.NeedsAuth(f),
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.fromFile != "" {
				return runBulkTimeLog(f, opts)
			}
			if len(args) > 0 {
				opts.taskID = args[0]
			}
			if opts.duration == "" {
				return fmt.Errorf("required flag --duration not set")
			}
			return runTimeLog(f, opts)
		},
	}

	cmd.Flags().StringVar(&opts.duration, "duration", "", "Duration to log (e.g. \"2h\", \"30m\", \"1h30m\")")
	cmd.Flags().StringVar(&opts.description, "description", "", "Description of work done")
	cmd.Flags().StringVar(&opts.date, "date", "", "Date of the work (YYYY-MM-DD, default today in --timezone)")
	cmd.Flags().StringVar(&opts.start, "start", "", "Start time of day (HH:MM, 24-hour, default 09:00); with --from-file, where each day's stack begins")
	cmd.Flags().StringVar(&opts.timezone, "timezone", "", "IANA timezone --date and --start are read in, e.g. Africa/Cairo (default: local)")
	cmd.Flags().StringVar(&opts.assignee, "assignee", "", "User ID to log time for (default: current user)")
	cmd.Flags().BoolVar(&opts.billable, "billable", false, "Mark time entry as billable")
	cmd.Flags().StringVar(&opts.fromFile, "from-file", "", "Log time entries from a JSON file (array of entry objects)")

	return cmd
}

func runTimeLog(f *cmdutil.Factory, opts *timeLogOptions) error {
	ios := f.IOStreams
	cs := ios.ColorScheme()

	taskID := opts.taskID

	// Auto-detect task ID from git branch if not provided.
	if taskID == "" {
		gitCtx, err := f.GitContext()
		if err != nil {
			return fmt.Errorf("could not detect task ID: %w\n\n%s", err, git.BranchNamingSuggestion(""))
		}
		if gitCtx.TaskID == nil {
			fmt.Fprintln(ios.ErrOut, cs.Yellow(git.BranchNamingSuggestion(gitCtx.Branch)))
			return &cmdutil.SilentError{Err: fmt.Errorf("no task ID found in branch")}
		}
		taskID = gitCtx.TaskID.ID
	} else {
		parsed := git.ParseTaskID(taskID)
		taskID = parsed.ID
	}

	// Parse duration.
	d, err := time.ParseDuration(opts.duration)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", opts.duration, err)
	}
	durationMs := d.Milliseconds()

	loc, err := loadTimeLogLocation(opts.timezone)
	if err != nil {
		return err
	}
	day, err := resolveTimeLogDate(opts.date, loc, time.Now())
	if err != nil {
		return err
	}
	startTime, err := timeLogStart(day, opts.start)
	if err != nil {
		return err
	}
	startMs := startTime.UnixMilli()

	// Get workspace (team) ID from config.
	cfg, err := f.Config()
	if err != nil {
		return err
	}
	teamID := cfg.Workspace
	if teamID == "" {
		return fmt.Errorf("workspace not configured. Run 'clickup config set workspace <id>' first")
	}

	// Build typed request.
	req := &clickupv2.CreateatimeentryJSONRequest{
		Description: &opts.description,
		Start:       int(startMs),
		Duration:    int(durationMs),
		Billable:    &opts.billable,
		Tid:         &taskID,
	}
	if opts.assignee != "" {
		assigneeID, err := strconv.Atoi(opts.assignee)
		if err != nil {
			return fmt.Errorf("invalid assignee ID %q: must be a numeric user ID", opts.assignee)
		}
		req.Assignee = &assigneeID
	}
	client, err := f.ApiClient()
	if err != nil {
		return err
	}

	// TODO: swap to generated wrapper — Createatimeentry response type lacks
	// the data.id wrapper the real API returns, so we keep apiv2.Do with a
	// local struct to extract the entry ID.
	ctx := context.Background()
	var logResult struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := apiv2.Do(ctx, client, "POST", fmt.Sprintf("team/%s/time_entries", teamID), req, &logResult); err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	entryID := logResult.Data.ID

	fmt.Fprintf(ios.Out, "%s Logged %s to task %s from %s",
		cs.Green("✓"),
		cs.Bold(formatDurationMs(durationMs)),
		cs.Bold(taskID),
		formatTimeLogSpan(startTime, d),
	)
	if entryID != "" {
		fmt.Fprintf(ios.Out, " %s", cs.Gray("(entry "+entryID+")"))
	}
	fmt.Fprintln(ios.Out)

	// Quick actions footer
	fmt.Fprintln(ios.Out)
	fmt.Fprintln(ios.Out, cs.Gray("---"))
	fmt.Fprintln(ios.Out, cs.Gray("Quick actions:"))
	fmt.Fprintf(ios.Out, "  %s  clickup task time list %s\n", cs.Gray("Entries:"), taskID)
	if entryID != "" {
		fmt.Fprintf(ios.Out, "  %s  clickup task time delete %s\n", cs.Gray("Delete:"), entryID)
	}
	fmt.Fprintf(ios.Out, "  %s  clickup task view %s\n", cs.Gray("View:"), taskID)
	fmt.Fprintf(ios.Out, "  %s  clickup task time list %s --json\n", cs.Gray("JSON:"), taskID)

	return nil
}

// --- start time resolution ---

// defaultTimeLogStart is where an entry starts when nothing says otherwise.
const defaultTimeLogStart = "09:00"

// loadTimeLogLocation resolves --timezone (or a file entry's timezone). Empty
// means the local timezone.
func loadTimeLogLocation(name string) (*time.Location, error) {
	if name == "" {
		return time.Local, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q (expected an IANA name such as Africa/Cairo): %w", name, err)
	}
	return loc, nil
}

// resolveTimeLogDate returns midnight of date (YYYY-MM-DD) in loc, or of
// today in loc when date is empty. "Today" is today where the work happened,
// not where the command runs.
func resolveTimeLogDate(date string, loc *time.Location, now time.Time) (time.Time, error) {
	if date == "" {
		n := now.In(loc)
		return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, loc), nil
	}
	day, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q (expected YYYY-MM-DD): %w", date, err)
	}
	return day, nil
}

// parseTimeOfDay parses "HH:MM" (24-hour; a single-digit hour is accepted).
func parseTimeOfDay(s string) (hour, minute int, err error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid start %q (expected HH:MM, 24-hour)", s)
	}
	return t.Hour(), t.Minute(), nil
}

// timeLogStart returns the instant at start (HH:MM, default 09:00) on day,
// in day's location.
func timeLogStart(day time.Time, start string) (time.Time, error) {
	if start == "" {
		start = defaultTimeLogStart
	}
	h, m, err := parseTimeOfDay(start)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, day.Location()), nil
}

// formatTimeLogSpan renders an entry's span in the timezone it was logged in,
// e.g. "2025-01-15 09:00 to 11:00 EET".
func formatTimeLogSpan(start time.Time, d time.Duration) string {
	return start.Format("2006-01-02 15:04") + " to " + start.Add(d).Format("15:04 MST")
}

// --- time log bulk ---

type timeLogFileEntry struct {
	TaskID      string `json:"task_id"`
	Duration    string `json:"duration"`
	Description string `json:"description"`
	Date        string `json:"date"`
	Start       string `json:"start"`
	Timezone    string `json:"timezone"`
	Assignee    string `json:"assignee"`
	Billable    bool   `json:"billable"`
}

// plannedTimeEntry is one file entry resolved to a request, or the reason it
// will not be logged.
type plannedTimeEntry struct {
	entry    timeLogFileEntry
	taskID   string
	start    time.Time
	duration time.Duration
	req      *clickupv2.CreateatimeentryJSONRequest
	// skip, when set, is why the entry is not logged; skipWarn marks it as a
	// missing field rather than a bad value.
	skip     string
	skipWarn bool
}

// planBulkTimeLog resolves every file entry's request before anything is sent.
//
// Entries without a start are stacked: the first for a date and assignee
// starts at opts.start (default 09:00), each later one where the previous
// entry for that date and assignee ended. Logging a day's tasks at one
// identical timestamp produces overlapping entries, which no timesheet means
// and which reads as batch-logging in an audit. Planning from the file alone,
// rather than from what the API accepted, keeps the schedule deterministic: a
// failed entry leaves a gap instead of shifting everything after it.
//
// opts.start and opts.timezone must already be valid.
func planBulkTimeLog(entries []timeLogFileEntry, opts *timeLogOptions, now time.Time) []plannedTimeEntry {
	plans := make([]plannedTimeEntry, len(entries))
	nextStart := map[string]time.Time{} // date + assignee -> end of the previous entry

	for i, entry := range entries {
		p := &plans[i]
		p.entry = entry

		if entry.TaskID == "" {
			p.skip, p.skipWarn = "task_id is empty", true
			continue
		}
		if entry.Duration == "" {
			p.skip, p.skipWarn = fmt.Sprintf("duration is empty for task %s", entry.TaskID), true
			continue
		}
		d, err := time.ParseDuration(entry.Duration)
		if err != nil {
			p.skip = fmt.Sprintf("invalid duration %q for task %s: %v", entry.Duration, entry.TaskID, err)
			continue
		}
		p.duration = d

		tz := entry.Timezone
		if tz == "" {
			tz = opts.timezone
		}
		loc, err := loadTimeLogLocation(tz)
		if err != nil {
			p.skip = fmt.Sprintf("task %s: %v", entry.TaskID, err)
			continue
		}
		day, err := resolveTimeLogDate(entry.Date, loc, now)
		if err != nil {
			p.skip = fmt.Sprintf("task %s: %v", entry.TaskID, err)
			continue
		}

		// Entry-level assignee, falling back to --assignee.
		assigneeStr := entry.Assignee
		if assigneeStr == "" {
			assigneeStr = opts.assignee
		}
		var assigneeID *int
		if assigneeStr != "" {
			id, err := strconv.Atoi(assigneeStr)
			if err != nil {
				p.skip = fmt.Sprintf("invalid assignee %q for task %s", assigneeStr, entry.TaskID)
				continue
			}
			assigneeID = &id
		}

		key := day.Format("2006-01-02") + "\x00" + assigneeStr
		var start time.Time
		if prev, ok := nextStart[key]; ok && entry.Start == "" {
			start = prev
		} else {
			anchor := entry.Start
			if anchor == "" {
				anchor = opts.start
			}
			start, err = timeLogStart(day, anchor)
			if err != nil {
				p.skip = fmt.Sprintf("task %s: %v", entry.TaskID, err)
				continue
			}
		}
		// Keep the zone the entry was described in, for display.
		start = start.In(loc)
		p.start = start
		nextStart[key] = start.Add(d)

		p.taskID = git.ParseTaskID(entry.TaskID).ID
		description := entry.Description
		billable := entry.Billable
		p.req = &clickupv2.CreateatimeentryJSONRequest{
			Description: &description,
			Start:       int(start.UnixMilli()),
			Duration:    int(d.Milliseconds()),
			Billable:    &billable,
			Tid:         &p.taskID,
			Assignee:    assigneeID,
		}
	}
	return plans
}

func runBulkTimeLog(f *cmdutil.Factory, opts *timeLogOptions) error {
	ios := f.IOStreams
	cs := ios.ColorScheme()

	// Flag-level defaults are checked up front: a bad --start or --timezone
	// would otherwise surface once per entry.
	if _, err := loadTimeLogLocation(opts.timezone); err != nil {
		return err
	}
	if opts.start != "" {
		if _, _, err := parseTimeOfDay(opts.start); err != nil {
			return err
		}
	}

	data, err := os.ReadFile(opts.fromFile)
	if err != nil {
		return fmt.Errorf("failed to read file %s: %w", opts.fromFile, err)
	}

	var entries []timeLogFileEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("failed to parse JSON: %w", err)
	}

	if len(entries) == 0 {
		return fmt.Errorf("no entries found in %s", opts.fromFile)
	}

	cfg, err := f.Config()
	if err != nil {
		return err
	}
	teamID := cfg.Workspace
	if teamID == "" {
		return fmt.Errorf("workspace not configured. Run 'clickup config set workspace <id>' first")
	}

	client, err := f.ApiClient()
	if err != nil {
		return err
	}

	plans := planBulkTimeLog(entries, opts, time.Now())
	total := len(plans)
	var logged int
	ctx := context.Background()

	for i, p := range plans {
		if p.skip != "" {
			mark := cs.Red("✗")
			if p.skipWarn {
				mark = cs.Yellow("!")
			}
			fmt.Fprintf(ios.ErrOut, "%s (%d/%d) Skipped: %s\n", mark, i+1, total, p.skip)
			continue
		}

		// Same local decode as the single-entry path: the generated response
		// type lacks the data.id wrapper the API returns, and the entry id is
		// what lets the caller delete or audit what was just logged.
		var logResult struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := apiv2.Do(ctx, client, "POST", fmt.Sprintf("team/%s/time_entries", teamID), p.req, &logResult); err != nil {
			fmt.Fprintf(ios.ErrOut, "%s (%d/%d) Failed: task %s: %v\n",
				cs.Red("✗"), i+1, total, p.entry.TaskID, err)
			continue
		}

		logged++
		fmt.Fprintf(ios.Out, "%s (%d/%d) Logged %s to task %s from %s",
			cs.Green("✓"), i+1, total,
			formatDurationMs(p.duration.Milliseconds()),
			p.entry.TaskID,
			formatTimeLogSpan(p.start, p.duration),
		)
		if logResult.Data.ID != "" {
			fmt.Fprintf(ios.Out, " %s", cs.Gray("(entry "+logResult.Data.ID+")"))
		}
		if p.entry.Description != "" {
			desc := p.entry.Description
			if len(desc) > 50 {
				desc = desc[:50] + "..."
			}
			fmt.Fprintf(ios.Out, " %s", cs.Gray(desc))
		}
		fmt.Fprintln(ios.Out)
	}

	fmt.Fprintf(ios.Out, "\n%s Logged %d/%d entries\n", cs.Green("!"), logged, total)
	return nil
}

// --- time list ---

type timeListOptions struct {
	taskID      string
	startDate   string
	endDate     string
	assignee    string
	tags        []string
	includeTags bool
	jsonFlags   cmdutil.JSONFlags
}

// NewCmdTimeList returns a command to list time entries for a task or date range.
func NewCmdTimeList(f *cmdutil.Factory) *cobra.Command {
	opts := &timeListOptions{}

	cmd := &cobra.Command{
		Use:   "list [<task-id>]",
		Short: "View time entries for a task or date range",
		Long: `Display time entries logged against a ClickUp task, or query all entries
across tasks for a date range (timesheet mode).

Per-task mode (default): Shows entries for a single task. If no task ID is
provided, the CLI auto-detects it from the current git branch name.

Timesheet mode: When --start-date and --end-date are provided, shows all
time entries across tasks for the given date range. By default filters to
the current user; use --assignee to change.

In --json output, duration, start and end are milliseconds as JSON numbers,
matching "task time stop" and "task time running". They were quoted strings
before v0.39.0.`,
		Example: `  # List time entries for a specific task
  clickup task time list 86a3xrwkp

  # Auto-detect task from git branch
  clickup task time list

  # Timesheet: all your entries for a month
  clickup task time list --start-date 2026-02-01 --end-date 2026-02-28

  # Timesheet for all workspace members
  clickup task time list --start-date 2026-02-01 --end-date 2026-02-28 --assignee all

  # Timesheet for a specific user
  clickup task time list --start-date 2026-02-01 --end-date 2026-02-28 --assignee 1234567

  # Timesheet for multiple users (fetched concurrently)
  clickup task time list --start-date 2026-03-01 --end-date 2026-03-31 --assignee 1234567,2345678,3456789

  # Output as JSON
  clickup task time list 86a3xrwkp --json

  # Filter with jq
  clickup task time list --start-date 2026-02-01 --end-date 2026-02-28 --jq '[.[] | {task: .task.name, hrs: (.duration / 3600000)}]'`,
		Args:              cobra.MaximumNArgs(1),
		PersistentPreRunE: cmdutil.NeedsAuth(f),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				opts.taskID = args[0]
			}
			return runTimeList(f, opts)
		},
	}

	cmd.Flags().StringVar(&opts.startDate, "start-date", "", "Start date for timesheet mode (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opts.endDate, "end-date", "", "End date for timesheet mode (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opts.assignee, "assignee", "", `Filter by user ID(s) — comma-separated, or "all" for everyone (default: current user)`)
	cmd.Flags().StringSliceVar(&opts.tags, "tag", nil, `Filter by task tag(s) — comma-separated or repeated (OR logic, timesheet mode only)`)
	cmd.Flags().BoolVar(&opts.includeTags, "include-tags", false, "Include task tags in JSON output (fetches concurrently, timesheet mode only)")
	cmdutil.AddJSONFlags(cmd, &opts.jsonFlags)

	return cmd
}

type timeEntryResponse struct {
	Data []timeEntry `json:"data"`
}

type timeEntryTask struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type timeEntryTaskLocation struct {
	ListID string `json:"list_id"`
}

// Duration, Start and End are clickup.Millis because ClickUp types them
// inconsistently: durations arrive as strings on the time-entries endpoints and
// as numbers elsewhere (a running timer is the number -1), and the timestamps
// swing the same way. Decoding them as plain strings meant one numeric entry
// failed the entire listing.
//
// Millis rather than a string-preserving type because the total below is
// arithmetic, and because the generated models for the sibling endpoints —
// which `task time stop` and `task time running` return — already use it. Two
// normalisations across one command group means no single jq filter works on
// all of it.
type timeEntry struct {
	ID          string         `json:"id"`
	Duration    clickup.Millis `json:"duration"`
	Description string         `json:"description"`
	Start       clickup.Millis `json:"start"`
	End         clickup.Millis `json:"end"`
	User        struct {
		Username string `json:"username"`
	} `json:"user"`
	Billable     bool                   `json:"billable"`
	Task         *timeEntryTask         `json:"task,omitempty"`
	TaskLocation *timeEntryTaskLocation `json:"task_location,omitempty"`
}

func runTimeList(f *cmdutil.Factory, opts *timeListOptions) error {
	timesheetMode := opts.startDate != "" || opts.endDate != ""

	if timesheetMode {
		return runTimeListTimesheet(f, opts)
	}
	return runTimeListPerTask(f, opts)
}

func runTimeListPerTask(f *cmdutil.Factory, opts *timeListOptions) error {
	ios := f.IOStreams
	cs := ios.ColorScheme()

	taskID := opts.taskID

	// Auto-detect task ID from git branch if not provided.
	if taskID == "" {
		gitCtx, err := f.GitContext()
		if err != nil {
			return fmt.Errorf("could not detect task ID: %w\n\n%s", err, git.BranchNamingSuggestion(""))
		}
		if gitCtx.TaskID == nil {
			fmt.Fprintln(ios.ErrOut, cs.Yellow(git.BranchNamingSuggestion(gitCtx.Branch)))
			return &cmdutil.SilentError{Err: fmt.Errorf("no task ID found in branch")}
		}
		taskID = gitCtx.TaskID.ID
	} else {
		parsed := git.ParseTaskID(taskID)
		taskID = parsed.ID
	}

	// Get workspace (team) ID from config.
	cfg, err := f.Config()
	if err != nil {
		return err
	}
	teamID := cfg.Workspace
	if teamID == "" {
		return fmt.Errorf("workspace not configured. Run 'clickup config set workspace <id>' first")
	}

	client, err := f.ApiClient()
	if err != nil {
		return err
	}

	// TODO: swap to generated wrapper — Gettimeentrieswithinadaterange response
	// type has User as any (not struct with Username), Task as struct (not pointer),
	// and lacks TaskLocation, so the local timeEntry struct is needed for rendering.
	ctx := context.Background()
	var result timeEntryResponse
	if err := apiv2.Do(ctx, client, "GET", fmt.Sprintf("team/%s/time_entries?task_id=%s", teamID, taskID), nil, &result); err != nil {
		return fmt.Errorf("request failed: %w", err)
	}

	if opts.jsonFlags.WantsJSON() {
		return opts.jsonFlags.OutputJSON(ios.Out, result.Data)
	}

	if len(result.Data) == 0 {
		fmt.Fprintln(ios.ErrOut, "No time entries found.")
		return nil
	}

	return printTimeEntryTable(f, result.Data, taskID)
}

func runTimeListTimesheet(f *cmdutil.Factory, opts *timeListOptions) error {
	ios := f.IOStreams

	// Validate both dates are provided.
	if opts.startDate == "" || opts.endDate == "" {
		return fmt.Errorf("both --start-date and --end-date are required for timesheet mode")
	}

	// Parse dates.
	startTime, err := time.ParseInLocation("2006-01-02", opts.startDate, time.Local)
	if err != nil {
		return fmt.Errorf("invalid --start-date %q (expected YYYY-MM-DD): %w", opts.startDate, err)
	}
	// End date is inclusive: set to end of day.
	endTime, err := time.ParseInLocation("2006-01-02", opts.endDate, time.Local)
	if err != nil {
		return fmt.Errorf("invalid --end-date %q (expected YYYY-MM-DD): %w", opts.endDate, err)
	}
	endTime = endTime.Add(24*time.Hour - time.Millisecond)

	startMs := startTime.UnixMilli()
	endMs := endTime.UnixMilli()

	// Get workspace (team) ID from config.
	cfg, err := f.Config()
	if err != nil {
		return err
	}
	teamID := cfg.Workspace
	if teamID == "" {
		return fmt.Errorf("workspace not configured. Run 'clickup config set workspace <id>' first")
	}

	client, err := f.ApiClient()
	if err != nil {
		return err
	}

	// Resolve assignee IDs.
	var assigneeIDs []string
	switch opts.assignee {
	case "", "me":
		userID, err := cmdutil.GetCurrentUserID(client)
		if err != nil {
			return fmt.Errorf("could not determine current user: %w", err)
		}
		assigneeIDs = []string{fmt.Sprintf("%d", userID)}
	case "all":
		assigneeIDs = nil // no filter
	default:
		assigneeIDs = strings.Split(opts.assignee, ",")
	}

	// Fetch time entries — one request per assignee (or one unfiltered for "all").
	ctx := context.Background()
	var result timeEntryResponse
	if len(assigneeIDs) <= 1 {
		// Single assignee or "all" — one API call.
		path := fmt.Sprintf("team/%s/time_entries?start_date=%d&end_date=%d", teamID, startMs, endMs)
		if len(assigneeIDs) == 1 {
			path += fmt.Sprintf("&assignee=%s", assigneeIDs[0])
		}
		entries, err := fetchTimeEntries(ctx, client, path)
		if err != nil {
			return err
		}
		result.Data = entries
	} else {
		// Multiple assignees — fetch concurrently with bounded parallelism.
		type fetchResult struct {
			entries []timeEntry
			err     error
		}
		results := make([]fetchResult, len(assigneeIDs))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 5)

		for i, aid := range assigneeIDs {
			wg.Add(1)
			go func(idx int, assignee string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				path := fmt.Sprintf("team/%s/time_entries?start_date=%d&end_date=%d&assignee=%s",
					teamID, startMs, endMs, assignee)
				entries, err := fetchTimeEntries(ctx, client, path)
				results[idx] = fetchResult{entries, err}
			}(i, aid)
		}
		wg.Wait()

		for _, r := range results {
			if r.err != nil {
				return r.err
			}
			result.Data = append(result.Data, r.entries...)
		}
	}

	// Filter by tag if requested.
	if len(opts.tags) > 0 {
		filtered, err := filterTimeEntriesByTags(client, result.Data, opts.tags)
		if err != nil {
			return fmt.Errorf("failed to filter by tag: %w", err)
		}
		result.Data = filtered
	}

	if opts.jsonFlags.WantsJSON() {
		// Enrich with tags if requested.
		if opts.includeTags {
			enriched, err := enrichTimeEntriesWithTags(client, result.Data)
			if err != nil {
				return fmt.Errorf("failed to fetch tags: %w", err)
			}
			return opts.jsonFlags.OutputJSON(ios.Out, enriched)
		}
		return opts.jsonFlags.OutputJSON(ios.Out, result.Data)
	}

	if len(result.Data) == 0 {
		fmt.Fprintln(ios.ErrOut, "No time entries found.")
		return nil
	}

	return printTimesheetTable(f, result.Data, opts.startDate, opts.endDate)
}

// timeEntryWithTags extends timeEntry with task tag names.
type timeEntryWithTags struct {
	timeEntry
	Tags []string `json:"tags"`
}

// enrichTimeEntriesWithTags fetches tags for all unique tasks concurrently
// and returns enriched entries with a "tags" field.
func enrichTimeEntriesWithTags(client *api.Client, entries []timeEntry) ([]timeEntryWithTags, error) {
	// Collect unique task IDs.
	taskIDs := make(map[string]bool)
	for _, e := range entries {
		if e.Task != nil {
			taskIDs[e.Task.ID] = true
		}
	}

	// Fetch tags concurrently with bounded parallelism.
	type tagResult struct {
		taskID string
		tags   []string
		err    error
	}

	results := make(chan tagResult, len(taskIDs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 10)
	ctx := context.Background()

	for tid := range taskIDs {
		wg.Add(1)
		go func(taskID string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			task, err := apiv2.GetTaskLocal(ctx, client, taskID, "")
			if err != nil {
				results <- tagResult{taskID, nil, err}
				return
			}
			var tags []string
			for _, t := range task.Tags {
				tags = append(tags, t.Name)
			}
			results <- tagResult{taskID, tags, nil}
		}(tid)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	// Build lookup.
	tagLookup := make(map[string][]string)
	for r := range results {
		if r.err != nil {
			// Non-fatal: skip tasks we can't fetch.
			continue
		}
		tagLookup[r.taskID] = r.tags
	}

	// Enrich entries.
	enriched := make([]timeEntryWithTags, len(entries))
	for i, e := range entries {
		tags := []string{}
		if e.Task != nil {
			if t, ok := tagLookup[e.Task.ID]; ok {
				tags = t
			}
		}
		enriched[i] = timeEntryWithTags{
			timeEntry: e,
			Tags:      tags,
		}
	}

	return enriched, nil
}

// fetchTimeEntries performs a single GET request and returns the time entries.
//
// TODO: swap to generated wrapper — Gettimeentrieswithinadaterange response
// type has User as any (not struct with Username), Task as struct (not pointer),
// and lacks TaskLocation, so the local timeEntry struct is needed for rendering.
func fetchTimeEntries(ctx context.Context, client *api.Client, path string) ([]timeEntry, error) {
	var result timeEntryResponse
	if err := apiv2.Do(ctx, client, "GET", path, nil, &result); err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	return result.Data, nil
}

// filterTimeEntriesByTags filters time entries to only those whose task has at
// least one of the specified tags. It extracts unique list IDs from the entries'
// task_location, fetches tasks with the tag filter from each list (handling
// pagination), and then keeps only entries whose task ID is in the qualifying set.
func filterTimeEntriesByTags(client *api.Client, entries []timeEntry, tags []string) ([]timeEntry, error) {
	// Collect unique list IDs from time entries.
	listIDs := make(map[string]bool)
	for _, e := range entries {
		if e.TaskLocation != nil && e.TaskLocation.ListID != "" {
			listIDs[e.TaskLocation.ListID] = true
		}
	}

	if len(listIDs) == 0 {
		return nil, nil
	}

	// For each list, fetch all tasks matching the tags (with pagination).
	qualifyingTaskIDs := make(map[string]bool)
	ctx := context.Background()

	for listID := range listIDs {
		page := 0
		for {
			q := "?include_closed=true"
			q += fmt.Sprintf("&page=%d", page)
			for _, tag := range tags {
				q += "&tags[]=" + tag
			}
			tasks, err := apiv2.GetTasksLocal(ctx, client, listID, q)
			if err != nil {
				// If we get a permission error for a list, skip it rather than failing.
				if strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "ECODE") {
					break
				}
				return nil, fmt.Errorf("failed to get tasks for list %s: %w", listID, err)
			}
			for _, t := range tasks {
				qualifyingTaskIDs[t.ID] = true
			}
			// ClickUp returns max 100 tasks per page; if fewer, we're done.
			if len(tasks) < 100 {
				break
			}
			page++
		}
	}

	// Filter entries to only those with a qualifying task ID.
	var filtered []timeEntry
	for _, e := range entries {
		if e.Task != nil && qualifyingTaskIDs[e.Task.ID] {
			filtered = append(filtered, e)
		}
	}

	return filtered, nil
}

func printTimesheetTable(f *cmdutil.Factory, entries []timeEntry, startDate, endDate string) error {
	ios := f.IOStreams
	cs := ios.ColorScheme()
	tp := tableprinter.New(ios)

	fmt.Fprintf(ios.Out, "%s  %s to %s\n\n",
		cs.Bold("Timesheet"),
		cs.Cyan(startDate),
		cs.Cyan(endDate),
	)

	// Header row.
	tp.AddField(cs.Bold("DATE"))
	tp.AddField(cs.Bold("TASK"))
	tp.AddField(cs.Bold("USER"))
	tp.AddField(cs.Bold("DURATION"))
	tp.AddField(cs.Bold("DESCRIPTION"))
	tp.EndRow()

	tp.SetTruncateColumn(4) // Truncate description column if table is too wide.

	var totalMs int64
	for _, e := range entries {
		// Convert start ms to date.
		dateStr := formatEntryDate(e.Start)
		tp.AddField(dateStr)

		taskName := ""
		if e.Task != nil {
			taskName = e.Task.Name
		}
		tp.AddField(taskName)

		tp.AddField(e.User.Username)
		tp.AddField(formatDurationMs(e.Duration.Int64()))
		tp.AddField(e.Description)

		tp.EndRow()

		totalMs += e.Duration.Int64()
	}

	if err := tp.Render(); err != nil {
		return err
	}

	// Totals summary.
	fmt.Fprintln(ios.Out)
	fmt.Fprintf(ios.Out, "%s %s across %d entries\n",
		cs.Bold("Total:"),
		cs.Green(formatDurationMs(totalMs)),
		len(entries),
	)

	// Quick actions footer
	fmt.Fprintln(ios.Out)
	fmt.Fprintln(ios.Out, cs.Gray("---"))
	fmt.Fprintln(ios.Out, cs.Gray("Quick actions:"))
	fmt.Fprintf(ios.Out, "  %s  clickup task time list --start-date %s --end-date %s --json\n", cs.Gray("JSON:"), startDate, endDate)
	fmt.Fprintf(ios.Out, "  %s  clickup task time log <task-id> --duration <dur>\n", cs.Gray("Log:"))

	return nil
}

func printTimeEntryTable(f *cmdutil.Factory, entries []timeEntry, taskID string) error {
	ios := f.IOStreams
	cs := ios.ColorScheme()
	tp := tableprinter.New(ios)

	// Header row.
	tp.AddField(cs.Bold("ID"))
	tp.AddField(cs.Bold("DATE"))
	tp.AddField(cs.Bold("USER"))
	tp.AddField(cs.Bold("DURATION"))
	tp.AddField(cs.Bold("DESCRIPTION"))
	tp.AddField(cs.Bold("BILLABLE"))
	tp.EndRow()

	tp.SetTruncateColumn(4) // Truncate description column if table is too wide.

	for _, e := range entries {
		tp.AddField(e.ID)

		// Convert start ms to date.
		dateStr := formatEntryDate(e.Start)
		tp.AddField(dateStr)

		tp.AddField(e.User.Username)
		tp.AddField(formatDurationMs(e.Duration.Int64()))
		tp.AddField(e.Description)

		billableStr := "No"
		if e.Billable {
			billableStr = "Yes"
		}
		tp.AddField(billableStr)

		tp.EndRow()
	}

	if err := tp.Render(); err != nil {
		return err
	}

	// Quick actions footer
	fmt.Fprintln(ios.Out)
	fmt.Fprintln(ios.Out, cs.Gray("---"))
	fmt.Fprintln(ios.Out, cs.Gray("Quick actions:"))
	fmt.Fprintf(ios.Out, "  %s  clickup task time log %s --duration <dur>\n", cs.Gray("Log:"), taskID)
	fmt.Fprintf(ios.Out, "  %s  clickup task time delete <entry-id>\n", cs.Gray("Delete:"))
	fmt.Fprintf(ios.Out, "  %s  clickup task view %s\n", cs.Gray("View:"), taskID)
	fmt.Fprintf(ios.Out, "  %s  clickup task time list %s --json\n", cs.Gray("JSON:"), taskID)

	return nil
}

// --- time delete ---

type timeDeleteOptions struct {
	factory *cmdutil.Factory
	entryID string
	confirm bool
}

// NewCmdTimeDelete returns a command to delete a time entry.
func NewCmdTimeDelete(f *cmdutil.Factory) *cobra.Command {
	opts := &timeDeleteOptions{
		factory: f,
	}

	cmd := &cobra.Command{
		Use:   "delete <entry-id>",
		Short: "Delete a time entry",
		Long: `Delete a time entry from ClickUp.

ENTRY_ID is required. Find entry IDs with 'clickup task time list TASK_ID'.
Use --yes to skip the confirmation prompt.`,
		Example: `  # Delete a time entry (with confirmation)
  clickup task time delete 1234567890

  # Delete without confirmation
  clickup task time delete 1234567890 --yes

  # Find entry IDs first
  clickup task time list 86a3xrwkp`,
		Args:              cobra.ExactArgs(1),
		PersistentPreRunE: cmdutil.NeedsAuth(f),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.entryID = args[0]
			return runTimeDelete(opts)
		},
	}

	cmd.Flags().BoolVarP(&opts.confirm, "yes", "y", false, "Skip confirmation prompt")

	return cmd
}

func runTimeDelete(opts *timeDeleteOptions) error {
	ios := opts.factory.IOStreams
	cs := ios.ColorScheme()

	if !opts.confirm && ios.IsTerminal() {
		p := prompter.New(ios)
		ok, err := p.Confirm(fmt.Sprintf("Delete time entry %s?", opts.entryID), false)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(ios.ErrOut, "Cancelled.")
			return nil
		}
	}

	cfg, err := opts.factory.Config()
	if err != nil {
		return err
	}
	teamID := cfg.Workspace
	if teamID == "" {
		return fmt.Errorf("workspace not configured. Run 'clickup config set workspace <id>' first")
	}

	client, err := opts.factory.ApiClient()
	if err != nil {
		return err
	}

	ctx := context.Background()
	if _, err := apiv2.DeleteatimeEntry(ctx, client, teamID, opts.entryID); err != nil {
		return fmt.Errorf("API request failed: %w", err)
	}

	fmt.Fprintf(ios.Out, "%s Time entry %s deleted\n", cs.Green("!"), cs.Bold(opts.entryID))
	return nil
}

// formatDuration converts a duration in milliseconds (as a string) to a
// human-readable format. Callers holding an int64 want formatDurationMs.
func formatDuration(msStr string) string {
	ms, err := strconv.ParseInt(msStr, 10, 64)
	if err != nil {
		return msStr
	}
	return formatDurationMs(ms)
}

// formatEntryDate renders a time entry's start timestamp as a calendar date,
// falling back to the raw milliseconds when there is nothing to render.
func formatEntryDate(start clickup.Millis) string {
	if start.Int64() <= 0 {
		return ""
	}
	return time.UnixMilli(start.Int64()).Format("2006-01-02")
}

// formatDurationMs is formatDuration over the value callers actually hold. It
// reports "0m" rather than an empty string for a zero or negative duration, so
// a timer stopped inside a minute still says something.
func formatDurationMs(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dm", m)
}
