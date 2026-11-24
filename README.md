# @isaacrowntree/clickup-cli

A command-line tool for working with ClickUp tasks, comments, and sprints -- designed for developers who live in the terminal and use GitHub.

[![Release](https://img.shields.io/github/v/release/isaacrowntree/clickup-cli)](https://github.com/isaacrowntree/clickup-cli/releases)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![CI](https://github.com/isaacrowntree/clickup-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/isaacrowntree/clickup-cli/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/isaacrowntree/clickup-cli)](https://goreportcard.com/report/github.com/isaacrowntree/clickup-cli)
[![Go Reference](https://pkg.go.dev/badge/github.com/isaacrowntree/clickup-cli.svg)](https://pkg.go.dev/github.com/isaacrowntree/clickup-cli)

## Install

```sh
# Install script (Linux and macOS)
curl -fsSL https://raw.githubusercontent.com/isaacrowntree/clickup-cli/main/scripts/install.sh | sh

# Homebrew
brew install isaacrowntree/tap/clickup

# Go
go install github.com/isaacrowntree/clickup-cli/cmd/clickup@latest

# Or download a binary from the releases page
```

## Quick start

```sh
clickup auth login        # authenticate with your API token
clickup space select       # choose a default space
clickup task view          # view the task from your current git branch
clickup status set "done"  # fuzzy-matched status update
clickup link pr            # link the current GitHub PR to the task
```

See the [getting started guide](https://isaacrowntree.com/clickup-cli/getting-started/) for a full walkthrough.

## What it does

- **Task management** -- view, create, edit, search, bulk-edit, and bulk-delete tasks with custom fields, tags, points, and time estimates
- **Folder & list management** -- browse folders and lists, select defaults per directory, create tasks by list name
- **Docs** -- list, view, create ClickUp Docs and manage their pages (list, view, create, edit) via the v3 API
- **Git integration** -- auto-detects task IDs from branch names and links PRs, branches, and commits to ClickUp
- **Sprint dashboard** -- `sprint current` shows tasks grouped by status; `task create --current` creates tasks in the active sprint
- **Time tracking** -- log time, view per-task entries, or query workspace-wide timesheets by date range
- **Comments & inbox** -- add comments with @mentions, view your recent mentions across the workspace
- **Chat** -- send messages to ClickUp chat channels
- **Search** -- server-side search with parallel space traversal, `--assignee` filtering (name, username, ID, or `me`)
- **Fuzzy status matching** -- set statuses with partial input (`"review"` matches `"code review"`)
- **AI-friendly** -- `--json` output, recursive task view, and explicit flags make it easy for AI agents to read and update tasks
- **CI/CD ready** -- `--with-token`, exit codes, and JSON output for automation; includes GitHub Actions examples

## Commands

Full command list with flags and examples: **[Command reference](https://isaacrowntree.com/clickup-cli/commands/)**

| Area | Key commands |
|------|-------------|
| **Tasks** | `task view`, `task create`, `task edit`, `task search`, `task delete`, `task recent`, `task archive`, `task unarchive` |
| **Folders** | `folder list`, `folder select` |
| **Lists** | `list list`, `list select` |
| **Docs** | `doc list`, `doc view`, `doc create`, `doc page list`, `doc page view`, `doc page create`, `doc page edit` |
| **Time** | `task time log`, `task time list` |
| **Status** | `status set`, `status list`, `status add` |
| **Git** | `link pr`, `link sync`, `link branch`, `link commit` |
| **Sprints** | `sprint current`, `sprint list` |
| **Comments** | `comment add`, `comment list` |
| **Chat** | `chat send` |
| **Attachments** | `attachment list`, `attachment add` |
| **Workspace** | `inbox`, `member list`, `space select`, `tag list`, `field list` |
| **Escape hatch** | `api` -- any endpoint, including ones without a dedicated command |

## Documentation

**[isaacrowntree.com/clickup-cli](https://isaacrowntree.com/clickup-cli/)**

- [Installation](https://isaacrowntree.com/clickup-cli/installation/) -- install script, Homebrew, Go, binaries, shell completions
- [Getting started](https://isaacrowntree.com/clickup-cli/getting-started/) -- first-time setup walkthrough
- [Configuration](https://isaacrowntree.com/clickup-cli/configuration/) -- config file, per-directory defaults, aliases
- [Git integration](https://isaacrowntree.com/clickup-cli/git-integration/) -- branch naming, GitHub linking strategy
- [CI usage](https://isaacrowntree.com/clickup-cli/ci-usage/) -- non-interactive auth, JSON output, scripting
- [GitHub Actions](https://isaacrowntree.com/clickup-cli/github-actions/) -- ready-to-use workflow templates
- [AI agents](https://isaacrowntree.com/clickup-cli/ai-agents/) -- integration with Claude Code, Copilot, Cursor
- [Command reference](https://isaacrowntree.com/clickup-cli/reference/clickup/) -- auto-generated flag and usage docs

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup, project structure, and guidelines.

## Author

Created by [Isaac Rowntree](https://github.com/isaacrowntree).

## License

[MIT](LICENSE)
