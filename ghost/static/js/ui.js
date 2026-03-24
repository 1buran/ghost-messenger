function setActive(el) {
  // Remove .active from all buttons in the nav
  document
    .querySelectorAll(".nav-btn")
    .forEach((btn) => btn.classList.remove("active"));
  // Add .active to the clicked one
  el.classList.add("active");
}

function showSection(name) {
  document.getElementById("section-roster").classList.add("hidden");
  document.getElementById("section-chat").classList.add("hidden");
  document.getElementById("section-logs").classList.add("hidden");

  document.getElementById("section-" + name).classList.remove("hidden");
  if (name === "chat") {
    document.getElementById("section-chat").classList.add("flex");
  }

  if (name === "chat" || name === "logs") {
    const scrollTarget = name === "chat" ? "tab-messages" : "section-logs";
    setTimeout(() => scrollToBottom(scrollTarget), 50);
  }

  const navBtn = document.getElementById(
    "nav-" + (name === "chat" ? "roster" : name),
  );
  if (navBtn) {
    setActive(navBtn);
  }

  lucide.createIcons();
}

var clearStatusTimer;
// Clears status text and resets timer
function clearStatus() {
  clearTimeout(clearStatusTimer);
  document.getElementById("alias-ok").innerText = "";
  document.getElementById("alias-error").innerText = "";
}
// Sets a 3s timeout to hide status messages
function timeoutStatus() {
  clearStatusTimer = setTimeout(() => {
    document.getElementById("alias-ok").innerText = "";
    document.getElementById("alias-error").innerText = "";
  }, 3000);
}
