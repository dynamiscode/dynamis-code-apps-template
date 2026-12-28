# Dynamis Code Apps Template

A resource-conscious Go modular monolith with server-rendered HTML, REST, MCP,
a REST-only CLI, SQLite by default, and an optional PostgreSQL deployment.

## Run with Docker

Requirements: Docker with Compose.

```sh
export BOOTSTRAP_ADMIN_EMAIL=owner@example.com
export BOOTSTRAP_ADMIN_WORKSPACE='My Workspace'
read -s BOOTSTRAP_ADMIN_PASSWORD; export BOOTSTRAP_ADMIN_PASSWORD
docker compose up --build -d
unset BOOTSTRAP_ADMIN_PASSWORD
```

Data persists in the `app-data` volume. Compose publishes only on host
loopback, but its container listens on all interfaces and uses Secure cookies.
Configure a local HTTPS reverse proxy before opening the app; for direct local
HTTP, use the source setup below instead. A public deployment also needs HTTPS.
Anyone who reaches an uninitialized public `/setup` can claim the first
administrator without a setup token; use deployment-level access control until
setup is complete. See [deployment](docs/operations/deployment.md).

## Deploy on Railway

No inputs are required. Each button creates a project from a Railway template.

- Minimal: the app with one volume at `/data`, SQLite, and local files.
  [![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/3qtc6T)
- Full: the app, the React frontend, PostgreSQL, and a Railway bucket. The
  frontend holds the public domain; the app is private-network only.
  [![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/wEbfov)

After deploy, open the generated domain at `/setup` and paste
`BOOTSTRAP_SETUP_TOKEN` from the app service's Variables tab. Both templates
generate this token. In the full template, open the frontend service's
domain at `/setup`. See
[Railway one-click deploy](docs/operations/deployment.md#railway-one-click-deploy).

## Run from source

Requirements: Go 1.26 or newer. Go selects the recorded toolchain.

```sh
make setup
set -a; . ./.env; set +a
go run ./cmd/server
```

The separate `frontend/` service is a minimal TanStack Start sample. Run it in
another terminal with `make frontend-dev` and the required dedicated
`PUBLIC_LIMIT_HMAC_SECRET`; set `PRIVATE_UI_API_URL` and
`PRIVATE_UI_SERVICE_CREDENTIAL` to proxy public and machine routes to the Go
service. It is not yet connected to the Go service by default.
The frontend defaults to `http://127.0.0.1:5173` in development. If you change
the host or port, set `PUBLIC_ORIGIN` to the matching origin. Production
requires `PUBLIC_ORIGIN` to be the exact public origin. Set a unique
`PUBLIC_LIMIT_HMAC_SECRET` for database-backed shared limits; single-instance
memory limits generate a per-process secret when unset. See
[deployment](docs/operations/deployment.md#vps-public-entry) for the public entry and
optional direct HTTPS configuration.

Create the first owner through environment bootstrap:

```sh
export BOOTSTRAP_ADMIN_EMAIL=owner@example.com
export BOOTSTRAP_ADMIN_WORKSPACE='My Workspace'
read -s BOOTSTRAP_ADMIN_PASSWORD; export BOOTSTRAP_ADMIN_PASSWORD
go run ./cmd/server
unset BOOTSTRAP_ADMIN_PASSWORD
```

The example `.env` explicitly selects local HTTP. Without it, set
`HTTP_SECURE=false` for local HTTP only. An empty database redirects `/login`
to `/setup`; no setup token is required for that local browser flow.

The CLI fallback is documented in [authentication](docs/contracts/authentication.md).

Seed a repeatable local workspace after first-owner setup (or on an empty
database). The password is required and is never printed:

```sh
DEMO_OWNER_PASSWORD='use-a-local-password-12' go run ./cmd/demo
```

The command creates or reuses `Demo Workspace` and its owner;
set `DEMO_OWNER_EMAIL` or `DEMO_WORKSPACE` to target another local setup.

Health endpoints are `/health/live` and `/health/ready`; the live OpenAPI
reference is `/api/openapi.json`, with conventions in
[HTTP and REST API](docs/contracts/api.md). Press `Ctrl-C` for graceful shutdown.

## Email delivery

Invitation, verification, and password-reset email is optional. Configure either
SMTP (`SMTP_*`) or Cloudflare Email Sending (`CLOUDFLARE_EMAIL_*`), not both. For
Cloudflare, the sender domain must be verified in Cloudflare before delivery
works. See [configuration](docs/operations/configuration.md#invitation-email).

## Generate an application

Generate from a verified semantic release checkout into a new directory:

```sh
go run ./cmd/scaffold \
  -output ../ledger -name Ledger -module example.com/acme/ledger \
  -repository https://github.com/acme/ledger \
  -security-url https://github.com/acme/ledger/security/advisories/new \
  -maintainer @acme/platform -capabilities Core,Identity,Agent,Clients \
  -source https://github.com/dynamiscode/dynamis-code-apps-template \
  -version 0.1.0 -commit 0123456789abcdef0123456789abcdef01234567
```

`Core` and `Identity` are required. `Clients` requires `Agent`; `Transactions`
requires `Clients`. The generator rejects missing dependencies and refuses to
overwrite an existing destination.

The generated Go service runs with `go run ./cmd/server`. The frontend runs
with `cd frontend && npm ci && npm run dev`. Each service builds without the
other service's runtime.

`template.lock` records the source, semantic version, full commit, UTC
generation time, and canonical capability selection. It records supplied
provenance, not remote verification. To update an application, generate a
fresh directory and port desired changes in reviewed commits. The generator
does not update or merge customized trees.
See [template lifecycle](docs/template/lifecycle.md) for the update procedure.

## Verify

Use `make fast-check` during ordinary iteration and `make full-check` or
`make verify` for release-level local checks. Hosted CI selects automatic path
tiers from changed files; no labels are required.

```sh
make fast-check
make full-check
make accessibility-smoke
make docker-smoke
```

Use the [documentation router](docs/README.md) for architecture, configuration,
interfaces, operations, security, and contribution guidance.
[Support and triage](SUPPORT.md) covers safe issue reports and private
vulnerability reporting.

The project is licensed under MIT. Repository governance and dependency
attribution are documented in [governance](docs/development/governance.md); see
[LICENSE](LICENSE) for the complete terms.
