---
title: "clickup task time log"
description: "Auto-generated reference for clickup task time log"
---

Log time to a task

### Synopsis

Log a time entry against a ClickUp task.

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
entries after it.

```
clickup task time log [<task-id>] [flags]
```

### Examples

```
  # Log 2 hours to a specific task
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
  ]
```

### Options

```
      --assignee string      User ID to log time for (default: current user)
      --billable             Mark time entry as billable
      --date string          Date of the work (YYYY-MM-DD, default today in --timezone)
      --description string   Description of work done
      --duration string      Duration to log (e.g. "2h", "30m", "1h30m")
      --from-file string     Log time entries from a JSON file (array of entry objects)
  -h, --help                 help for log
      --start string         Start time of day (HH:MM, 24-hour, default 09:00); with --from-file, where each day's stack begins
      --timezone string      IANA timezone --date and --start are read in, e.g. Africa/Cairo (default: local)
```

### SEE ALSO

* [clickup task time](/clickup-cli/reference/clickup_task_time/)	 - Track time on ClickUp tasks

