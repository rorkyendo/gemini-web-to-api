# Deploy — pilaracademy

Target: `gemini.medandigital.dev` → `127.0.0.1:4981` on pilaracademy
(aaPanel host; wildcard `*.medandigital.dev` DNS + cert already exist).

## 1. Clone & env

```bash
mkdir -p /opt/gemini-web-to-api
git clone https://github.com/rorkyendo/gemini-web-to-api.git /opt/gemini-web-to-api/src
cd /opt/gemini-web-to-api
cp src/.env.example .env && chmod 600 .env
```

Fill `.env`:

```
APP_ENV=production
API_KEY=<shared gateway key>
GEMINI_COOKIE_API_KEY=<long random, for /admin/cookies + extension>
GEMINI_COOKIES=            # empty ok (fork relaxes validation when the cookie
                           # admin endpoint is enabled); pushed later
GEMINI_TEMPORARY=true      # keep web history clean
GEMINI_MAX_CONCURRENT=1
GEMINI_MIN_GAP_MS=1500
GEMINI_MAX_GAP_MS=4000
RATE_LIMIT_ENABLED=true
RATE_LIMIT_MAX_REQUESTS=30
```

> Note: `--env-file` is baked into the container at `docker run` time — after
> editing `.env`, recreate the container (`docker rm -f` + `docker run`),
> `docker restart` does not reload it.

> Persistence gotcha: the app runs as `appuser` (uid 100) and writes pushed
> sessions under `./.cookies` (relative to WORKDIR `/home/appuser`). When a
> host dir is bind-mounted over `/home/appuser/.cookies`, Docker creates the
> host dir as **root** and the app cannot write — pushed sessions silently
> die on every recreate. Fix once on the host:
> `chown -R 100:101 /opt/gemini-web-to-api/cookies`

## 2. Build & run

```bash
cd /opt/gemini-web-to-api
docker compose -f deploy/docker-compose.yml --env-file .env up -d --build
curl -s http://127.0.0.1:4981/health   # {"status":"ok",...}
```

## 3. nginx vhost

```bash
cp deploy/nginx.conf /www/server/panel/vhost/nginx/gemini.medandigital.dev.conf
nginx -t && systemctl reload nginx
curl -sk https://gemini.medandigital.dev/health
```

## 4. Feed it a session

Option A — extension: load `extension/` unpacked in the signed-in Chrome,
Options → endpoint `https://gemini.medandigital.dev` + `GEMINI_COOKIE_API_KEY`.

Option B — manual curl:

```bash
curl -X POST https://gemini.medandigital.dev/admin/cookies \
  -H "Authorization: Bearer <GEMINI_COOKIE_API_KEY>" \
  -H "Content-Type: application/json" \
  -d '{"cookies": "<full Cookie header from a gemini.google.com request>"}'
```

The server validates against Google before swapping (`502` = rejected,
existing session kept). Check `GET /admin/cookies` for the live fingerprint.

Notes:

- JSON field is `cookies` (NOT `cookie_header` — that is the on-disk session
  file schema). If the paste contains `\_` escapes (copied from markdown /
  chat), strip them: only `_ga`, `_gcl_au` etc. matter.
- Session lifetime reality (observed 2026-12-29): a pushed session died after
  ~4.5h even with `GEMINI_REFRESH_INTERVAL=60` rotating server-side. When the
  owner's browser rotates its PSID, every copied PSID dies with it — no
  server-side rotation can prevent that. The extension (Option A, pushes fresh
  cookies every 15 min while the browser is alive) is the only truly
  always-on arrangement. Manual pushes are a stopgap.
- Multi-account: upload URLs must carry `?authuser=N` for slot N
  (fixed in 0353743) — without it uploads bind to the default account and
  generation on slot N fails with `BardErrorInfo code [13 1100]`.

## 5. Test

```bash
curl -X POST https://gemini.medandigital.dev/openai/v1/chat/completions \
  -H "Authorization: Bearer <API_KEY>" -H "Content-Type: application/json" \
  -d '{"model":"gemini-auto","messages":[{"role":"user","content":"Say PONG"}]}'
```

## 6. One-dashboard integration (model.cvmedandigitalinovasi.com)

The bridge is also fronted by the main antigravity gateway domain, so
operators get one entry point:

- `model.cvmedandigitalinovasi.com/webbridge/` → the bridge API
  (`/webbridge/openai/v1/...`, same `API_KEY`)
- `model.cvmedandigitalinovasi.com/panel/` → `deploy/panel/index.html`, a
  static ops dashboard: antigravity pool + stats, bridge session status,
  cookie push form, PING/PONG chat test for both backends.

Install on pilaracademy:

```bash
mkdir -p /www/wwwroot/agbridge-panel
cp deploy/panel/index.html /www/wwwroot/agbridge-panel/
# add the /webbridge/ and /panel/ locations to the model.* vhost (already
# done once on pilaracademy — see the vps skill notes) and reload nginx:
/etc/init.d/nginx reload
```

## Update

```bash
cd /opt/gemini-web-to-api/src && git pull
cd .. && docker compose -f deploy/docker-compose.yml --env-file .env up -d --build
```
