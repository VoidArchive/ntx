# Deploying

The two sides deploy independently and in different ways. Merging to `main` ships the web app and does **not** ship the API.

## API (Railway)

Service `fearless-adaptation` in project `ntx-production`, built from `apps/api/Dockerfile` with the repo root as context. The service is not linked to GitHub: every deploy is an upload from a checkout.

```sh
railway login                       # once per machine
railway link                        # once per checkout: project ntx-production
railway up --service fearless-adaptation --detach
```

Migrations run on start (`AutoMigrate`), so a schema change needs nothing beyond the deploy. Variables set on the service: `CORS_ORIGINS`, `NTX_DB_PATH` (also the Dockerfile default), `PORT`. `NEPSE_TLS_VERIFY=true` turns certificate checks on for go-nepse; unset, they are off.

### Railway configuration

Service and volume settings are infrastructure as code in `.railway/railway.ts` (IaC partial `fearless-adaptation`). Edit the file, then:

```sh
railway config plan      # preview what Railway would change
railway config apply     # apply it
```

**Apply before pushing a commit that changes `.railway/`.** The file is the record of what is live; a pushed change nobody applied drifts from production and the next `plan` surprises whoever runs it.

### Database

Production SQLite lives on the Railway volume `fearless-adaptation-volume`, mounted at `/data` (`NTX_DB_PATH=/data/market.db`). The worker runs Monday to Friday: prices, market day, companies, fundamentals and ratings from 15:15 NPT, ownership and dividends at 10:00. Weather runs every day at 06:00. Nothing fills an empty database. After a deploy onto an empty volume, run the backfill inside the service, where the volume is mounted:

```sh
railway ssh --service fearless-adaptation -- /bin/ntx backfill
```

Flags: `-companies -fundamentals -prices -ownership -corporate-actions -ratings -weather`; no flag runs all of them. See `docs/backfill.md` for what each pulls. `-weather` makes two Open-Meteo calls per hydro plant (about 300 a day against a free limit of 10,000) and, on a plant's first run, stores ten years of discharge.

The image copies `data/hydro_plants.csv` to `/app/data/`, where the binary reads it on start (`NTX_PLANTS_CSV` overrides the path; `mise run dev-api` sets it to the checkout's copy). A plant edit is a CSV edit plus an API deploy. `data/lender_metrics.csv` (NPL and capital ratios, `docs/data.md`) travels the same way, with `NTX_LENDERS_CSV`.

### Sync health

`GET /health/sync` answers 200 when every sync step is ok and 503 when one failed or missed its run (`docs/data.md` has the rule). It is public, so it names the step and its times but never the error: read that in the Railway logs. `/health` is separate and never looks at the syncs, because Railway uses it to gate deploys.

`.github/workflows/sync-health.yml` calls it Monday to Friday at 18:00 NPT. When the call fails, the run fails and GitHub emails the owner. "Run workflow" on the Actions page checks it now.

A red step clears only at its next good scheduled run. `ntx backfill` repairs the data but does not touch the status. Backfill stops at a step where more than 1 in 10 companies failed; run it again with the flags of the steps that are left.

Deploy the API before the workflow file reaches `main`. Until the endpoint is live the check gets a 404 and fails.

## Web (Cloudflare Workers)

Worker `ntx` (custom domain ntx.anishshrestha.com, attached in the Cloudflare dashboard, not in `wrangler.jsonc`), built with `@sveltejs/adapter-cloudflare` from `apps/web/wrangler.jsonc`. Cloudflare Workers Builds deploys automatically from `main`; the build image reads the `packageManager` field in `apps/web/package.json` for the pnpm version, so keep that field pinned.

To ship by hand, from `apps/web`:

```sh
wrangler login            # once per machine
pnpm build && pnpm exec wrangler deploy
```

`pnpm run types` strips the `mainModule` line from the generated `worker-configuration.d.ts`: that line imports the built `_worker.js`, and with SvelteKit's `checkJs` it would type-check the whole build output, so `pnpm check` failed locally whenever a build existed (CI passed only because it checks before it builds).

`API_URL` is a Worker var in `apps/web/wrangler.jsonc`, read through `$app/env/private`. Changing the Railway domain means changing it there and redeploying the web.

## After a merge that touches both sides

Deploy the API first, then let Workers Builds ship the web. On 2026-11-04 the web went live calling RPCs the old API binary did not have.
