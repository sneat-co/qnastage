# Releasing the app Worker (`askstage-app`)

The landing (`askstage-tv` Worker) deploys automatically on every main push that
touches `websites/askstage.tv/**` or `deploy/askstage-app/worker.mjs`
(`deploy-askstage-tv.yml`, about 50 seconds). The app Worker (`askstage-app`,
served under `/app/` and reached through the landing's service binding) is
released by hand. No workflow here deploys it. Run these steps after a change
under `apps/`, `libs/` or `deploy/askstage-app/` lands on main.

If the landing's route list and the app disagree (a path forwarded that the
live app does not know), those links return 404 until the app is released.
So a route change forwards the old and the new routes together across the
release: the landing forwards `forwardedPages` and `forwardedShowRoute` from
`deploy/askstage-app/worker.mjs`, which are the released app's routes plus the
new app's. Before the release the old app 404s the new paths, the same as the
marketing 404 does; after it the new app 404s the old ones, which is the agreed
clean cut. Merge the route change, release the app, then clean up (below).

Last run: 2026-11-19, main `32ea8322682155f50dbb7692f239692d77e2a075`, Worker
version `931a71c7-8aca-4d6d-9bf1-a72a27f65444`, deployment
`2d450d71-cb02-4708-b34c-8701a1744f6c`.

## Credentials

`wrangler` needs `CLOUDFLARE_API_TOKEN` (a token with Workers edit rights on the
account) in the environment. `gh` must be authenticated for `sneat-co/askstage`.
Never print or log the token.

## 1. Find a green producer run

The `frontend lint · test · build` job of the `CI` workflow uploads the
`askstage-app-production` artifact on a main push. Every new push to main
cancels an in-flight CI run, and the frontend job takes about 19 minutes, so
release from a run that is complete and green.

```sh
gh run list -R sneat-co/askstage --workflow=ci.yml --branch main -L 5
RUN=<green run id>
gh run view $RUN -R sneat-co/askstage --json headSha,jobs   # frontend job id
gh api repos/sneat-co/askstage/actions/runs/$RUN/artifacts  # askstage-app-production id
git fetch origin && git rev-parse <headSha>^{tree}          # source tree
git show <headSha>:deploy/askstage-app/worker.mjs   | shasum -a 256
git show <headSha>:deploy/askstage-app/wrangler.jsonc | shasum -a 256
```

## 2. Dispatch the preparation workflow

It verifies the producer identity, stages the browser bytes and writes the
runtime files. It deploys nothing. Run attempt is `1` unless the run was re-run.

```sh
gh workflow run app-artifact-prepare.yml -R sneat-co/askstage --ref main \
  -f run_id=$RUN -f run_attempt=1 \
  -f artifact_id=<askstage-app-production artifact id> \
  -f producer_job_id=<frontend job id> \
  -f source_sha=<headSha> -f source_tree=<source tree> \
  -f expected_worker_sha256=<worker.mjs sha256> \
  -f expected_config_sha256=<wrangler.jsonc sha256>
gh run list -R sneat-co/askstage --workflow=app-artifact-prepare.yml -L 1   # wait for success
```

## 3. Download the bundle (outside any repo clone)

```sh
mkdir -p ~/release-askstage-app && cd ~/release-askstage-app
gh run download <prepare run id> -R sneat-co/askstage \
  -n askstage-app-preparation-<prepare run id>-1 -D .
```

The bundle holds `dist/askstage-app-staged/` (browser files and `receipt.json`),
`deploy/askstage-app/{worker.mjs,wrangler.jsonc}` and
`provenance/preparation.json`. The layout matches `wrangler.jsonc`'s
`../../dist/askstage-app-staged/browser`. It is kept 7 days.

## 4. Upload and deploy the version

Run from the bundle's `deploy/askstage-app`, never from the repository.

```sh
cd ~/release-askstage-app/deploy/askstage-app
shasum -a 256 worker.mjs wrangler.jsonc          # must equal the digests dispatched in step 2
wrangler versions upload --config wrangler.jsonc --message "release <short sha>"
# note the printed Worker Version ID
wrangler versions deploy <version id>@100% --config wrangler.jsonc \
  --message "release <short sha>" --yes
wrangler deployments status --name askstage-app    # the new version at 100%
```

Roll back by deploying the previous version id the same way
(`wrangler versions list --name askstage-app`).

## 5. Verify

```sh
curl -sI -H 'Accept: text/html' https://askstage.tv/show/<code>   # 200, x-robots-tag: noindex
curl -s  -o /dev/null -w '%{http_code}\n' https://askstage.tv/<code>   # 404 (no bare-code route)
for p in /show /show/ /shows; do curl -s -o /dev/null -w "$p %{http_code} %{redirect_url}\n" https://askstage.tv$p; done   # 308 to /shows/
```

In a browser: `/show/<code>` carries `<meta name="robots" content="noindex">` and
no `<link rel="canonical">`; `/shows/` stays at `/shows/` (signed out it goes to
`/login#/shows/`, back after sign-in).

Studio (once the Studio release is live; batch review M1, askstage#133):

```sh
for p in /studio /studio/show/new /studio/show/<code>; do curl -s -o /dev/null -w "$p %{http_code}\n" -H 'Accept: text/html' https://askstage.tv$p; done   # 200 each
curl -sI -H 'Accept: text/html' https://askstage.tv/studio/show/<code> | grep -i x-robots-tag   # noindex
for p in /host /host/<code> /follow-up/<code>; do curl -s -o /dev/null -w "$p %{http_code}\n" -H 'Accept: text/html' https://askstage.tv$p; done   # 404 (clean cut)
```

## 6. After the Studio release

Once the release with Studio is live and verified, open one small PR that:

- deletes `releasedPages`, `releasedShowRoute`, `forwardedPages` and
  `forwardedShowRoute` from `worker.mjs`;
- points `websites/askstage.tv/worker/dispatch.mjs` at `pages` and `showRoute`;
- drops the old paths (`/host`, `/host/{code}`, `/follow-up/{code}`,
  `/shows/new`, `/show/{code}/edit`) from the worker tests;
- moves the backend's single-show checkout return path
  (`facade4askstage/single_show_checkout.go`) to `/studio/show/{code}`. The
  live app accepts both prefixes, so this is safe once that backend is
  deployed through sneat-go.

Then, only after sneat-go has deployed that backend tag, a second PR (and app
release) narrows `matchingSingleShowReturnPath` to accept only
`/studio/show/{code}`. Narrowing the app before the backend is deployed would
turn every checkout return into "Invalid return context".

Until that PR lands, the landing forwards the old paths to the new app, which
answers them with a bodyless 404.
