// Gemini Bridge Cookie Pusher — service worker.
// Reads Google session cookies from THIS signed-in browser profile and pushes
// the complete Cookie header to the bridge's /admin/cookies endpoint.

const ALARM_NAME = "gemini-bridge-push";
const DEFAULT_INTERVAL_MIN = 15;

const COOKIE_DOMAINS = [
  ".google.com",
  "gemini.google.com",
  "accounts.google.com",
  "www.google.com",
];

async function getSettings() {
  const s = await chrome.storage.sync.get(["endpoint", "apiKey", "intervalMin"]);
  return {
    endpoint: (s.endpoint || "").replace(/\/+$/, ""),
    apiKey: s.apiKey || "",
    intervalMin: s.intervalMin || DEFAULT_INTERVAL_MIN,
  };
}

async function buildCookieHeader() {
  const seen = new Set();
  const parts = [];
  for (const domain of COOKIE_DOMAINS) {
    const cookies = await chrome.cookies.getAll({ domain });
    for (const c of cookies) {
      const key = `${c.name}|${c.domain}|${c.path}`;
      if (seen.has(key)) continue;
      seen.add(key);
      parts.push(`${c.name}=${c.value}`);
    }
  }
  return parts.join("; ");
}

async function pushCookies(reason) {
  const { endpoint, apiKey } = await getSettings();
  if (!endpoint || !apiKey) {
    await chrome.storage.local.set({
      lastPush: { ok: false, at: Date.now(), error: "endpoint/apiKey belum dikonfigurasi", reason },
    });
    return;
  }
  const header = await buildCookieHeader();
  if (!header.includes("__Secure-1PSID")) {
    await chrome.storage.local.set({
      lastPush: { ok: false, at: Date.now(), error: "tidak ada sesi Google (__Secure-1PSID tidak ditemukan)", reason },
    });
    return;
  }
  try {
    const res = await fetch(`${endpoint}/admin/cookies`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${apiKey}`,
      },
      body: JSON.stringify({ cookies: header }),
    });
    const body = await res.json().catch(() => ({}));
    await chrome.storage.local.set({
      lastPush: {
        ok: res.ok,
        at: Date.now(),
        status: res.status,
        server: body,
        reason,
      },
    });
  } catch (e) {
    await chrome.storage.local.set({
      lastPush: { ok: false, at: Date.now(), error: String(e), reason },
    });
  }
}

async function reschedule() {
  const { intervalMin } = await getSettings();
  await chrome.alarms.clear(ALARM_NAME);
  chrome.alarms.create(ALARM_NAME, { periodInMinutes: Math.max(5, intervalMin) });
}

chrome.runtime.onInstalled.addListener(reschedule);
chrome.runtime.onStartup.addListener(reschedule);
chrome.storage.onChanged.addListener((changes, area) => {
  if (area === "sync" && ("intervalMin" in changes || "endpoint" in changes)) reschedule();
});
chrome.alarms.onAlarm.addListener((a) => {
  if (a.name === ALARM_NAME) pushCookies("alarm");
});
chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (msg && msg.type === "PUSH_NOW") {
    pushCookies("manual").then(() => sendResponse({ done: true }));
    return true; // async sendResponse
  }
});
