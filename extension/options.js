async function load() {
  const s = await chrome.storage.sync.get(["endpoint", "apiKey", "intervalMin"]);
  document.getElementById("endpoint").value = s.endpoint || "";
  document.getElementById("apiKey").value = s.apiKey || "";
  document.getElementById("interval").value = s.intervalMin || 15;
}

document.getElementById("save").addEventListener("click", async () => {
  await chrome.storage.sync.set({
    endpoint: document.getElementById("endpoint").value.trim(),
    apiKey: document.getElementById("apiKey").value.trim(),
    intervalMin: Math.max(5, parseInt(document.getElementById("interval").value, 10) || 15),
  });
  const el = document.getElementById("saved");
  el.textContent = "Tersimpan.";
  setTimeout(() => (el.textContent = ""), 2000);
});

load();
