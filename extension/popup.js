const statusEl = document.getElementById("status");

function render(lastPush) {
  if (!lastPush) {
    statusEl.textContent = "Belum pernah push.";
    statusEl.className = "";
    return;
  }
  const when = new Date(lastPush.at).toLocaleString();
  if (lastPush.ok) {
    statusEl.textContent = `OK @ ${when}\nserver: ${JSON.stringify(lastPush.server || {})}`;
    statusEl.className = "ok";
  } else {
    statusEl.textContent = `GAGAL @ ${when}\n${lastPush.error || ("HTTP " + lastPush.status)}`;
    statusEl.className = "err";
  }
}

async function load() {
  const { lastPush } = await chrome.storage.local.get("lastPush");
  render(lastPush);
}

document.getElementById("push").addEventListener("click", async () => {
  statusEl.textContent = "Mengirim…";
  statusEl.className = "";
  await chrome.runtime.sendMessage({ type: "PUSH_NOW" });
  load();
});

document.getElementById("options").addEventListener("click", () => {
  chrome.runtime.openOptionsPage();
});

chrome.storage.onChanged.addListener((c, area) => {
  if (area === "local" && c.lastPush) render(c.lastPush.newValue);
});
load();
