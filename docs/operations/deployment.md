# Deployment

## Railway one-click deploy

Two Railway templates deploy the app with no required inputs. The README has
a "Deploy on Railway" button for each.

- **Minimal:** the app plus one volume mounted at `/data`. SQLite and local
  file storage live on the volume. Run one instance only.
- **Full:** the app, a PostgreSQL service, a Railway bucket, and the React
  frontend (`frontend/`, TanStack Start SSR, built by `frontend/Dockerfile`;
  the frontend service's root directory is `/frontend`).
  `DATABASE_URL` is referenced from the PostgreSQL service. The app reads the
  bucket's S3-compatible values with `STORAGE_DRIVER=s3`. Uploads stream
  through the application, so the bucket needs no CORS rule for uploads. The
  frontend service holds the public domain; the app is reached only over
  Railway private networking (`PRIVATE_UI_API_URL` on the frontend,
  `PRIVATE_UI_SERVICE_CREDENTIAL` shared by both services). `APP_PUBLIC_URL`
  on the app and `PUBLIC_ORIGIN` on the frontend both resolve to the
  frontend service's public domain. Single-instance memory limits generate a
  per-process secret when `PUBLIC_LIMIT_HMAC_SECRET` is unset; set it for stable
  shared limits. Use `PUBLIC_LIMIT_STORAGE=database` when running more than one
  frontend instance against PostgreSQL, and set a unique
  `PUBLIC_LIMIT_HMAC_SECRET` there. Do not set an HTTP healthcheck
  path on the frontend service: Railway's healthcheck Host does not match
  `PUBLIC_ORIGIN`, so the host guard rejects it with 403. Railway's
  port-based detection applies instead.

Both templates generate `BOOTSTRAP_SETUP_TOKEN`. After deploy, open the
generated public domain at `/setup`, paste the token from the app service's
Variables tab, and create the first admin. Keep the token configured until
bootstrap completes. If the token is absent, empty, or whitespace-only, a
visitor can claim the first administrator through the public setup page. Use
deployment-level access control until bootstrap completes if you need to
restrict access. The setup route closes after the first successful bootstrap.
Back up the PostgreSQL service and the bucket. The templates do not enforce
backups.

Secure cookies and HSTS are enabled by default, including when `APP_PUBLIC_URL`
is unset. Railway terminates TLS before forwarding to the application. Do not
set `HTTP_SECURE=false` on Railway or any public deployment.

## Railway image updates

The one-click templates deploy image-based Railway services. Railway does not
auto-update an image service when a new `:latest` digest is published, so a
service can keep running an older release after a template release. Enable
**Image Auto Updates** on each image service (Settings -> Source -> Configure
Auto Updates), choose patch or minor updates, and choose a maintenance window.
Otherwise redeploy the service after the new image is published. Check the
deployment image digest and creation time before debugging behavior that
differs from the current release.

## VPS public entry

For a VPS installation, publish only the TanStack frontend and keep the Go
service on loopback or private networking. The frontend is the public
application entry and proxies all intended Go public and machine routes
(`/api/v1/*`, provider webhooks, `/mcp`, `/.well-known/*`, and the public
OAuth token/register/revoke routes) over private networking. It preserves
request method, body, provider signatures, exact `Origin`, and required
protocol headers, strips untrusted forwarding headers and browser cookies,
and derives the limit source from the verified peer connection. Never publish
or proxy `/_internal/ui/v1` from the public entry.

Single instance deployments use the bounded memory limiter by default and
generate a per-process secret when `PUBLIC_LIMIT_HMAC_SECRET` is unset. Multiple
frontend instances require PostgreSQL, `PUBLIC_LIMIT_STORAGE=database`, and an
explicit shared `PUBLIC_LIMIT_HMAC_SECRET`; the
frontend uses the private Go limiter store over the service credential. The
public boundary fails closed when limiter storage is unavailable and returns
generic throttling responses without logging raw IP addresses, tokens, or
query strings.

Public plain HTTP is the default accepted VPS exposure under
[ADR 0035](../decisions/0035-self-hosted-public-ingress-and-capability-links.md);
traffic, including cookies and capability links, can be intercepted. For
public HTTPS with generated Compose, terminate TLS at an HTTPS reverse proxy
in front of Caddy and preserve the public Host header. The bundled Caddy
upstream and Compose probe use plaintext HTTP, so leave `NITRO_SSL_CERT` and
`NITRO_SSL_KEY` unset.

For direct frontend HTTPS, use a custom topology without the bundled Caddy
upstream and HTTP probe. Mount the operator certificate and key, set
`NITRO_SSL_CERT` and `NITRO_SSL_KEY` to their paths, and use an HTTPS readiness
probe. In both HTTPS topologies, set `PUBLIC_ORIGIN` to the exact public HTTPS
origin and keep Go private.

## Optional Stripe intake

Stripe intake is disabled by default. Production enablement requires the
approved provider, legal, pilot and operational reviews; setting a flag does
not satisfy those gates. To enable a reviewed deployment, configure
`ENCRYPTION_KEY` and set `STRIPE_INTAKE_ENABLED=1`. The public frontend
forwards `/webhooks/stripe/*` to the private application backend without
changing the request body. A reverse proxy may route that path directly to the
backend instead. Redact the endpoint path token from reverse proxy and
observability logs.

Configure one workspace-owned Stripe account in workspace settings. Use a
restricted key limited to account, event and refund reads, a signing secret for the
snapshot endpoint, and API version `2026-10-28.endive`. Subscribe to
`payment_intent.succeeded`, `refund.created`, `refund.updated`,
`refund.failed`, `charge.dispute.created`, and `charge.dispute.closed`.
Confirm the actual Stripe account, environment, key permissions and endpoint
configuration before enabling intake. Stripe permits event retrieval for 30 days;
an unavailable or older event cannot be imported until its account ownership
can be verified. The app cannot verify that a restricted key has only the
intended permissions.

Disconnect stops intake and removes stored credentials; review records remain.
A Stripe event is not evidence of a bank deposit. Back up the database and
encryption keys according to the deployment's retention and recovery policy.

## SQLite: one instance

```sh
export BOOTSTRAP_ADMIN_EMAIL=owner@example.com
export BOOTSTRAP_ADMIN_WORKSPACE='My Workspace'
export BOOTSTRAP_ADMIN_WORKSPACE_LOCALE=en
read -s BOOTSTRAP_ADMIN_PASSWORD; export BOOTSTRAP_ADMIN_PASSWORD
docker compose up --build -d
unset BOOTSTRAP_ADMIN_PASSWORD
```

The container listens on `0.0.0.0`. A nonblank `BOOTSTRAP_SETUP_TOKEN` is
required on the setup form; when it is missing, empty, or whitespace-only,
tokenless remote setup remains available. A publicly reachable uninitialized
`/setup` lets its first visitor claim the initial administrator. Keep a
nonblank token configured or enable deployment-level access control, such as
temporary gateway authentication or an IP allowlist, until bootstrap completes.
This browser path is recommended for platforms that provide environment
configuration but no shell access. Source runs on loopback can also open
`/setup` without a token; set `HTTP_SECURE=false` explicitly for local HTTP.
The CLI fallback is:

```sh
read -s BOOTSTRAP_ADMIN_PASSWORD; export BOOTSTRAP_ADMIN_PASSWORD
docker compose exec app /bootstrap-admin \
  -email owner@example.com -workspace 'My Workspace' -workspace-locale en
unset BOOTSTRAP_ADMIN_PASSWORD
```

The non-root application listens on port 8080 and stores SQLite data in the
`app-data` volume. Compose publishes only on host loopback; override the host
port with `APP_PORT`. Its container listens on all interfaces, so local HTTP
mode is not available through Docker bridge port publishing. Configure a local
HTTPS reverse proxy to use the browser, or run from source with
`HTTP_SECURE=false` and a loopback listener. Never expose that local HTTP
listener through a public proxy. Never place SQLite on ephemeral or shared
network storage, and never run more than one instance against its file.

## PostgreSQL: multiple instances

For local validation, set a non-production password outside version control:

```sh
POSTGRES_PASSWORD='local-only-password' \
  docker compose -f compose.yaml -f compose.postgres.yaml up --build -d
```

The overlay uses PostgreSQL 18 and a separate `postgres-18-data` volume. The
official image stores data in `/var/lib/postgresql/18/docker` and mounts its
volume at `/var/lib/postgresql`. The previous `postgres-data` volume is not
reused or removed. Do not mount a PostgreSQL 14 data directory into PostgreSQL
18 or remove the old volume. Major upgrades require a separate, planned
migration and backup. PostgreSQL 14 reached
[end of support on November 12, 2026](https://www.postgresql.org/support/versioning/).

To use an existing PostgreSQL 18 instance instead, run the application from
source with `DATABASE_DRIVER=postgres` and `DATABASE_URL` set to the instance's
connection details and TLS settings. For Compose, supply those variables to the
app service through a separate override and omit the PostgreSQL overlay. Do not
point tests at a database containing data to keep.

Production PostgreSQL must be external, backed up, TLS-protected, and injected
through `DATABASE_URL`. Multiple application instances also require external
traffic distribution. SSE polling shares database state; connections remain
instance-local.

## Cloudflare R2 object storage

Use R2 only with the optional Files profile. Metadata stays in the database and
object bytes go to one private bucket. Variables are described in
[configuration](configuration.md#files).

1. Create a bucket and leave public access off. Do not attach an `r2.dev` URL
   or a custom public domain to it.
2. Create an R2 API token limited to that bucket with object read and write
   permission. Store its access key ID and secret access key in the deployment
   secret store.
3. Set these variables at runtime. Do not bake them into the image:

   ```sh
   STORAGE_DRIVER=s3
   STORAGE_S3_ENDPOINT=https://<ACCOUNT_ID>.r2.cloudflarestorage.com
   STORAGE_S3_REGION=auto
   STORAGE_S3_BUCKET=<bucket-name>
   STORAGE_S3_ACCESS_KEY_ID=<token-access-key-id>
   STORAGE_S3_SECRET_ACCESS_KEY=<token-secret-access-key>
   ```

   Set both `STORAGE_S3_ACCESS_KEY_ID` and
   `STORAGE_S3_SECRET_ACCESS_KEY`. A partial pair fails startup naming the
   missing variable. Leaving both unset uses the AWS SDK workload/role
   credential chain (shared config or assigned role).

4. Verify the endpoint from a source checkout with a dedicated test bucket. The
   suite writes and deletes objects under a random `conformance-` prefix. Enter
   the secret without putting it in shell history:

   ```sh
   read -s STORAGE_S3_SECRET_ACCESS_KEY; export STORAGE_S3_SECRET_ACCESS_KEY
   export STORAGE_S3_ACCESS_KEY_ID=<token-access-key-id>
   S3_CONFORMANCE_ENDPOINT=https://<ACCOUNT_ID>.r2.cloudflarestorage.com \
   S3_CONFORMANCE_BUCKET=<test-bucket-name> S3_CONFORMANCE_REGION=auto \
     go test ./internal/files/ -run TestS3ConformanceConfiguredEndpoint -count=1 -v
   unset STORAGE_S3_SECRET_ACCESS_KEY
   ```

   The suite also writes, verifies, and deletes an object larger than 16 MiB so
   endpoints that reject unsolicited flexible checksum uploads are exercised.
   Real-provider verification (for example MinIO or Railway) remains required
   before enabling `STORAGE_S3_CONFIRMED_PUT_SEMANTICS` or
   `STORAGE_S3_VERSIONED_SNAPSHOTS`; in-process coverage does not replace it.
   The conformance test uses the provider-neutral pair when both variables are
   set and rejects a partial pair. When neither is set, it uses the AWS SDK
   workload/role credential chain (shared config or assigned role).
   `S3_CONFORMANCE_FORCE_PATH_STYLE=true` selects path-style addressing for
   endpoints that need it. The test is skipped unless the endpoint and bucket
   are set. For a private or
   non-loopback HTTP endpoint, note that presigned GET URLs point at the
   configured endpoint and must be reachable from the browser; plain HTTP
   exposes credentials and presigned URLs, so prefer HTTPS and use
   `STORAGE_S3_ALLOW_INSECURE_HTTP=true` only on trusted networks. Record the
   result as a dated section in the object-storage conformance evidence in
   [capabilities](../template/capabilities.md).

## Optional AI Compose profile

The default Compose stack does not start AI services. Use the optional `ai`
profile to run the assistant worker, Temporal Server, matching schema and
namespace setup jobs, and a dedicated PostgreSQL instance for Temporal. The
application can still use SQLite. The worker and Temporal stack do not publish
host ports.

Set `ASSISTANT_WORKER_SERVICE_CREDENTIAL` and a random hex
`TEMPORAL_POSTGRES_PASSWORD` in your deployment secret store before starting
the profile. Use a disposable database and provider project for verification.
From the template checkout, run:

```sh
export ASSISTANT_BACKEND_URL=http://app:8080
docker compose -f compose.yaml -f compose.ai.yaml --profile ai up --build --wait
```

For a generated app that selected `AI`, use `http://go:8081` instead. The
worker builds from `Dockerfile.assistant-worker`. To use a published worker,
set `ASSISTANT_WORKER_IMAGE` to its digest reference from the same release
manifest as the backend, and start with `--no-build` after configuring the base
service images.

Keep `AI_ACTIVATION_VERIFIED=false` until DCS-504 accepts the deployment and
provider evidence. Starting the profile does not activate AI for real users.
Use [AI deployment verification](ai-deployment-verification.md) to check
namespace separation, database recovery, and provider configuration. The
`cmd/assistant-verify` command is an operator tool, not a service.

## Runtime contract

- Container user: UID/GID 65532; writable path: `/data`; port: `8080`.
- Liveness: `/health/live`; readiness: `/health/ready`.
- Send SIGTERM for the configured graceful drain, 10 seconds by default.
- Terminate public TLS before the application. Browser cookies always use the
  Secure attribute; HSTS defaults on. Retain `HTTP_SECURE=true` on all public
  deployments.
- Inject secrets at runtime. Do not bake `.env`, database URLs, OIDC secrets,
  OTLP headers, TLS keys, or backups into the image.
- Persist and protect database and backup storage before accepting durable
  data.

The release image uses pinned build and runtime bases and records version,
commit, creation time, and source OCI labels. Start with 0.25 vCPU and 256 MiB
RAM, then tune from the measurements and alert thresholds in
[operations](operations.md).

Run `make docker-smoke` after image or deployment changes. Backup, restore,
upgrade, and alert procedures are in [operations](operations.md).
