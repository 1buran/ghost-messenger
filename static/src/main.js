import "./main.css";
import htmx from "htmx.org";
import "htmx-ext-sse";
import "htmx-ext-response-targets";
import Alpine from "alpinejs";
import { createIcons, Paperclip, Send, Ghost, MessageSquare, Terminal, Settings, ChevronLeft, Check, Bot, CodeXml, Menu, Power } from "lucide";

const icons = {
  Paperclip,
  Send,
  Menu,
  Ghost,
  CodeXml,
  MessageSquare,
  Terminal,
  Settings,
  ChevronLeft,
  Check,
  Bot,
  Power,
};

window.htmx = htmx;
window.Alpine = Alpine;

window.refreshIcons = () => {
  createIcons({ icons });
};

import autoscroll from "./modules/autoscroll.js";

Alpine.directive("autoscroll", autoscroll);

document.addEventListener("alpine:init", () => {
  Alpine.data("ghost", () => ({
    section: "logs", // start screen
    isGlow: false,

    // The screens are sections of one document, so the WebView cannot see them:
    // without a history entry per screen canGoBack() stays false and the Android
    // Back has to ask about exiting on every press. This flag marks the boot
    // transition, which replaces the entry instead of stacking another one on it.
    replaceHistoryEntry: false,

    peer: {
      id: "",
      name: "ghost-xxx",
      isOnline: false,
      isBot: false,
      spec: "",
    },

    msgText: "",
    showCommands: false,

    get currentAction() {
      if (this.msgText.length > 0) {
        if (this.peer.isBot && this.msgText.startsWith("/")) return "COMMANDS";
        return "SEND";
      }
      return this.peer.isBot ? "MENU" : "IDLE";
    },

    get sendIcon() {
      const icons = {
        COMMANDS: "code-xml",
        SEND: "send",
        MENU: "menu",
        IDLE: "send",
      };
      return icons[this.currentAction];
    },

    /**
     * The Android app injects its bridge into the WebView it renders the client
     * in (`window.GhostAndroid`); a browser has no such thing, and nothing to
     * shut down either, so the quit button stays disabled there.
     */
    get isAndroid() {
      return typeof window.GhostAndroid !== "undefined";
    },

    /**
     * Asks the Android app to confirm quitting: the same prompt the Back gesture
     * ends with (Exit, Restart, Cancel), because the button is a shortcut to it,
     * not a second way out. That dialog is native, the page cannot draw it, and in
     * the browser there is nothing to quit — the button is disabled there.
     */
    confirmExit() {
      window.GhostAndroid?.confirmExit();
    },

    submitMessage() {
      const action = this.currentAction;
      const tx = this.$refs.textarea;
      // console.log("Action triggered:", action);

      switch (action) {
        case "MENU":
          this.msgText = "/";
          this.showCommands = true;
          this.$nextTick(() => {
            tx.focus();
            tx.setSelectionRange(1, 1);
          });
          break;

        case "COMMANDS":
        case "SEND":
          tx.focus();
          this.executeSend();
          break;

        case "IDLE":
          this.$refs.textarea.focus();
          break;
        default:
          tx.focus();
      }
    },

    executeSend() {
      const tx = this.$refs.textarea;
      this.showCommands = false;

      window.htmx.trigger(this.$refs.chatForm, "confirmed");

      this.msgText = "";

      this.$nextTick(() => {
        if (tx) {
          tx.style.height = "44px";
          tx.focus();
        }
      });
    },

    get filteredCommands() {
      if (!this.peer.isBot) return [];

      if (!this.msgText.startsWith("/")) return [];

      let allLines = [];
      if (this.peer.spec && this.peer.spec.includes("[COMMANDS]")) {
        allLines = this.peer.spec
          .split("[COMMANDS]")[1]
          .split("\n")
          .map((l) => l.trim())
          .filter((l) => l.includes(":") && l.startsWith("/"));
      } else {
        allLines = ["/start::Start bot and get commands"];
      }

      return allLines.filter((l) => l.toLowerCase().startsWith(this.msgText.toLowerCase()));
    },

    selectCommand(line, refs) {
      const [cmd, arg, desc] = line.split(":");
      if (arg === "") {
        this.msgText = cmd;
        this.$nextTick(() => refs.chatForm.requestSubmit());
      } else {
        this.msgText = cmd + " ";
        this.$nextTick(() => {
          refs.textarea.focus();
          refs.textarea.placeholder = "Enter " + arg + "...";
        });
      }
      this.showCommands = false;
    },

    toggleBotMenu() {
      if (this.showCommands) {
        this.showCommands = false;
        return;
      }
      if (!this.msgText.startsWith("/")) this.msgText = "/";
      this.showCommands = true;
      document.getElementById("msgText").focus();
    },

    async handleFileSelect(e) {
      const file = e.target.files[0];
      if (!file || file.size > 5 * 1024 * 1024) return alert("File too large");

      const formData = new FormData();
      formData.append("file", file);
      formData.append("targetID", this.peer.id);

      await fetch("/send-image", { method: "POST", body: formData });
      e.target.value = "";
      return "";
    },

    updateSpec(bs64) {
      this.peer.spec = this.b64ToUtf8(bs64);
    },

    /**
     * The roster is rendered by the server while the open chat keeps its own copy
     * of the peer, so a peer that only turns out to be a bot later — the
     * specification arrived, the roster was refreshed — would keep the plain send
     * button until it is picked in the roster again. Follow the roster entry, which
     * is where the bot flag and the specification live.
     */
    syncPeerWithRoster() {
      const peerEl = document.getElementById("peer-" + this.peer.id);
      if (!peerEl) return;

      this.peer.isBot = peerEl.classList.contains("is-bot");
      this.peer.spec = this.b64ToUtf8(peerEl.dataset.spec || "");
    },

    selectPeer(id, name) {
      const peerEl = document.getElementById("peer-" + id);
      if (!peerEl) return;

      // Collect data from DOM
      const isOnline = peerEl.classList.contains("online");
      const isBot = peerEl.classList.contains("is-bot");
      const b64Spec = peerEl.dataset.spec || "";

      // Update model
      this.peer = {
        id: id,
        name: name || id.substring(0, 8),
        isOnline: isOnline,
        isBot: isBot,
        spec: this.b64ToUtf8(b64Spec),
      };

      // Sync with HTMX input
      const targetInput = document.getElementById("targetID");
      if (targetInput) targetInput.value = id;

      if (this.section != "chat") this.section = "chat";
    },

    b64ToUtf8(bs64) {
      if (!bs64) return "";
      try {
        const binaryString = atob(bs64);
        const bytes = new Uint8Array(binaryString.length);
        for (let i = 0; i < binaryString.length; i++) {
          bytes[i] = binaryString.charCodeAt(i);
        }
        return new TextDecoder().decode(bytes);
      } catch (err) {
        console.error("❌ Failed to decode SPEC:", err);
        return "";
      }
    },

    triggerWelcomeGlow() {
      if (this.section !== "logs") return;

      setTimeout(() => {
        this.isGlow = true;
        setTimeout(() => {
          // The boot screen is not a place Back should return to: the roster
          // takes its slot in the history instead of being pushed over it.
          this.replaceHistoryEntry = true;
          this.section = "roster";
          setTimeout(() => (this.isGlow = false), 1000);
        }, 2000);
      }, 500);
    },

    async handleFileSelect(e) {
      const file = e.target.files[0];
      if (!file) return "";
      if (file.size > 5 * 1024 * 1024) return "File too large (max 5MB)";

      const formData = new FormData();
      formData.append("file", file);
      formData.append("targetID", this.peer.id);
      formData.append("caption", "");

      try {
        const response = await fetch("/send-image", { method: "POST", body: formData });
        if (response.ok) e.target.value = "";
      } catch (err) {
        console.error("Upload failed", err);
      }
      return "";
    },

    init() {
      // The page is a single document and the screens are sections of it, so
      // nothing tells the WebView that it moved. Mirroring them into the history
      // is what makes the Android Back walk the screens and offer to exit only at
      // the root of the app; pushState entries are part of its back list.
      history.replaceState({ section: this.section }, "");
      window.addEventListener("popstate", (event) => {
        this.section = event.state?.section ?? "logs";
      });
      this.$watch("section", (value) => {
        // The history already moved: this is the popstate settling into the view.
        if (history.state?.section === value) return;

        if (this.replaceHistoryEntry) {
          this.replaceHistoryEntry = false;
          history.replaceState({ section: value }, "");
          return;
        }
        history.pushState({ section: value }, "");
      });

      this.$watch("sendIcon", () => {
        this.$nextTick(() => window.refreshIcons());
      });
      // Fix for Android keyboard: scroll to bottom when viewport changes
      if (window.visualViewport) {
        window.visualViewport.addEventListener("resize", () => {
          const targets = document.querySelectorAll("#chat-messages, #section-logs");

          targets.forEach((el) => {
            if (el.offsetParent !== null) {
              requestAnimationFrame(() => {
                el.scrollTo({
                  top: el.scrollHeight,
                  behavior: "auto",
                });
              });
            }
          });
        });
      }
    },
  }));
});

Alpine.start();

document.addEventListener("DOMContentLoaded", () => window.refreshIcons());
document.body.addEventListener("htmx:afterOnload", () => window.refreshIcons());
document.body.addEventListener("htmx:afterSwap", (e) => {
  window.refreshIcons();

  // The roster list was re-rendered: a peer may have been flagged as a bot since
  // the chat was opened, and the open chat has to follow it.
  if (e.detail?.target?.id === "peer-list") {
    Alpine.$data?.(document.body)?.syncPeerWithRoster?.();
  }
});

document.body.addEventListener("htmx:sseMessage", (e) => {
  if (e.detail.type === "Ack") {
    const msgEl = document.getElementById("msg-" + e.detail.data);
    if (msgEl) msgEl.classList.add("ack");
  }
});
