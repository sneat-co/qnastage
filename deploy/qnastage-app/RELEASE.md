# Releasing the app Worker (`qnastage-app`)

The landing (`qnastage-tv` Worker) deploys automatically on every main push that
touches `websites/qnastage.tv/**` or `deploy/qnastage-app/worker.mjs`
(`deploy-qnastage-tv.yml`, about 50 seconds). The app Worker (`qnastage-app`,
served under `/app/` and reached through the landing's service binding) deploys
automatically too, once CI is green (founder, 2026-11-20: "Auto after green main
CI").

## Normal path: merge to main, CD deploys

`.github/workflows/deploy-qnastage-app.yml` runs when a `CI` push run on main
completes green. In CI it does what manual steps 1 to 5 below do:

1. **select** finds the run's successful `frontend lint · test · build` job, its
   `qnastage-app-production` artifact, the commit's tree and the digests of
   `worker.mjs` and `wrangler.jsonc`. A run whose frontend job was skipped (a
   landing-only change) deploys nothing. A re-run of an older CI run deploys
   nothing once a newer green run has built the app.
2. **prepare** calls `app-artifact-prepare.yml` as a reusable workflow: the same
   producer, exact-tree and runtime-digest checks as a manual dispatch.
3. **deploy** records the live deployment (the rollback target, printed and in
   the run summary), then runs `wrangler versions upload` and
   `wrangler versions deploy <id>@100%` from the bundle. It prints the version
   and deployment ids.
4. It runs the step-5 route checks against askstage.tv, retrying for about 2.5
   minutes (the landing caches a public_page 404 for 30 s).
5. If the deploy or a check fails, it redeploys the recorded version and the job
   fails. Read the run summary for the ids.

Nothing is checked out from the CI run: the bundle is the verified artifact.
Only the deploy job holds the lock: deploys never run in parallel, an in-flight
deploy is never cancelled, and of several waiting the newest runs. A CI run
that deploys nothing (failed, cancelled, landing-only) never takes the lock, so
it cannot displace a waiting app deploy.

Known gap: CI cancels an in-flight main run on a new push. If an app change's
CI is cancelled by a landing-only push, no run builds that app change and CD
deploys nothing; dispatch CD by hand after a green CI run of a later app
change, or re-run CI for the head commit with an app change.

**Re-deploy or roll back:** dispatch the workflow with a CI run id.

```sh
gh workflow run deploy-qnastage-app.yml -R sneat-co/qnastage --ref main -f source_run_id=<CI run id>
```

Empty `source_run_id` takes the newest green main run that built the app. The
build artifact is available for one day after upload. Set
`-f verify_routes=false` only to deploy a release older than the step-5 routes
(such as one before Studio), which would otherwise fail the checks and roll back.

## Manual fallback

Use these steps when CD is unavailable (Actions outage, a workflow defect).
Run them after a change under `apps/`, `libs/` or `deploy/qnastage-app/` lands
on main.

If the landing's route list and the app disagree (a path forwarded that the
live app does not know), those links return 404 until the app is released.
So a route change forwards the old and the new routes together across the
release: `deploy/qnastage-app/worker.mjs` exports a temporary union of the
released app's routes and the new app's, and the landing
(`websites/qnastage.tv/worker/dispatch.mjs`) imports it in place of `pages` and
`showRoute`. Before the release the old app 404s the new paths, the same as the
marketing 404 does; after it the new app 404s the old ones, which is the agreed
clean cut. Merge the route change, release the app, then delete the union and
point the landing back at `pages` and `showRoute` (the Studio release did this;
see step 6).

Last manual run: 2026-11-19, main `32ea8322682155f50dbb7692f239692d77e2a075`, Worker
version `931a71c7-8aca-4d6d-9bf1-a72a27f65444`, deployment
`2d450d71-cb02-4708-b34c-8701a1744f6c`.

## Credentials

`wrangler` needs `CLOUDFLARE_API_TOKEN` (a token with Workers edit rights on the
account) in the environment. `gh` must be authenticated for `sneat-co/qnastage`.
Never print or log the token.

## 1. Find a green producer run

The `frontend lint · test · build` job of the `CI` workflow uploads the
`qnastage-app-production` artifact on a main push. Every new push to main
cancels an in-flight CI run, and the frontend job takes about 19 minutes, so
release from a run that is complete and green.

```sh
gh run list -R sneat-co/qnastage --workflow=ci.yml --branch main -L 5
RUN=<green run id>
gh run view $RUN -R sneat-co/qnastage --json headSha,jobs   # frontend job id
gh api repos/sneat-co/qnastage/actions/runs/$RUN/artifacts  # qnastage-app-production id
git fetch origin && git rev-parse <headSha>^{tree}          # source tree
git show <headSha>:deploy/qnastage-app/worker.mjs   | shasum -a 256
git show <headSha>:deploy/qnastage-app/wrangler.jsonc | shasum -a 256
```

## 2. Dispatch the preparation workflow

It verifies the producer identity, stages the browser bytes and writes the
runtime files. It deploys nothing. Run attempt is `1` unless the run was re-run.

```sh
gh workflow run app-artifact-prepare.yml -R sneat-co/qnastage --ref main \
  -f run_id=$RUN -f run_attempt=1 \
  -f artifact_id=<qnastage-app-production artifact id> \
  -f producer_job_id=<frontend job id> \
  -f source_sha=<headSha> -f source_tree=<source tree> \
  -f expected_worker_sha256=<worker.mjs sha256> \
  -f expected_config_sha256=<wrangler.jsonc sha256>
gh run list -R sneat-co/qnastage --workflow=app-artifact-prepare.yml -L 1   # wait for success
```

## 3. Download the bundle (outside any repo clone)

```sh
mkdir -p ~/release-qnastage-app && cd ~/release-qnastage-app
gh run download <prepare run id> -R sneat-co/qnastage \
  -n qnastage-app-preparation-<prepare run id>-1 -D .
```

The bundle holds `dist/qnastage-app-staged/` (browser files and `receipt.json`),
`deploy/qnastage-app/{worker.mjs,wrangler.jsonc}` and
`provenance/preparation.json`. The layout matches `wrangler.jsonc`'s
`../../dist/qnastage-app-staged/browser`. It is available for one day after upload.

## 4. Upload and deploy the version

Run from the bundle's `deploy/qnastage-app`, never from the repository.

```sh
cd ~/release-qnastage-app/deploy/qnastage-app
shasum -a 256 worker.mjs wrangler.jsonc          # must equal the digests dispatched in step 2
wrangler versions upload --config wrangler.jsonc --message "release <short sha>"
# note the printed Worker Version ID
wrangler versions deploy <version id>@100% --config wrangler.jsonc \
  --message "release <short sha>" --yes
wrangler deployments status --name qnastage-app    # the new version at 100%
```

Roll back by deploying the previous version id the same way
(`wrangler versions list --name qnastage-app`).

## 5. Verify (CD runs these curls)

```sh
handle=probe-handle
slug=probe-b2c3d4
code=b2c3d4
for p in /studio "/studio/p/$handle" "/studio/p/$handle/new-show" "/studio/p/$handle/$code" "/studio/p/$handle/$code/edit" "/ask/$handle/live" "/ask/$handle/next" "/ask/$handle/$slug"; do
  curl -s -o /dev/null -w "$p %{http_code}\n" -H 'Accept: text/html' "https://askstage.tv$p"
done   # 200 each
for p in /studio "/studio/p/$handle" "/studio/p/$handle/$code" "/ask/$handle/live" "/ask/$handle/next" "/ask/$handle/$slug"; do
  curl -sI -H 'Accept: text/html' "https://askstage.tv$p" | grep -i x-robots-tag
done   # noindex each
for p in "/$code" "/show/$code" /studio/show/new "/studio/show/$code" "/studio/show/$code/edit" /host "/host/$code" "/follow-up/$code"; do
  curl -s -o /dev/null -w "$p %{http_code}\n" -H 'Accept: text/html' "https://askstage.tv$p"
done   # 404 each (clean cut)
for p in /show /show/ /shows; do
  curl -s -o /dev/null -w "$p %{http_code} %{redirect_url}\n" "https://askstage.tv$p"
done   # 308 to /shows/
```

In a browser: `/ask/{handle}/live`, `/ask/{handle}/next`, and unclaimed
`/ask/{handle}/{slug}` carry `<meta name="robots" content="noindex">` and no
`<link rel="canonical">`; `/shows/` stays at `/shows/` (signed out it goes to
`/login#/shows/`, back after sign-in).

## 6. After the Studio release

Done on the landing and app Worker: `releasedPages`, `releasedShowRoute`,
`forwardedPages` and `forwardedShowRoute` are gone, the landing imports `pages`
and `showRoute`, the worker tests 404 the old paths (`/host`, `/host/{code}`,
`/follow-up/{code}`, `/shows/new`, `/show/{code}/edit`), and the company SSO
pages (`/sso`, `/sso/callback`, `/sso/setup`, `.../settings/sso`), which the app
stopped routing in qnastage#141, are no longer forwarded. Check after deploy:

```sh
for p in /studio /studio/show/new /studio/show/<code> /studio/show/<code>/edit /show/<code> /login /my; do curl -s -o /dev/null -w "$p %{http_code}\n" -H 'Accept: text/html' https://askstage.tv$p; done   # 200 each
for p in /host /host/<code> /follow-up/<code> /shows/new /show/<code>/edit /sso /sso/callback /sso/setup /spaces/x/settings/sso /space/team/x/settings/sso; do curl -s -o /dev/null -w "$p %{http_code} %{redirect_url}\n" -H 'Accept: text/html' https://askstage.tv$p; done   # 404 each, no redirect
```

Backend: the single-show checkout returns to `/studio/show/{code}`
(`backend/facade4qnastage/single_show_checkout.go`). It reaches production only
when sneat-go deploys the `backend/vX.Y.Z` tag cut from that main push.

Still open: only after sneat-go has deployed that backend, a second PR (and app
release) narrows `matchingSingleShowReturnPath` to accept only
`/studio/show/{code}`. Narrowing the app before the backend is deployed would
turn every checkout return into "Invalid return context".
