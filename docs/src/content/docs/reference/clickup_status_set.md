---
title: "clickup status set"
description: "Auto-generated reference for clickup status set"
---

Set the status of one or more tasks

### Synopsis

Change a task's status using fuzzy matching.

The STATUS argument is matched against available statuses for the task's list (or space if the list has no custom statuses).
Matching priority: exact match, then case-insensitive contains, then fuzzy match.

If no TASK is provided, the task ID is auto-detected from the current git branch.

Several task IDs can be given to set them all to the same status. Each task
is matched against its own list's statuses and updated independently; a
failure on one is reported and does not stop the rest. The command exits
non-zero if any task failed.

```
clickup status set <status> [<task>...] [flags]
```

### Examples

```
  # Set status using auto-detected task from branch
  clickup status set "in progress"

  # Set status for a specific task
  clickup status set "done" CU-abc123

  # Fuzzy matching works too
  clickup status set "prog" CU-abc123

  # Set several tasks at once
  clickup status set done 86abc1 86abc2 86abc3
```

### Options

```
  -h, --help   help for set
```

### SEE ALSO

* [clickup status](/clickup-cli/reference/clickup_status/)	 - Manage task statuses

