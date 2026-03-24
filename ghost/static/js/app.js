document.addEventListener("DOMContentLoaded", () => {
  lucide.createIcons();
});

document.body.addEventListener("htmx:afterOnLoad", () => {
  lucide.createIcons();
});

function scrollToBottom(id) {
  const el = document.getElementById(id);
  if (el) {
    requestAnimationFrame(() => {
      el.scrollTop = el.scrollHeight;
    });
  }
}

// Fix for Android keyboard: scroll to bottom when viewport changes
if (window.visualViewport) {
  window.visualViewport.addEventListener("resize", () => {
    const chatSection = document.getElementById("section-chat");
    const messages = document.getElementById("tab-messages");

    // Scroll down chat if it opened and visible
    if (chatSection && !chatSection.classList.contains("hidden")) {
      requestAnimationFrame(() => {
        messages.scrollTop = messages.scrollHeight;
      });
    }
  });
}
