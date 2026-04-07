import "./main.css";
import htmx from "htmx.org";
import "htmx-ext-sse";
import "htmx-ext-response-targets";
import Alpine from "alpinejs";
import { createIcons, Paperclip, Send, Ghost, MessageSquare, Terminal, Settings, ChevronLeft, Link2Off, Check, Bot, Link, CodeXml, Menu } from "lucide";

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
  Link2Off,
  Check,
  Link,
  Bot,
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
    version: __APP_VERSION__,
    section: "logs", // start screen
    isGlow: false,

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

      this.section = "chat";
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
      this.$watch("sendIcon", () => {
        this.$nextTick(() => window.refreshIcons());
      });
      // Fix for Android keyboard: scroll to bottom when viewport changes
      if (window.visualViewport) {
        window.visualViewport.addEventListener("resize", () => {
          const targets = document.querySelectorAll("[x-autoscroll]");

          targets.forEach((el) => {
            if (el.offsetParent !== null) {
              requestAnimationFrame(() => {
                el.scrollTop = el.scrollHeight;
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
document.body.addEventListener("htmx:afterOnload", () => window.refreshIcons()); // or afterSwap?

document.body.addEventListener("htmx:sseMessage", (e) => {
  if (["Out", "Roster"].includes(e.detail.type)) {
    requestAnimationFrame(() => window.refreshIcons());
  }

  if (e.detail.type === "Ack") {
    const msgId = e.detail.data;
    const msgEl = document.getElementById("msg-" + msgId);

    if (msgEl) {
      const ackBox = msgEl.querySelector(".ack-status");
      if (ackBox) {
        ackBox.classList.add("active");
        window.refreshIcons();
      }
    }
  }

  if (e.detail.type === "Roster") {
    const match = e.detail.data.match(/id="([^"]+)"/);
    if (match && match[1]) {
      const existing = document.getElementById(match[1]);
      if (existing) existing.remove();
    }
  }
});
