# Tofy

Self-service Terraform requests: a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind (shadcn/ui) frontend. See README.md for concepts and architecture.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, schedule, listeners, jobs, and services.
- `routes/` — Route definitions (`web.go`, and `bare.go` for webhooks and the e2e test clock: no session, no CSRF).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs.
- `actions/` — Domain operations shared by handlers, jobs and commands (requests, git, expiry, notifications, templates).
- `templating/`, `expiry/`, `lifecycle/`, `drift/`, `access/` — Pure, unit-tested domain logic.
- `gitprovider/` — The provider interface with GitHub and Forgejo/Gitea implementations; `connections/` builds them from the DB.
- `notify/` — The notifier interface and the Slack implementation.
- `e2e/` — Compose stack (Dex, Forgejo, Postgres, fake Slack) and the Playwright suite.
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Unit tests and lint: `task test`; e2e: `task e2e` (`KEEP=1 task e2e` leaves the stack running)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `pnpm types:check`
- Lint/format frontend: `pnpm check` / `pnpm check:fix`
- Build frontend assets: `pnpm build`
- Node, pnpm, Go and Task versions are pinned in `mise.toml` (`mise x -- <cmd>`).

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.

## Laravel Go gotchas (v0.3.0)

- Column names are the snake-cased field name, and runs of capitals stay one word: `APIURL` maps to `apiurl`, `PRNumber` to `prnumber`. Tag acronym fields: `db:"api_url"`.
- Every model needs an `ID` field; a table keyed by a string needs an `id` column plus a unique key.
- `With(...)` takes the snake_case relation name (`"requester"`, not `"Requester"`), and a non-default foreign key needs `model:"belongs_to,foreign_key=..."`.
- `model.Create(ctx, &m)` takes no values; use `model.FirstOrCreate` for upserts and `model.Update(ctx, &m, db.Values{...})` for partial updates.
- The query builder has `OrWhereGroup` but no `OrWhereIn`; nest `WhereIn` inside `OrWhereGroup`.
- Schema: `Column.Constrained()` takes no table; use `.References("table")`.
- `validation.Errors` is a slice, not a map: build it with `.Add(path, msg)` (see `actions.Invalid`).
- A job's `Failed` hook must be `Failed(ctx, err) error`, or the queue refuses to register it.
- Bare routes skip sessions and CSRF, which is what webhooks need. Web routes called with `fetch` need the `X-CSRF-TOKEN` header from the `csrf-token` meta tag in `resources/views/app.html`.
- The social OAuth2 provider handles PKCE and state; groups come from the userinfo `Raw` claims. OIDC discovery runs once at boot (with retries), so the IdP must be reachable when the process starts.
- Inertia v3 `useForm` rejects `unknown` in form data types; use a concrete union such as `VarValue`.
- `model.Update` updates by ID only. For a compare-and-set use `model.Query[T]().WhereEq("id", id).WhereEq("state", from).Update(ctx, values)`, which returns the affected rows (see `actions.Move`), then `model.Refresh`.
- `queuetest.Fake` assertions are generic methods: `queued.AssertPushedTimes[actions.Remove](1)`, `queued.AssertNotPushed[actions.Remove]()`.
- Inside a `db.Transaction`, `queue.Dispatch` on the sync connection waits for the commit; use `client.Attempt` in tests to run a job attempt by hand, with `queuetest.Number(n)` for retries.
- `go test ./...` uses an in-memory SQLite database unless `DATABASE_URL` is set (`tests/tests.go`); point it at Postgres to test against the production driver.
