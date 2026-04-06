document.body.addEventListener("htmx:sseMessage", function (e) {
  if (e.detail.data.includes("[READY]")) {
    const logsContainer = document.getElementById("global-logs");
    const logsSection = document.getElementById("section-logs");

    if (logsSection && !logsSection.classList.contains("hidden")) {
      setTimeout(() => {
        // Glow all text in the logs
        logsContainer.classList.add("success-glow");

        setTimeout(() => {
          showSection("roster");
          // Remove glow after switch so it's fresh for next boot
          setTimeout(() => logsContainer.classList.remove("success-glow"), 1000);
        }, 2000); // 2 seconds of glorious neon green text
      }, 500);
    }
  }

  if (["In", "Out", "Meet", "Tech", "Alert", "Info"].includes(e.detail.type)) {
    scrollToBottom("tab-messages");
  }

  if (["Error", "Tech"].includes(e.detail.type)) {
    scrollToBottom("section-logs");
  }

  if (["Out", "Roster"].includes(e.detail.type)) {
    requestAnimationFrame(() => {
      lucide.createIcons();
    });
  }

  if (e.detail.type === "Ack") {
    const msgId = e.detail.data;
    const msgEl = document.getElementById("msg-" + msgId);

    if (msgEl) {
      const ackBox = msgEl.querySelector(".ack-status");
      if (ackBox) {
        ackBox.classList.add("active");
        if (window.lucide) lucide.createIcons();
      }
    }
  }

  if (e.detail.type === "Spec") {
    document.getElementById("tab-messages").dataset.spec = b64ToUtf8(e.detail.data);
  }
});

function b64ToUtf8(bs64) {
  try {
    const binaryString = atob(bs64);
    const bytes = new Uint8Array(binaryString.length);
    for (let i = 0; i < binaryString.length; i++) {
      bytes[i] = binaryString.charCodeAt(i);
    }
    return new TextDecoder().decode(bytes);
  } catch (err) {
    console.error("❌ Failed to decode SPEC:", err);
  }
  return "";
}

// Go to chat with peer on click
function selectPeer(id, alias) {
  document.getElementById("targetID").value = id;
  document.getElementById("active-chat-name").innerText = alias || id.substring(0, 8);

  document.getElementById("tab-messages").dataset.spec = "";
  document.getElementById("bot-commands-menu").classList.add("hidden");

  // Check peer status in roster
  const peerEl = document.getElementById("peer-" + id);
  const statusIconWrap = document.getElementById("chat-status-icon");
  const msgTab = document.getElementById("tab-messages");
  const btnMenu = document.getElementById("btn-bot-menu");
  const isBot = peerEl && peerEl.classList.contains("is-bot");

  msgTab.dataset.isBot = isBot ? "true" : "false";
  msgTab.dataset.spec = "";

  if (peerEl && peerEl.dataset.spec) {
    msgTab.dataset.spec = b64ToUtf8(peerEl.dataset.spec);
  }

  if (isBot) {
    btnMenu.classList.remove("hidden"); // Показываем кнопку [/]
  } else {
    btnMenu.classList.add("hidden");
  }

  if (peerEl && peerEl.classList.contains("online")) {
    statusIconWrap.innerHTML = '<i data-lucide="link" class="w-4 h-4"></i>';
    statusIconWrap.className = "text-green-500 animate-pulse";
  } else {
    statusIconWrap.innerHTML = '<i data-lucide="link-2-off" class="w-4 h-4"></i>';
    statusIconWrap.className = "text-red-600";
  }

  lucide.createIcons(); // Redraw icons
  showSection("chat");
}
