# clickup-cli

A Go command-line tool for ClickUp (tasks, comments, sprints, Docs) with git and
GitHub integration. Public repo: no workspace ids, tokens or internal names in
code, docs or tests. User docs are the Astro site in `docs/` (published to
GitHub Pages); the agent skill is `skills/clickup-cli/`.

## Running things

- `make build` / `make install` / `make test` (each runs code generation first).
- `make lint` checks formatting and runs golangci-lint.
- `make smoke`: round-trips the CLI against a real ClickUp workspace
  (`scripts/smoke.sh`, needs `clickup auth login`). `BIN=./bin/clickup make smoke`
  tests a local build.

## House rules

- **Generate API code, don't hand-write it.** The ClickUp V2 and V3 clients and
  wrappers are generated from the OpenAPI specs (`make api-gen`, pins in the
  Makefile, `make api-update` to re-pin). A new endpoint starts from the spec;
  an API bug starts by checking whether the spec changed. Hand-written code is
  only business logic on top: fuzzy matching, progressive search, @mentions,
  git integration, prompts.
- **Fetch artifacts, don't commit them.** Specs and generated code are
  gitignored and produced on demand by Makefile targets (like protobuf/gRPC);
  CI generates before build and test. Committed copies go stale.
- **API changes are proven against the real API, not only mocks.** Mocks confirm
  whatever shape you assumed: ClickUp reads `order_by=updated&reverse=true` as
  ascending, and a 100-row page can come back with 99 rows, and unit tests passed
  over both. Any change to request construction, pagination, ordering or
  decoding adds an assertion to `scripts/smoke.sh` that pins the behaviour it
  relies on (anchored to a resource the script creates), and `make smoke` passes
  before the work is done. The script has one `trap cleanup EXIT`: add teardown
  to `cleanup`, never a second trap (it would replace the first and leak tasks).
