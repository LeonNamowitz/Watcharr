# Repository Guidelines

## Architecture

This repository is a personal fork of `sbondCo/Watcharr`. Watcharr is a Go API
with a SvelteKit frontend:

- `server/feature/` contains feature handlers. Shared persistence, domain models,
  media integrations, jobs, and utilities live in their corresponding `server/`
  packages.
- `src/routes/` contains SvelteKit pages and layouts; reusable UI and API helpers
  live in `src/lib/`, with global styles in `src/styles/`.
- `static/` contains web assets and `doc/` contains the Docusaurus site. Do not
  edit generated `build/` or `.svelte-kit/` output.

SvelteKit route groups such as `(app)`, `(plain)`, and `(public)` organize layouts
but do not add URL segments. Before adding a route, check all groups for the same
resolved URL to avoid duplicate-route conflicts.

## Development and Validation

Run commands from the repository root unless a command changes directory:

- Install frontend dependencies: `npm install`
- Start the frontend: `make dev_host` or `npm run dev`
- Start the backend in development mode: `make server`
- Test a production container locally:
  `docker compose -f docker-compose.dev.yml up --build`
- Check Svelte and TypeScript: `npm run check`
- Check frontend formatting and lint: `npm run lint`
- Build the production frontend: `npm run build`
- Test the backend: `cd server && go test ./...`
- Check Go formatting: `cd server && gofmt -l .` (clean output is empty)

For UI changes, run only `npm run lint` by default. The user checks the UI and
verifies behavior themselves, so do not run `npm run check`, `npm run build`,
dev servers, or browser checks unless asked. For backend changes, run
`go test ./...` and the Go formatting check, as the backend PR workflow does.

Test only against local instances. Never access or modify the live deployment,
and never write its domain or URLs into files, commit messages, or other
repository content.

## GitHub Project

When the user mentions the "project" in the context of bugs or features, they
mean this repository's GitHub project, "Watcharr Fork" (number 4, owner
`LeonNamowitz`). Access it with `gh`, for example
`gh project item-list 4 --owner LeonNamowitz --format json --limit 200`. Most
items are drafts without issue numbers, so find them by title.

After fixing a bug or adding a feature that has a project item, append a short
note to it. Keep the existing text and add, in this form:

```markdown
---

### Fixed by <model name, e.g. Opus 5.6>

* what was wrong or added, in one or two plain bullets
```

Change an item's status only when the user asks.

## Git and Releases

- Make small changes directly onto `dev`, the main branch. Stage only the files that belong to the change and prepare to commit. Then wait for the user to accept and verify the change before committing,
- Start big features or reworks on their own branch.
- Do not push unless asked.
- Only the user decides on versions and releases. Do not run `make version`, tag,
  or edit version numbers or changelogs unless asked.

## Code Conventions

- Follow `.prettierrc`: tabs, 80-column lines, semicolons, double quotes, and
  trailing commas. Prefer formatting touched frontend files; `npm run format`
  rewrites the whole repository.
- Use PascalCase for Svelte components and preserve SvelteKit filenames such as
  `+page.svelte` and `+layout.svelte`.
- Follow idiomatic Go naming and run `gofmt` on every changed Go file.
- Keep backend tests beside their packages as `*_test.go`. The frontend has no
  dedicated unit-test command.
- Line endings are LF on all platforms, enforced by `.gitattributes`. The repo
  is edited on both Windows and Linux.

## Compatibility and Data Boundaries

UI changes must work on desktop and mobile sizes and not introduce new bugs.

Prefer small, non-invasive changes that remain compatible with the upstream
project. Reuse established handlers, API helpers, and UI flows before introducing
parallel abstractions. Preserve existing API payloads and logged-in behavior unless
the task explicitly changes them.

Avoid database schema and migration changes when another implementation is
reasonable. If a schema change is genuinely required, document the compatibility
impact and coordinate it before implementing it.

Public sharing must remain anonymous, owner-scoped, and read-only. Public handlers
must validate the requested owner and privacy settings before returning data or
making external lookups; never substitute the signed-in viewer's data for the
shared owner's data or expose mutations through public routes.

## Contributions

Keep commits narrowly scoped. Do not include credentials, runtime data from
`server/data/`, or generated output.

The following applies only to pull requests to upstream, not to work in this
fork: as requested by `CONTRIBUTING.md`, discuss changes larger than a few lines
in an issue first. A pull request should describe user-visible behavior and
validation, include screenshots for visual changes, and disclose AI assistance
using `.github/PULL_REQUEST_TEMPLATE.md`.
