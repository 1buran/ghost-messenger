document.addEventListener("DOMContentLoaded", () => {
  const tx = document.getElementById("msgText");
  if (tx) {
    tx.addEventListener("focus", () => {
      setTimeout(() => scrollToBottom("tab-messages"), 300);
    });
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
