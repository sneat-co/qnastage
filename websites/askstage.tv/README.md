# askstage.tv

Landing site for AskStage.tv: a call-in show for a creator's live stream. Static HTML, CSS and a little JavaScript in `public/`, copied to `dist/` by `pnpm build` and served as Cloudflare Workers static assets (worker `askstage-tv`), the same stack as `websites/agendum.app`.

The visual design is direction 4b "Raised Hands" with the final 1b logo. The brand is always written "AskStage.tv", and the wordmark is one line of live text at one size, with no pill: "Ask" bold ink, "Stage" regular ink, ".tv" bold purple (#653c87).

```sh
pnpm install
pnpm build                                  # public/ -> dist/
python3 -m http.server 4330 --directory dist # local preview
```

Deploys go through `.github/workflows/deploy-askstage-tv.yml` on push to `main` touching this directory. Until DNS is linked the site is on Cloudflare's `workers.dev` URL; `wrangler.jsonc` has a TODO with the custom-domain route to add later.

Placeholders, not product decisions:

- "Host your first show" opens a waitlist-style dialog that collects nothing (`TODO(waitlist)` in `public/assets/site.js` and each page).
- `/privacy/` and `/terms/` are marked "Draft — not legal text".
