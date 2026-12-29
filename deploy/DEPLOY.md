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
GEMINI_COOKIES=            # empty ok; pushed later via /admin/cookies
GEMINI_TEMPORARY=true      # keep web history clean
GEMINI_MAX_CONCURRENT=1
GEMINI_MIN_GAP_MS=1500
GEMINI_MAX_GAP_MS=4000
RATE_LIMIT_ENABLED=true
RATE_LIMIT_MAX_REQUESTS=30
```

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

## 5. Test

```bash
curl -X POST https://gemini.medandigital.dev/openai/v1/chat/completions \
  -H "Authorization: Bearer <API_KEY>" -H "Content-Type: application/json" \
  -d '{"model":"gemini-auto","messages":[{"role":"user","content":"Say PONG"}]}'
```

## Update

```bash
cd /opt/gemini-web-to-api/src && git pull
cd .. && docker compose -f deploy/docker-compose.yml --env-file .env up -d --build
```
