# Tofy

Tofy turns Terraform templates into self-service requests. A platform team writes a template once (files, variables, where they go). Anyone allowed can fill in a form, preview the rendered files and submit. Tofy opens a pull request with those files, tracks it, notices when someone edits them by hand, and opens a removal PR when the request expires or the requester is done with it.

Tofy never runs Terraform and never merges. It only renders files and opens PRs; your existing review and CI/CD (Atlantis, Spacelift, GitHub Actions, ...) do the rest.

![Request detail with drift flag](docs/screenshots/request-detail.png)

## Concepts

- **Template**: a named, versioned recipe. It holds:
  - an owner group and the groups that may request it (empty means everyone);
  - a target: git connection, repository and base branch;
  - a path pattern and the files to render;
  - typed variables;
  - PR title, body, reviewers and labels;
  - an expiry policy;
  - an optional Slack channel.

  Every save is a new immutable version, and a request always pins the version it was made from.
- **Variables**: `string`, `number`, `bool`, `enum` or `list`, each with an optional default, required flag, regex, min/max (value, length or item count) and allowed values. Input is validated on the server.
- **Rendering**: Go `text/template` with `missingkey=error`, so a typo is an error, not an empty string. Templates see:
  - `.Vars.<name>`
  - `.Request.ID`, `.Request.RequesterEmail`, `.Request.RequesterName`
  - `.Template.Name`, `.Template.Slug`, `.Template.Version`

  Functions: `lower`, `upper`, `slug`, `quote`, `default`, `join`, `now`. Terraform's own `${...}` and `%{...}` are left alone. A rendering may produce at most 1 MiB in total.
- **Request**: one rendering of a template. Tofy records the rendered files and their hashes. States:

  ```
  pending → pr_open → active → removal_pr_open → removed
                    ↘ cancelled          (closing the removal PR unmerged returns to active)
  any step can end in failed (shown with the error; retried jobs come first)
  ```

  A request never overwrites anything: it fails if one of its files already exists on the base branch, and the form refuses paths that another live request on the same repository and branch holds. Rendered paths may not start with `.github`, `.forgejo` or `.gitea`, because git hosts run workflows from a pushed branch before anyone reviews it.

  Flags: `modified` (a tracked file was changed or deleted on the base branch), `deleted externally` (every tracked file is gone) and `removal overdue` (a removal PR open for more than 72h). If every file was already deleted by hand, the request becomes `removed` without a PR ("removed externally").
- **Expiry**: a template's policy has `default_ttl_days`, `max_ttl_days` and `extendable`.
  - An empty default means requests never expire.
  - Requesters pick a TTL within the policy and may extend it later only if the policy is extendable. Shortening is always allowed.
  - In-app reminders (and Slack, if enabled) go out 7 days and 1 day before expiry.
  - On expiry Tofy opens the removal PR, or closes the creation PR if it was never merged.
  - Moving the expiry into the future while the removal PR that expiry opened is still open closes that PR and makes the request active again. A removal PR from **Remove now** stays open. Closing a removal PR by hand keeps the request only if it has not expired; an expired one gets a new removal PR from the next sweep.
- **Roles** come from the OIDC groups claim and are refreshed at every sign-in:
  - Members of `TOFY_ADMIN_GROUP` are admins: they manage everything, including git connections.
  - Members of a template's owner group can edit it and see and act on its requests.
  - Everyone else can request the templates that allow them and act on their own requests.
- **IaC lock**: a template marked `locked` cannot be edited in the UI, only through YAML import. Importing an unchanged file does not create a new version.

## Quickstart

