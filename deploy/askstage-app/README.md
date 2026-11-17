# AskStage app delivery preparation

This directory prepares the production Angular build for **`/app/`**. Nothing
here deploys, configures a Cloudflare account, or changes the marketing Worker.
It is not a complete web launch. Public `https://askstage.tv/{code}` links remain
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
python3 deploy/askstage-app/stage_artifact.py \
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

The fallback route inventory follows `apps/askstage-app/src/main.ts`:
the app/planning routes and `@sneat/auth-ui` 0.27.51's auth/SSO routes. Static
paths are `/`, `/signed-out`, `/my`, `/shows`, `/shows/new`, `/host`, `/login`,
`/sign-in-from-email-link`, `/sso`, `/sso/callback`, and `/sso/setup`. Dynamic
paths are `/{code}`, `/{code}/edit`, `/host/{code}` (the existing six-character
show-code alphabet), `/spaces/{spaceID}/settings/sso`, and
`/space/{spaceType}/{spaceID}/settings/sso`. These are app-relative; the handler
requires `/app` before them. Unknown paths and invented password-reset or
email-verification page paths return 404. Keep this inventory aligned with
future router changes; it is routing, not proof of a valid show or authorized
Space. Malformed encodings and encoded separators/dot segments are refused.

**The selection is trusted operator input, not authenticated provenance.**
Acquire it independently from the exact GitHub run/artifact/commit metadata and
source review; never accept an identity JSON supplied by an untrusted ZIP as
proof. The offline tool binds archive bytes to these explicit facts but cannot
authenticate GitHub, attest a workflow, or decide production eligibility. A
separate online verifier/promotion policy remains required before deployment.

The selection has these exact required fields (values below are placeholders):

```json
{
  "schema_version": 1,
  "repository": "sneat-co/askstage",
  "workflow": ".github/workflows/ci.yml",
  "artifact": "askstage-app-production",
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

## Checks and remaining gates

```sh
node --test --experimental-test-coverage --test-coverage-lines=100 \
  --test-coverage-functions=100 deploy/askstage-app/worker.test.mjs
python3 -m unittest discover -s deploy/askstage-app -p test_stage_artifact.py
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
