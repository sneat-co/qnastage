# AMAStage app delivery preparation

This directory prepares the production Angular build for **`/app/`**. Nothing
here deploys, configures a Cloudflare account, or changes the marketing Worker.
It is not a complete web launch. Public `https://amastage.tv/show/{code}` links remain
unchanged and need a separately reviewed marketing/short-link routing design.

## Prefix handler

`worker.mjs` accepts GET and HEAD only within `/app/`, and redirects exact `/app`
to `/app/` with the query retained. It strips that prefix when requesting a file
from `env.ASSETS`. A missing registered HTML navigation falls back to the
unchanged index; missing assets, API and Firebase handler namespaces, and asset
service errors do not. Shared Angular auth pages such as `/app/login` and
`/app/sign-in-from-email-link` remain navigation routes. The handler does not
authorize room access; the existing server remains authoritative.

The future Worker configuration **must** use all these asset settings:

```json
{
  "assets": {
    "directory": "./staged/browser",
    "binding": "ASSETS",
    "run_worker_first": true,
    "html_handling": "none",
    "not_found_handling": "none"
  }
}
```

This is a required configuration contract, not an activated Wrangler config.
`run_worker_first` prevents assets-first delivery from bypassing the prefix
boundary. Automatic HTML redirects/fallbacks are disabled because the handler
owns them. See the official [asset binding documentation](https://developers.cloudflare.com/workers/static-assets/binding/)
and [HTML handling documentation](https://developers.cloudflare.com/workers/static-assets/routing/advanced/html-handling/).
Actual route precedence, headers, provider settings, and deployment still need
verification. Outside-prefix requests return 404 without accessing ASSETS; the
future routing integration must continue sending marketing traffic to its own
Worker.

## Immutable artifact staging

Use Python 3.12+; no third-party packages or network requests are involved:

```sh
python3 deploy/amastage-app/stage_artifact.py \
  --archive /private/artifact.zip \
  --selection /private/reviewed-selection.json \
  --destination /private/new-staged-directory
```

The destination must not exist and its parent must be private and already
present. The stager writes into a fresh temporary directory, then publishes the
completed directory locally. It never extracts archive paths into an existing
tree, changes index bytes, downloads a build, rebuilds, or deploys. Only browser
files are staged under `browser/`; `receipt.json` records each file's SHA-256 and
the selection. The license file may occur in the original package outside
`browser/`, but is not moved into the public root.
It is preserved beside `receipt.json` and its digest is recorded there.

The fallback route inventory follows `apps/amastage-app/src/app/app-router.ts`
(`app.routes.ts`, the app/planning routes, and `@sneat/auth-ui` 0.27.53's auth
routes; company SSO pages are not routed, amastage#141). Static paths are `/`,
`/signed-out`, `/my`, `/show`, `/shows` (public URL `amastage.tv/shows/`),
`/studio`, `/studio/show/new`, `/checkout`, `/purchases`, `/login` and
`/sign-in-from-email-link`. Dynamic paths are `/show/{code}`,
`/studio/show/{code}` and `/studio/show/{code}/edit` (the six-character
show-code alphabet), public question pages `/show/{code}/q/{questionID}` and
`/show/{code}/q/{questionID}/{slug}`, and the channel routes `/youtube/@{handle}`
and `/youtube/@{handle}/profile`; there is no bare `/{code}`. `/host`,
`/host/{code}`, `/shows/new`, `/show/{code}/edit` and `/follow-up/{code}` are gone
(clean cut, no redirects). These are app-relative; the handler
requires `/app` before them. Unknown paths and invented password-reset or
email-verification page paths return 404. Keep this inventory aligned with
future router changes; it is routing, not proof of a valid show or authorized
Space. Malformed encodings and encoded separators/dot segments are refused.

**The selection is trusted operator input, not authenticated provenance.**
Acquire it independently from the exact GitHub run/artifact/commit metadata and
source review; never accept an identity JSON supplied by an untrusted ZIP as
proof. The offline tool binds archive bytes to these explicit facts but cannot
authenticate GitHub, attest a workflow, or decide production eligibility. The
online verifier below can establish producer identity; promotion policy and
deployment authorization remain separate requirements.

The selection has these exact required fields (values below are placeholders):

```json
{
  "schema_version": 1,
  "repository": "sneat-co/amastage",
  "workflow": ".github/workflows/ci.yml",
  "artifact": "amastage-app-production",
  "run_id": "123",
  "run_attempt": "1",
  "artifact_id": "456",
  "conclusion": "success",
  "event": "pull_request",
  "run_head_sha": "<40 lowercase hex characters>",
  "reviewed_sha": "<same reviewed PR head>",
  "reviewed_tree": "<reviewed Git tree SHA>",
  "source_sha": "<actual built commit SHA>",
  "source_tree": "<actual built Git tree SHA>",
  "source_parents": ["<base commit>", "<reviewed PR head>"],
  "archive_sha256": "<64 lowercase hex characters>",
  "payload_sha256": "<64 lowercase hex characters>"
}
```

On pull requests, the package's `source_sha` may be GitHub's synthetic merge,
while the run's head is the PR commit. Both must resolve to the selected reviewed
tree; for a distinct built SHA its second merge parent must be the reviewed
head. A run with an unrelated merge tree is rejected rather than treated as an
exact-head build. For a direct build, `source_sha` equals `reviewed_sha`.

The ZIP must contain exactly the four files emitted by the existing producer:
`manifest.json`, `source-sha`, `payload.tar.gz`, `payload.tar.gz.sha256`. The
manifest must match the selected repository/run/source. The archive and payload
digests must match the independently selected digests. Staging rejects duplicate
paths, traversal, links, devices, unsupported archive extensions, file/directory
collisions, hidden/browser control files, and files outside the browser prefix
(except the original sibling license). Limits are 32 MiB ZIP, 64 MiB expanded
tar, 16 MiB per payload file, and 2048 tar entries. These are conservative staging
limits, not claims about Cloudflare's current account limits.

The untouched index must contain exactly one base element with `/app/` as its
only `href`. Existing PR #72/#73 root-base artifacts are deliberately incompatible;
editing their index would invalidate their digest and is not a promotion path.
A new production build from this source is required.

## Authenticated producer verification (no deployment)

`verify_producer.py` obtains identity from GitHub's authenticated API rather than
from caller-supplied metadata or the artifact's manifest. It uses only the
caller's existing `GITHUB_TOKEN` environment variable (same-repository Actions
and contents/pull-request read access). It does not obtain credentials, alter
accounts, invoke a workflow, rerun a build, stage browser files, or deploy.
The code must be reviewed before its first online execution.

Explicit selectors are required; no `latest` selection is supported:

```sh
python3 deploy/amastage-app/verify_producer.py \
  --run-id 123 --run-attempt 1 --artifact-id 456 --producer-job-id 789 \
  --reviewed-sha <reviewed-commit> --reviewed-tree <reviewed-tree> \
  --source-sha <built-commit> --source-tree <built-tree> \
  --policy rehearsal-pr --pr-number 75 --base-sha <selected-pr-base> \
  --output /private/new-verified-directory
```

The numeric values above are placeholders. Commit/tree selectors are full
lowercase 40-character Git hashes. Repository `sneat-co/amastage`, workflow
`.github/workflows/ci.yml`, artifact `amastage-app-production` and the frontend
job name `frontend lint · test · build / lint · test · build` are fixed. The job
name/fields match retained producer metadata; they are not arbitrary CLI inputs.
The tool checks repository/head-repository IDs (no forks), workflow ID/path,
successful completed run, exact current attempt, and membership of the selected
successful frontend job in that attempt's jobs list. Job listing is bounded to
300 entries/three pages and rejects incomplete or changed counts.

`rehearsal-pr` requires a `pull_request` run associated with the selected PR,
whose current head/base still match the explicit selectors in the same
repository. A moved or unavailable PR context fails closed. A distinct built
commit must have exactly the ordered parents `[selected base, reviewed head]`
and the exact reviewed tree. A direct reviewed-head build is also accepted.
`main-push` instead requires a `push` run on `main` and source SHA equal to the
reviewed SHA; omit PR/base selectors. **This is only source-policy eligibility,
not proof of code-review approval, landing approval, or deployment permission.**
Neither mode authenticates the human review implied by the supplied reviewed
pin. Selecting an older run attempt fails with
`older-attempt-select-current-explicitly`; operators must inspect/select evidence
explicitly. Nothing is rebuilt or rerun automatically.

The artifact API binds its ID/name, unexpired state, size and SHA-256 digest to
the same repository/run/head. It does **not** provide an attempt or job ID. The
verifier requires its creation time to fall within the selected successful
job's start/completion window, after this attempt started. The receipt calls
this **selected-attempt membership and creation-time correlation, not
cryptographic job attestation**. Concurrent jobs are not distinguished by time
alone. Same-repository/run identity, authenticated outer digest and exact source
tree are the core binding. The current successful run/attempt is rechecked
after download. This is an observation at verification time, not a lock on CI.
Workflow identity does not attest every transitive action: the producer's
inherited nested `@main` references still need their separate resolved-source
evidence/review; this verifier does not invent that evidence.

Metadata requests use fixed `https://api.github.com/repos/sneat-co/amastage/...`
paths with no automatic redirects or ambient proxy configuration. Only the
selected fixed artifact `/zip` endpoint may return a redirect. Exactly one HTTPS
storage hop to `productionresultssa<digits>.blob.core.windows.net` is allowed,
without Authorization, userinfo, explicit ports or fragments; a further redirect
is refused. GitHub's API does not promise this hostname family forever: an
unknown host fails with `unapproved-storage-host` and needs a reviewed code
change, never a token-forwarding or unrestricted-host fallback. Signed storage
URLs, headers, environment values and raw API/error bodies are never logged or
persisted. CLI errors contain fixed sanitized codes, not exception tracebacks.

Metadata reads are capped at 1 MiB each; ZIP bytes at 32 MiB, both while reading
and against advertised sizes. Socket inactivity timeout is ten seconds; body
reads use `read1` so each returned chunk rechecks the 90-second operation budget
instead of accumulating buffered socket reads before checking. This is not a
hard wall-clock deadline: DNS resolution and response/chunk-header parsing can
delay control returning to the budget check. There are no retries.
The ZIP must match the authenticated artifact digest before its inner payload
hash is derived. The unchanged stager's full manifest, archive, browser-root and
`/app/` index-base validation must also pass before any accepted output appears.

The output parent must already be a private, current-user-owned directory with
no group/other permissions or symlink ancestors. The output itself must not
exist. All verification happens before writing a fresh temporary directory;
failures discard temporary output rather than leave a partly accepted directory.
Success publishes exactly `archive.zip`, closed-schema `selection.json` (the
schema above), and `verification.json` with whitelisted policy/ID/time facts and
`deployment_authorized: false`. Person names/emails and arbitrary API or caller
fields are not copied. Feed those exact local outputs to the unchanged stager:

```sh
python3 deploy/amastage-app/stage_artifact.py \
  --archive /private/new-verified-directory/archive.zip \
  --selection /private/new-verified-directory/selection.json \
  --destination /private/new-staged-directory
```

No online execution is exercised by the tests. Injected HTTP responses model
official API shapes, including jobs without a `run_attempt` property; actual
attempt membership uses the attempt-specific endpoint. Fixtures cover identity,
merge/tree and temporal mismatches, fork rejection, pagination, changed attempts,
digest/size limits, token-free storage redirects, sanitized failures and output
cleanup. Live download compatibility remains unverified until an independently
reviewed, explicitly authorized invocation.
The existing preparation CI discovers both Python suites and requires full
executable-line coverage of `stage_artifact.py` and `verify_producer.py` using
stdlib `trace`. This is source-line coverage, not branch coverage or a claim of
live GitHub/storage compatibility.

## Checks and remaining gates

```sh
node --test --experimental-test-coverage --test-coverage-lines=100 \
  --test-coverage-functions=100 deploy/amastage-app/worker.test.mjs
python3 -m unittest discover -s deploy/amastage-app -p test_stage_artifact.py
python3 -m unittest discover -s deploy/amastage-app -p test_verify_producer.py
```

The fake-ASSETS tests exercise the handler without a Cloudflare account. The
archive tests construct small fixtures, including unsafe archives and partial
publication failures. The CI/manual test workflow runs these checks; it never
downloads or publishes a product artifact. The existing
[`test-room-access-loss.cjs`](../../scripts/test-room-access-loss.cjs) now serves
a fresh production build through this handler at `/app/`, preserving its
synthetic authentication/API/Daily SDK boundaries. That rehearsal is not a real
provider or sign-in test.

The inspected reusable deploy workflow is
`sneat-co/cicd/.github/workflows/cf-deploy.yml@1f5d0274dc91db847ef49202b58dfe01b89b85ea`.
It installs dependencies and unconditionally deploys after its build command;
this preparation deliberately does not invoke it. Its optional GitHub App token
has contents/attestations read, which does not establish private Actions artifact
download authority. A future publisher must verify online producer identity,
freeze the exact artifact selector, qualify the runtime/config contract and
route precedence, and receive explicit deployment authorization. Shared auth
return URLs, root short links, and live room/provider wiring retain their own
release and integration gates.

## Manual preparation of an authenticated main build

`app-artifact-prepare.yml` is an explicitly dispatched, preparation-only workflow.
It has no push trigger, build, selected-source script execution, Cloudflare
credentials, deployment command or approval environment. It runs only for this
private repository on `refs/heads/main`, checking out `github.workflow_sha` with
persisted Git credentials disabled. Checkout and upload actions use full official
v7 commit pins. The helper verifies its checkout and four tool/workflow file
bytes against that trusted commit before making an authenticated request.

The operator supplies eight immutable selectors: `run_id`, `run_attempt`,
`artifact_id`, `producer_job_id`, `source_sha`, `source_tree`,
`expected_worker_sha256` and `expected_config_sha256`. Inputs enter Python through
environment variables, never shell interpolation. The source policy is fixed to
`main-push`: a successful same-repository CI push on main with the current
selected attempt. Source and reviewed selectors are the same commit/tree in
this policy; that equality does **not** establish human review or permission to
land or deploy. Producer job association remains attempt membership plus creation
time correlation, not cryptographic job attestation. Older attempts fail closed;
no run is rebuilt or retried automatically.

The unchanged verifier authenticates the outer archive and producer first. The
unchanged stager then validates and extracts the payload. Only afterward does the
helper read the complete selected Git tree and exactly two fixed Git blobs:
`deploy/amastage-app/worker.mjs` and `deploy/amastage-app/wrangler.jsonc`. These
files must be ordinary mode-100644 blobs; their Git object IDs, sizes and supplied
SHA256 values must match. They are copied as inert bytes, never checked out,
imported or executed. Each blob is capped at 256 KiB. API metadata remains capped
at 1 MiB, so an oversized/truncated tree is refused. A source without the runtime
config is ineligible; a later reviewed composition must contain it. No stale
runtime config or artifact is substituted.

The complete bundle is atomically published in a private directory, with:

- `deploy/amastage-app/{worker.mjs,wrangler.jsonc}` exactly from selected source;
- `dist/amastage-app-staged/browser/` containing the original browser bytes;
- the staging receipt and license outside that browser directory;
- `provenance/original/{archive.zip,selection.json,verification.json}`;
- `provenance/preparation.json` recording the trusted workflow commit/tree/run,
  tool hashes, source commit/tree, runtime blob identities and evidence hashes.

The directory layout preserves the runtime config's relative assets path. The
receipt explicitly leaves human-review and deployment authorization false. No
raw API responses, personal metadata, tokens or signed storage URLs are retained.
Failures discard partial output; upload runs only after successful preparation.
The fixed artifact name includes the preparation run and attempt and is retained
for seven days in the same private repository. Repository collaborators with
Actions artifact access can read it; it is not an additional secret store.

Network behavior and its limits are inherited unchanged from the verifier:
fixed authenticated GitHub origin, one vetted credential-free storage redirect,
32 MiB archive cap, progress/deadline checks and socket inactivity timeout. These
are not a hard wall-clock guarantee for DNS or response headers; the workflow
also has a five-minute job timeout. The workflow is not dispatched by tests.
Offline injected fixtures exercise real verifier/stager composition, ordering,
closed receipts, blob/hash/mode refusal, trusted checkout identity and atomic
cleanup. CI discovers all Python suites and measures full executable-line
coverage for all three Python tools; that is not branch coverage or a live
workflow/deployment acceptance claim.
