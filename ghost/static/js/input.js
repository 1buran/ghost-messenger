// Textarea Auto-resize
document.addEventListener("DOMContentLoaded", () => {
  const tx = document.getElementById("msgText");
  if (tx) {
    tx.addEventListener("input", function () {
      this.style.height = "auto";
      this.style.height = Math.min(this.scrollHeight, 120) + "px";
    });

    tx.addEventListener("focus", () => {
      setTimeout(() => scrollToBottom("tab-messages"), 300);
    });
  }
});

function resetHeight() {
  const tx = document.getElementById("msgText");
  if (tx) tx.style.height = "3.8rem";
}

// Roster SSE Logic
document.body.addEventListener("htmx:sseBeforeMessage", (e) => {
  if (e.detail.type === "CntUpd") {
    const match = e.detail.data.match(/id="([^"]+)"/);
    if (match && match[1]) {
      const existing = document.getElementById(match[1]);
      if (existing) existing.remove();
    }
  }
});

document.getElementById("peer-list").addEventListener("click", function (e) {
  const box = e.target.closest(".peer-id-box");
  if (box) {
    const id = box.id.replace("peer-", "");
    // Get the alias from text of box
    const alias = box.querySelector(".peer-alias")?.innerText || id;
    selectPeer(id, alias);
  }
});