You need Docker, [mise](https://mise.jdx.dev) (or Go 1.27, Node 24, pnpm 10 and Task), and an OIDC provider.

```sh
git clone https://github.com/WindKube/tofy.git && cd tofy
mise install
docker run -d --name tofy-dev-pg -p 127.0.0.1:55432:5432 -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=tofy postgres:18-alpine
cp .env.example .env            # then set OIDC_* and TOFY_ADMIN_GROUP
task deps
go run . key:generate
go run . migrate
task dev                        # web on :8000, plus queue worker, scheduler and Vite
```

The fastest way to see everything working is the e2e stack (`task e2e`, or `KEEP=1 task e2e` to leave it running). It brings up Dex, Forgejo, Postgres, a fake Slack and Tofy.

### Running in production

One image runs all three roles; only the command differs:

```sh
IMAGE=ghcr.io/windkube/tofy:latest
docker run $IMAGE migrate --force                   # once per release
docker run -p 8000:8000 $IMAGE                      # web
docker run $IMAGE queue:work                        # worker: PRs, removals, reconciles, Slack
docker run $IMAGE schedule:work                     # scheduler: expiry sweep (1 min), reconcile (5 min)
```

Images are published on every GitHub release (see [Releases](#releases)). The image is multi-arch (`linux/amd64`, `linux/arm64`), distroless and runs as non-root. Health check: `GET /up`.

## Configuration

| Variable | Required | Description |
| --- | --- | --- |
| `APP_KEY` | yes | Encryption and session key (`tofy key:generate`). It encrypts git credentials and webhook secrets, so keep it stable. |
| `APP_URL` | yes | Public URL; used in PR bodies, Slack links and webhook URLs. |
| `DATABASE_URL` | yes | Postgres URL, e.g. `postgres://tofy:secret@db:5432/tofy?sslmode=require`. |
| `SERVER_HOST`, `SERVER_PORT` | no | Listen address (image default `0.0.0.0:8000`). |
| `SESSION_DRIVER`, `CACHE_STORE`, `QUEUE_CONNECTION` | no | Keep `database` (the image default); the worker uses the database queue. |
| `LOG_CHANNEL`, `LOG_LEVEL` | no | `stderr` in the image; `info` by default. |
| `OIDC_ISSUER` | yes | Issuer URL; endpoints come from `/.well-known/openid-configuration`. |
| `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` | yes | Client credentials. Redirect URI: `$APP_URL/auth/oidc/callback`. |
| `OIDC_SCOPES` | no | Default `openid profile email groups`. |
| `OIDC_GROUPS_CLAIM` | no | Userinfo claim holding the groups; dotted paths work (`realm_access.roles`). Default `groups`. |
| `OIDC_PROVIDER_NAME` | no | Label on the sign-in button. Default `SSO`. |
| `OIDC_DISCOVERY_TIMEOUT` | no | Seconds to keep retrying discovery at startup. Default `30`. |
| `TOFY_ADMIN_GROUP` | yes | Group whose members are Tofy admins. |
| `SLACK_BOT_TOKEN` | no | Enables Slack notifications. Unset means off. |
| `SLACK_API_URL` | no | Slack API base URL. Default `https://slack.com/api` (the e2e stack points it at a fake). |
| `TOFY_TEST_CLOCK` | no | **Tests only.** Enables `POST /testing/clock` to shift time. Never set it in production. |

Git credentials are not environment variables. They live in the database, encrypted with `APP_KEY`, and admins manage them under **Git connections** or with the CLI:

```sh
GITHUB_TOKEN=... tofy tofy:connection --name github --provider github_token \
  --base-url https://github.com --token-env GITHUB_TOKEN --webhook-secret-env WEBHOOK_SECRET
```

## Git providers

Each connection gets its own webhook endpoint, `$APP_URL/webhooks/<connection id>`, shown on the connections page. Webhooks make state changes immediate. Without them, the 5-minute reconcile still catches merges, closes and drift.

### GitHub App (recommended)

1. Create a GitHub App (organization settings → Developer settings → GitHub Apps).
2. Set these repository permissions:
   - **Contents**: Read and write
   - **Pull requests**: Read and write
   - **Metadata**: Read-only
3. Subscribe to the **Pull request** and **Push** events.
4. Set the webhook URL to `$APP_URL/webhooks/<connection id>` and pick a random webhook secret.
5. Generate a private key and install the app on the repositories your templates target.
6. In Tofy, add a connection:
   - provider `github_app`
   - base URL `https://github.com`
   - app ID, private key (PEM) and the webhook secret
   - for GitHub Enterprise Server, also set the API URL (`https://ghe.example.com/api/v3`)

Tofy finds the installation for each repository owner and caches its short-lived tokens.

### GitHub personal access token

Use the `github_token` provider with a fine-grained token that has the same repository permissions. Add a repository or organization webhook (content type `application/json`, events *Pull requests* and *Pushes*) with the connection's secret. If you skip the webhook, Tofy falls back to polling every 5 minutes.

### Forgejo / Gitea

1. Create a bot user and give it write access to the repositories.
2. Create an access token for it with `write:repository` and `write:issue` scopes.
3. In Tofy, add a connection with provider `forgejo`, the instance URL as base URL, and the token and a webhook secret.
4. On each repository (or organization), add a **Forgejo** or **Gitea** webhook:
   - URL: `$APP_URL/webhooks/<connection id>`
   - content type: JSON
   - the same secret
   - events: *Push* and *Pull Request*

## Slack notifications

Set `SLACK_BOT_TOKEN` to enable them.

1. Create a Slack app with the bot scopes `chat:write`, `users:read` and `users:read.email`, install it in the workspace, and use its `xoxb-` token.
2. Tofy finds each requester with `users.lookupByEmail`, using their OIDC email, and sends them a DM.
3. A template can name a Slack channel ID (e.g. `C0123456789`). The same events are posted there for the owner group. Invite the bot to that channel (`/invite @Tofy`).
4. Users can turn their DMs off under **Settings**.

Events:
- PR opened, merged (applied), closed or cancelled
- removal PR opened, merged (revoked), closed
- drift: files modified or deleted outside Tofy
- expiry reminders (7 days and 1 day)

Messages link to the request in Tofy and to the PR. They are delivered by queued jobs with retries and backoff, so a Slack outage never blocks a state change. Each delivery and each final failure is recorded in the request's timeline.

## Templates as code

Export any template as YAML from its edit page, or write one by hand (see [`examples/rds-read-replica.yaml`](examples/rds-read-replica.yaml)). Import it from the UI or the CLI:

```sh
tofy tofy:import templates/*.yaml
```

The file names its git connection by name, not ID, so it works across installations. Run the import from CI on every push and set `locked: true` so nobody edits the template in the UI behind your back.

## Architecture

```
          ┌──────────── one binary / image ────────────┐
browser ──▶ web (Inertia + React)      queue:work    schedule:work
          │   │                           ▲   │          │
          │   └── actions ──▶ Postgres ◀──┘   │          │  sweep expiry, reminders
          │       (requests, templates,       │          │  reconcile every 5 min
          │        audit log, jobs, sessions) │          ▼
          └──────────────────────────────── gitprovider ─┴─▶ GitHub / Forgejo
git host ─── webhooks (/webhooks/{id}) ──▶ web ──▶ jobs     notify ──▶ Slack
```

- Built on [Laravel for Go](https://go.laravel.com) v0.3.0. It provides the ORM and migrations, sessions, CSRF, OAuth2 sign-in, the database queue and the scheduler. The frontend is Inertia + React + TypeScript with shadcn/ui, built with Vite.
- Pure packages carry the domain rules and have unit tests:
  - `templating`: spec, validation, rendering
  - `expiry`: policy and reminder math
  - `lifecycle`: state machine
  - `drift`: hashing and comparison
  - `access`: permissions
- `gitprovider` defines a small interface:
  - commit files on a new branch, open, close and get a PR
  - read a file, list commits touching paths, parse webhooks

  `gitprovider/github` and `gitprovider/forgejo` implement it. Adding GitLab means implementing it once.
- `notify.Notifier` is the delivery interface; Slack is the first implementation.
- All git and Slack calls run in queued jobs (`OpenPR`, `Remove`, `Reconcile`, `SendNotification`) with retries, never in the request path. Every state change and delivery is written to `request_events`.
- Variables are typed by `type`, so a future data-source type (for example, a value picked from a list fetched from an API) is a new type with its own options, not a schema change.

## Development

```sh
task deps      # pnpm install (app and e2e)
task dev       # server, worker, scheduler and Vite together
task lint      # go vet, gofmt, tsc and vp check
task build     # frontend assets and bin/tofy
task image     # multi-arch docker build
```

See [AGENTS.md](AGENTS.md) for layout, conventions and Laravel Go gotchas.

## Testing

- `task test`: lint, plus Go unit tests for rendering, validation, expiry math, the state machine, drift, permissions, the providers (against `httptest` fakes), OIDC claims and Slack.
- `task e2e`: builds the image and starts `e2e/compose.yaml`:
  - Postgres
  - Dex with static users in groups
  - Forgejo (an org, repo, token and webhook are seeded by the suite)
  - a fake Slack
  - Tofy's web, worker and scheduler

  It then runs Playwright inside the compose network. The suite covers:
  1. An admin adds the Forgejo connection and builds the "RDS Read Replica" template in the UI, with preview.
  2. A user outside the allowed groups can't see or request it.
  3. An allowed requester previews and submits. The PR appears in Forgejo with the rendered files and is merged through the API. Tofy marks the request active via the webhook, and Slack gets "applied" in the DM and the channel. A hand edit on `main` raises the *modified* flag. **Remove now** opens a removal PR that deletes the files and calls out the edit. Merging it marks the request removed, and Slack gets "revoked".
  4. Cancelling a request whose PR is still open closes the PR.
  5. Shifting the test clock two days past a 1-day TTL makes the scheduler open the removal PR.

  The Dex users, Forgejo password, tokens and secrets in `e2e/` are test-only values for that throwaway stack.

Screenshots from the e2e run:

| Dashboard | Template editor |
| --- | --- |
| ![Dashboard](docs/screenshots/dashboard.png) | ![Template editor](docs/screenshots/template-editor.png) |
| **Request form with preview** | **Request detail with PR and drift flag** |
| ![Request form](docs/screenshots/request-form.png) | ![Request detail](docs/screenshots/request-detail.png) |

## Releases

Merged PRs are collected into a draft release by Release Drafter. The PR title's Conventional Commit type sets the label and the next version: `feat` bumps the minor version, a `!` (breaking) bumps the major, everything else the patch. Publishing the draft builds `ghcr.io/windkube/tofy:<version>` for `linux/amd64` and `linux/arm64` with a provenance attestation.

## License

Apache-2.0, see [LICENSE](LICENSE).
