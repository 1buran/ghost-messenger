document.addEventListener("DOMContentLoaded", () => {
  const tx = document.getElementById("msgText");
  const menu = document.getElementById("bot-commands-menu");
  const list = document.getElementById("commands-list");

  if (tx) {
    tx.addEventListener("focus", () => {
      setTimeout(() => scrollToBottom("tab-messages"), 300);
    });

    tx.addEventListener("input", (e) => {
      const val = e.target.value;
      const messagesTab = document.getElementById("tab-messages");

      if (messagesTab.dataset.isBot !== "true") {
        if (menu) menu.classList.add("hidden");
        return;
      }

      if (val.startsWith("/")) {
        const spec = messagesTab ? messagesTab.dataset.spec : "";

        // Собираем все доступные строки
        let allLines = [];

        if (spec && spec.includes("[COMMANDS]")) {
          allLines = spec
            .split("[COMMANDS]")[1]
            .split("\n")
            .map((l) => l.trim())
            .filter((l) => l.includes(":") && l.startsWith("/"));
        } else {
          // default spec is one cmd /start which means "start the bot"
          allLines = ["/start::Start bot and get commands"];
        }

        const filtered = allLines.filter((l) => l.toLowerCase().startsWith(val.toLowerCase()));

        if (filtered.length > 0) {
          renderCommands(filtered, list, tx, menu);
          menu.classList.remove("hidden");
        } else {
          menu.classList.add("hidden");
        }
      } else {
        if (menu) menu.classList.add("hidden");
      }
    });
  }
});

function renderCommands(lines, container, input, menu) {
  container.innerHTML = "";
  lines.forEach((line) => {
    const [cmd, arg, desc] = line.split(":");
    const row = document.createElement("div");
    row.className = "command-item px-4 py-2 text-[0.75rem] hover:bg-ghost-purple/30 cursor-pointer flex justify-between items-center border-b border-white/5 last:border-0 transition-colors";
    const displayDesc = arg ? `<span class="text-ghost-rust mr-1">[${arg}]</span>${desc}` : desc;

    row.innerHTML = `
      <span class="text-ghost-neon font-bold">${cmd}</span>
      <span class="text-white/40 italic text-[0.65rem] ml-4">${displayDesc}</span>
    `;

    row.onclick = (e) => {
      e.preventDefault();
      menu.classList.add("hidden");

      if (arg === "") {
        input.value = cmd;
        input.form.requestSubmit();
      } else {
        input.value = cmd + " ";
        input.focus();
        input.placeholder = "Enter " + arg + "...";
      }
    };
    container.appendChild(row);
  });
}

document.addEventListener("click", (e) => {
  const menu = document.getElementById("bot-commands-menu");
  const tx = document.getElementById("msgText");
  if (menu && !menu.contains(e.target) && e.target !== tx) {
    menu.classList.add("hidden");
  }
});

function toggleAttach(show) {
  const container = document.getElementById("attach-container");
  if (show) {
    container.style.width = "44px";
    container.style.opacity = "1";
    container.classList.remove("pointer-events-none");
    document.getElementById("pc-divider").classList.add("hidden");
  } else {
    container.style.width = "0px";
    container.style.opacity = "0";
    container.classList.add("pointer-events-none");
    document.getElementById("pc-divider").classList.remove("hidden");
  }
}

function resetHeight(needed) {
  if (!needed) return;
  const tx = document.getElementById("msgText");
  if (tx) {
    tx.value = "";
    tx.style.height = "44px";
    toggleAttach(true);
  }
}

// Roster SSE Logic
document.body.addEventListener("htmx:sseBeforeMessage", (e) => {
  if (e.detail.type === "Roster") {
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

async function handleFileSelect(input) {
  const file = input.files[0];
  if (!file) return;

  if (file.size > 5 * 1024 * 1024) {
    alert("File too large (max 5MB)");
    return;
  }

  const targetID = document.getElementById("targetID").value;
  if (!targetID) {
    alert("Select peer first");
    return;
  }

  const formData = new FormData();
  formData.append("file", file);
  formData.append("targetID", targetID);
  formData.append("caption", "");

  try {
    const response = await fetch("/send-image", {
      method: "POST",
      body: formData,
    });

    if (response.ok) {
      input.value = "";
    }
  } catch (err) {
    console.error("Upload failed", err);
  }
}

function toggleBotMenu() {
  const tx = document.getElementById("msgText");
  const menu = document.getElementById("bot-commands-menu");

  if (!menu.classList.contains("hidden")) {
    menu.classList.add("hidden");
    return;
  }

  if (!tx.value.startsWith("/")) {
    tx.value = "/";
  }

  tx.focus();
  tx.dispatchEvent(new Event("input"));
}
