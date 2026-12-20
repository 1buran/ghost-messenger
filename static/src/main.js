import "./main.css";
import htmx from "htmx.org";
import "htmx-ext-sse";
import "htmx-ext-response-targets";
import Alpine from "alpinejs";
import { highlight } from "sugar-high";
import {
  createIcons,
  Paperclip,
  Send,
  Ghost,
  MessageSquare,
  Terminal,
  Settings,
  ChevronLeft,
  ChevronDown,
  ChevronUp,
  ChevronsRight,
  Check,
  Bot,
  CodeXml,
  Menu,
  Monitor,
  MonitorSmartphone,
  TabletSmartphone,
  Power,
  ArrowUpRight,
  X,
  CornerUpRight,
  CheckSquare,
  Square,
  Share2,
  Copy,
  UserPlus,
  EllipsisVertical,
  TagPlus,
  Tags,
  UserX,
  Users,
  ScanSearch,
  Search,
  Hourglass,
  FaceSlightlySmilingPlus,
  PencilLine,
  Trash,
  MessageSquareQuote,
  File as FileIcon,
  FileArchive,
  FileAudio,
  FileCode,
  FileImage,
  FileSpreadsheet,
  FileText,
  FileVideo,
  Download,
} from "lucide";

const icons = {
  Paperclip,
  Send,
  Menu,
  Monitor,
  MonitorSmartphone,
  TabletSmartphone,
  Ghost,
  CodeXml,
  MessageSquare,
  Terminal,
  Settings,
  ChevronLeft,
  ChevronDown,
  ChevronUp,
  ChevronsRight,
  Check,
  Bot,
  Power,
  ArrowUpRight,
  CornerUpRight,
  CheckSquare,
  Square,
  X,
  Share2,
  Copy,
  UserPlus,
  EllipsisVertical,
  TagPlus,
  Tags,
  UserX,
  Users,
  ScanSearch,
  Search,
  Hourglass,
  FaceSlightlySmilingPlus,
  PencilLine,
  Trash,
  MessageSquareQuote,
  File: FileIcon,
  FileArchive,
  FileAudio,
  FileCode,
  FileImage,
  FileSpreadsheet,
  FileText,
  FileVideo,
  Download,
};

window.htmx = htmx;
window.Alpine = Alpine;

window.refreshIcons = () => {
  createIcons({ icons });
};

// refreshIconsIn rescans only the swapped subtree that actually contains an
// icon. OOB progress frames swap a bare <progress> and must not trigger a scan.
function refreshIconsIn(target) {
  if (!target) return;
  if (target.matches?.("[data-lucide]")) {
    window.refreshIcons();
    return;
  }
  if (!target.querySelector?.("[data-lucide]")) return;
  createIcons({ icons, root: target });
}

// highlightCodeIn highlights the code blocks of a freshly inserted subtree.
// The server already escaped the code; sugar-high escapes it again when it
// builds token spans, so assigning innerHTML here is safe. A block is marked
// once and skipped on later scans.
function highlightCodeIn(root) {
  if (!root) return;
  const blocks = root.matches?.(".msg-code[data-lang]")
    ? [root]
    : root.querySelectorAll?.(".msg-code[data-lang]") || [];
  for (const block of blocks) {
    if (block.dataset.highlighted) continue;
    const code = block.querySelector("code");
    if (!code) continue;
    code.innerHTML = highlight(code.textContent || "", { lang: block.dataset.lang });
    block.dataset.highlighted = "true";
  }
}

// A browser without the codec can still play the audio track and leave a
// black video frame without firing error. Treat a missing video frame after
// metadata or playback as an unsupported codec and offer the download.
function showMediaFallback(media) {
  const note = media.closest(".msg-file-card")?.querySelector(".msg-file-media-error");
  if (!note || !note.classList.contains("hidden")) return;
  media.pause();
  media.hidden = true;
  note.classList.remove("hidden");
}

function videoHasFrame(video) {
  return video.videoWidth > 0 && video.videoHeight > 0;
}

document.addEventListener(
  "error",
  (event) => {
    const media = event.target;
    if (!(media instanceof HTMLMediaElement)) return;
    // 3 = decode, 4 = source not supported. Network and aborted errors are
    // transient and must not replace the player with the codec note.
    if (!media.error || (media.error.code !== 3 && media.error.code !== 4)) return;
    showMediaFallback(media);
  },
  true,
);

document.addEventListener(
  "loadedmetadata",
  (event) => {
    const video = event.target;
    if (!(video instanceof HTMLVideoElement) || videoHasFrame(video)) return;
    // Some browsers fill videoWidth a moment after metadata; do not hide a
    // valid video that is still starting.
    setTimeout(() => {
      if (video.isConnected && !videoHasFrame(video)) showMediaFallback(video);
    }, 1500);
  },
  true,
);

document.addEventListener(
  "play",
  (event) => {
    const video = event.target;
    if (!(video instanceof HTMLVideoElement) || videoHasFrame(video)) return;
    setTimeout(() => {
      if (video.isConnected && !videoHasFrame(video) && !video.paused) {
        showMediaFallback(video);
      }
    }, 2000);
  },
  true,
);

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// newUUID returns a canonical UUIDv7. The first 48 bits carry the current Unix
// milliseconds, so FILE ids sort by creation time like server message ids.
function newUUID() {
  if (typeof crypto === "undefined" || typeof crypto.getRandomValues !== "function") {
    throw new Error("secure random generator is unavailable");
  }
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  let ms = Date.now();
  for (let i = 5; i >= 0; i -= 1) {
    bytes[i] = ms % 256;
    ms = Math.floor(ms / 256);
  }
  bytes[6] = (bytes[6] & 0x0f) | 0x70;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = [...bytes].map((b) => b.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

const fileAckWaiters = new Map();

// waitFileAck returns a promise resolved by resolveFileAck: true on the next
// Ack frame for id, false on a Failed frame. Register it before starting the
// transfer, so no frame can arrive before the waiter exists.
function waitFileAck(id) {
  return new Promise((resolve) => {
    fileAckWaiters.set(id, resolve);
  });
}

function resolveFileAck(id, ok) {
  const resolve = fileAckWaiters.get(id);
  if (!resolve) return;
  fileAckWaiters.delete(id);
  resolve(ok);
}

import { isAtBottom, isVisible, scrollToBottom, shouldFollow } from "./modules/scroll.js";
import * as route from "./modules/route.js";

// Forwarding limits mirror handlers/forward.go.
const FORWARD_MESSAGE_LIMIT = 20;
const FORWARD_TARGET_LIMIT = 20;

// Bot HTML buttons carry a full slash command in value: words without
// whitespace, separated by single spaces. The pattern mirrors the sanitizer in
// sse/sanitize.go; the SDK also caps the command length before rendering.
const BOT_BUTTON_COMMAND = /^\/\S+(?: \S+)*$/;
const BOT_BUTTON_COMMAND_MAX = 256;

// The chat scroll state is deliberately outside Alpine's reactive data: the
// templates draw only the unread count, so scroll positions and the anchor must
// not schedule reactive updates on every scroll or SSE frame.
const chatScroll = {
  el: null,
  follow: false,
  atBottom: true,
  anchor: null,
};

// The log scroll state mirrors chatScroll: only the unread count is reactive.
const logsScroll = {
  el: null,
  follow: false,
  atBottom: true,
};

// The clipboard API cannot append, so clicked log lines are accumulated while
// the System Logs screen is open and rewritten as one block on each click.
let copiedLogLines = [];
let logCopiedTimer = 0;

// The bot button form is shared by every button, and htmx reads its fields
// again when a queued rerun starts. One request at a time keeps each click
// bound to the command it set before the trigger.
let botButtonBusy = false;

// The in-flight history request is plain state: an AbortController must not be
// wrapped in Alpine's reactive proxy.
let historyAbort = null;
let syncReloadTimer = null;
let onboardingReloadTimer = null;
const onboardingReloadDelay = 1200;
let historyAppend = false;
let historyAppendAtBottom = false;
let historyUpdateBusy = false;
let historyUpdatePending = false;
let historyUpdatePeer = "";

// The in-flight share request: a second click on another contact must not let a
// slower first response overwrite the dialog.
let shareAbort = null;

/** The chat scroll container; htmx swaps its children, never the element. */
function chatElement() {
  return (chatScroll.el ??= document.getElementById("chat-messages"));
}

/** The log scroll container; htmx appends to #global-logs inside it. */
function logsElement() {
  return (logsScroll.el ??= document.getElementById("section-logs"));
}

/**
 * Rebuilds the composer text of a plain message row. Manual ">" quotes and
 * [lang] ... [/] code blocks keep their markers, so editing a formatted
 * message does not turn them into ordinary lines. Any other element means
 * the row is not plain text.
 */
function composerText(txt) {
  const items = [];
  let prose = "";
  let proseOpen = false;

  const flushProse = () => {
    if (!proseOpen) return;
    items.push({ kind: "prose", text: prose });
    prose = "";
    proseOpen = false;
  };

  for (const node of txt.childNodes) {
    if (node.nodeType === Node.TEXT_NODE) {
      if (node.nodeValue) {
        prose += node.nodeValue;
        proseOpen = true;
      }
    } else if (node.nodeName === "BR") {
      prose += "\n";
      proseOpen = true;
    } else if (node.nodeName === "BLOCKQUOTE" && node.classList.contains("msg-quote")) {
      flushProse();
      const quote = node.innerText
        .split("\n")
        .map((line) => "> " + line)
        .join("\n");
      items.push({ kind: "quote", text: quote });
    } else if (node.nodeType === Node.ELEMENT_NODE && node.classList.contains("msg-code")) {
      flushProse();
      const tag = node.dataset.tag || node.dataset.lang || "code";
      const code = node.querySelector("code")?.textContent ?? "";
      items.push({ kind: "code", text: `[${tag}]\n${code}\n[/]` });
    } else {
      return null;
    }
  }
  flushProse();

  let text = "";
  for (let i = 0; i < items.length; i++) {
    if (i > 0 && (items[i].kind !== "prose" || items[i - 1].kind !== "prose")) {
      text += "\n";
    }
    text += items[i].text;
  }
  return text;
}

// Failed frames carry the message ID. A frame can arrive before the message
// itself, so the ID waits here until its element is swapped in.
const failedMessages = new Set();

// The message menu is shown after the next paint; this token drops a queued
// show when the menu is hidden or retargeted before the frame fires.
let messageMenuShow = 0;

// Native popovers light-dismiss on pointerdown, before the click handler can
// inspect them. Remember the message row that dismissed the menu so a second
// tap on the same row closes it instead of reopening it.
let messageMenuPressedRow = null;

/** Paints an outgoing row as failed; FILE rows also update their state label. */
function markFailedRow(el) {
  el.classList.add("failed");
  const state = el.querySelector(".msg-file-state");
  if (state) state.textContent = "failed";
}

/** Marks an outgoing message as failed, or remembers it until it is rendered. */
function markMessageFailed(id) {
  if (!id) return;

  const el = document.getElementById("msg-" + id);
  if (el) markFailedRow(el);
  else failedMessages.add(id);
}

/** Keeps one DOM row per message id after a history update or live frame. */
function dedupeChatRows() {
  const seen = new Set();
  for (const row of document.querySelectorAll("#chat-messages [data-msg-id]")) {
    const id = row.dataset.msgId;
    if (!id) continue;
    if (seen.has(id)) row.remove();
    else seen.add(id);
  }
}

/** Applies failures that arrived before their message element did. */
function applyPendingFailures() {
  if (failedMessages.size === 0) return;

  for (const id of failedMessages) {
    const el = document.getElementById("msg-" + id);
    if (!el) continue;
    markFailedRow(el);
    failedMessages.delete(id);
  }
}

/** Returns the reaction box of a message, creating it for a live frame. */
function reactionBox(row) {
  const meta = row.querySelector(":scope > .msg-meta") ?? row;
  let box = meta.querySelector(":scope > .reactions");
  if (!box) {
    box = document.createElement("span");
    box.className = "reactions";
    // Reactions lead the meta, before the edit marker.
    meta.prepend(box);
  }
  return box;
}

/**
 * Builds reaction request values from the clicked chip's row. Exposed on
 * `window` because htmx evaluates the `hx-vals` expression in global scope.
 */
window.reactionVals = (chip, code) => {
  const row = chip.closest(".msg-chat");
  if (!row) return {};
  return { messageID: row.dataset.msgId, targetID: row.dataset.peer, code };
};

/** Reads the per-participant reactions stored on the box. */
function parseReactions(box) {
  try {
    const records = JSON.parse(box.dataset.reactions || "[]");
    return new Map(
      records
        .map((record) => [
          String(record.from || ""),
          { code: String(record.code || ""), emoji: String(record.emoji || "") },
        ])
        .filter(([from, reaction]) => from && reaction.code && reaction.emoji),
    );
  } catch {
    return new Map();
  }
}

/** Rebuilds the reaction chips and their per-participant data attribute. */
function renderReactions(box, byFrom) {
  if (byFrom.size === 0) {
    box.remove();
    return;
  }

  const counts = new Map();
  for (const r of byFrom.values()) {
    const entry = counts.get(r.code) || { emoji: r.emoji, count: 0 };
    entry.count += 1;
    counts.set(r.code, entry);
  }

  const reactions = [...counts.entries()].sort(
    ([codeA, entryA], [codeB, entryB]) =>
      entryB.count - entryA.count || (codeA < codeB ? -1 : codeA > codeB ? 1 : 0),
  );
  box.replaceChildren(
    ...reactions.map(([code, entry]) => {
      const r = document.createElement("button");
      r.type = "button";
      r.className = "reaction";
      r.dataset.code = code;
      r.textContent = entry.emoji;
      if (entry.count > 1) {
        const count = document.createElement("span");
        count.className = "reaction-count";
        count.textContent = entry.count;
        r.append(count);
      }
      r.setAttribute("aria-label", entry.count > 1 ? `Reaction ${entry.emoji} ${entry.count}` : `Reaction ${entry.emoji}`);
      r.setAttribute("hx-post", "/react/toggle");
      r.setAttribute("hx-trigger", "click[!this.closest('.is-out')]");
      r.setAttribute("hx-vals", `js:{...reactionVals(this, ${JSON.stringify(code)})}`);
      r.setAttribute("hx-swap", "none");
      r.setAttribute("hx-disabled-elt", "this");
      return r;
    }),
  );

  box.dataset.reactions = JSON.stringify(
    [...byFrom.entries()].map(([from, r]) => ({ from, code: r.code, emoji: r.emoji })),
  );
  htmx.process(box);
}

/**
 * Applies one live reaction. The sender key keeps a participant to a single
 * reaction per message: a new reaction from the same sender replaces the old
 * one. The payload is msgID|from|code|emoji.
 */
function applyReaction(data) {
  const [msgID, from, code, emoji] = String(data || "").split("|");
  if (!msgID || !from || !code || !emoji) return;

  const row = document.getElementById("msg-" + msgID);
  if (!row) return;

  const box = reactionBox(row);
  const byFrom = parseReactions(box);
  byFrom.set(from, { code, emoji });
  renderReactions(box, byFrom);
}

/** Applies one live reaction removal. The payload is msgID|from. */
function applyReactionDelete(data) {
  const [msgID, from] = String(data || "").split("|");
  if (!msgID || !from) return;

  const row = document.getElementById("msg-" + msgID);
  if (!row) return;

  const box =
    row.querySelector(":scope > .msg-meta > .reactions") ||
    row.querySelector(":scope > .reactions");
  if (!box) return;
  const byFrom = parseReactions(box);
  byFrom.delete(from);
  renderReactions(box, byFrom);
}

// How a chat image is sized against the width of the chat: one that fits is
// shown at its intrinsic size, one that is only comparable to the chat takes
// 75% of it, and one that is several times wider fills it. `w-fit` on the box
// already covers the first and the last case; the middle one is what the CSS
// cannot choose, so it is set here.
const IMAGE_FULL_WIDTH_RATIO = 3;
const IMAGE_COMPARABLE_WIDTH = 0.75;

/** Sizes a chat image from its intrinsic width and the width of its column. */
function fitChatImage(img) {
  const box = img.closest(".msg-image-box");
  const available = box?.parentElement?.clientWidth || 0;
  if (!available || !img.naturalWidth) return;

  const ratio = img.naturalWidth / available;
  box.style.width =
    ratio > 1 && ratio < IMAGE_FULL_WIDTH_RATIO
      ? `${Math.round(available * IMAGE_COMPARABLE_WIDTH)}px`
      : "";
}

document.addEventListener("alpine:init", () => {
  Alpine.data("ghost", () => ({
    section: "logs", // start screen
    isGlow: false,

    // The chat has two modes: the global feed (#chat) and one conversation
    // (#chat/<peer>). The peer stays selected for sending in both.
    direct: false,

    // The history page currently in #chat-history: "" is the global feed.
    // It keeps a route change from reloading the same page twice.
    historyKey: null,

    // The cursor the current history page is centered on: "" is the latest
    // page, a cursor is the window opened by a click on a search result.
    historyAt: "",

    // Inline search in the section header. searchOpen shows the form,
    // searchActive says the result list has replaced the chat history.
    searchOpen: false,
    searchActive: false,
    searchQuery: "",

    // The screens are sections of one document, so the WebView cannot see them:
    // without a history entry per screen canGoBack() stays false and the Android
    // Back has to ask about exiting on every press. The fragment is that entry
    // now, and the browser writes it — see `modules/route.js`.

    // Set when the page starts on a chat route: the peer it names has to be
    // resolved before anything else, and the boot console is where the page
    // waits for the roster to bring it in. Every other screen — the console
    // included — lets the welcome glow run its course.
    skipWelcome: false,

    // A route selected a peer the roster has not brought in yet; the roster swap
    // asks for it again.
    pendingPeer: "",

    peer: {
      id: "",
      name: "ghost-xxx",
      isOnline: false,
      isBot: false,
    },

    msgText: "",
    showCommands: false,
    // The command highlighted in the open bot menu by the arrow keys.
    commandSelected: "",
    // The slash command selected from the server-rendered bot menu for the
    // next send; empty means the composer posts a regular message.
    botCommand: "",
    // The last file selection/upload error shown above the composer.
    fileError: "",

    // All Chats quick reply: the next message is aimed at this peer without
    // leaving the global feed.
    quickReplyOpen: false,
    targetPeers: [],

    // The one message attached to the composer by the quick forward action:
    // { id, name, time, preview }. It is sent as a regular FORWARD to the
    // conversation the source message belongs to, followed by the composer text
    // as a separate comment.
    forwardPending: null,

    // Forwarding: while selecting is on, a click on a message toggles its ID in
    // selected; the bar above the composer then opens the recipient picker.
    selecting: false,
    selected: [],
    forwardOpen: false,
    forwardPeers: [],
    forwardTargets: [],
    forwarding: false,

    // The action menu of one message. `id` is the message, `peer` is the
    // recipient of a reaction, `own` hides reactions on our own messages,
    // `editable`/`text` feed the inline editor, and `quoteText`/`forward` feed
    // the quote and quick-forward actions. The popover is anchored to the
    // clicked row in CSS, so there are no coordinates to track here.
    messageMenu: {
      id: "",
      peer: "",
      own: false,
      editable: false,
      text: "",
      quoteText: "",
      forward: null,
    },

    // The message edited in place. The row shows its textarea while `id` is
    // set; there is one editor at a time and closing it drops the draft.
    edit: { id: "", peer: "", text: "" },

    // The quick reaction slot the settings palette is replacing.
    quickSlot: 0,

    // The paired device whose revoke confirmation is open.
    deviceRevoke: { id: "" },

    // The paired device whose peer ID was just copied, with the copy outcome.
    deviceCopyID: "",
    deviceCopyError: false,

    // Identity sharing: /share returns the invite link and /share/qr its PNG.
    // The title names what is being shared; an empty id is this node.
    share: { title: "", link: "", qr: "" },
    shareStatus: "",
    shareError: false,
    identityStatus: "",
    identityError: false,

    // The roster row whose actions menu is open; one menu at a time.
    peerMenu: "",

    // The narrow-screen overflow of the top navigation.
    navMenu: false,

    // Adding a contact: an invite link pasted into Settings, or the
    // #add/<link> fragment the Android app hands over.
    invite: "",
    pendingInvite: "",

    // The pairing link the #pair/<link> fragment puts into Settings. It is only
    // filled in: the Pair button stays the approval.
    pairLink: "",

    get selectionFull() {
      return this.selected.length >= FORWARD_MESSAGE_LIMIT;
    },

    get forwardTargetsFull() {
      return this.forwardTargets.length >= FORWARD_TARGET_LIMIT;
    },

    // The number of messages that arrived while the user was not at the
    // bottom. The position and the first unread element live in `chatScroll`:
    // the badge needs the count, the jump needs the element, and neither has
    // to re-render on every scroll.
    unread: 0,

    // Logs that arrived while the console was scrolled up (or another screen
    // was open). The scroll position lives in `logsScroll`.
    logsUnread: 0,

    // Confirmation after a log line was copied; hidden after 3 seconds.
    logCopied: false,
    logCopyError: false,

    // Incoming messages not seen in their conversation yet. The nav badge shows
    // their sum, the roster shows the count next to each peer.
    unreadPeers: {},

    get unreadTotal() {
      return Object.values(this.unreadPeers).reduce((total, count) => total + count, 0);
    },

    // All Chats without a Quick Reply target is read-only: the composer is
    // hidden and the feed is just watched, not written to.
    get readOnly() {
      return !this.direct && !this.peer.id;
    },

    get currentAction() {
      // A pending quick forward is itself a message, even without a comment.
      if (this.forwardPending) return "SEND";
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

    // A lone slash is not a command yet: keep the send button inactive until
    // the command name is typed or a menu item is chosen.
    get sendDisabled() {
      return this.peer.isBot && !this.forwardPending && this.msgText.trim() === "/";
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

    /**
     * Captures the chat position before an SSE frame is swapped in. The swap
     * has already happened when `htmx:sseMessage` fires, and by then the
     * container is taller, so the decision whether to follow the message has
     * to be made here.
     */
    rememberChatPosition() {
      const el = chatElement();
      chatScroll.follow = Boolean(el) && shouldFollow(el);
    },

    /**
     * Drops the unread counter and the anchor of the first unread message.
     * Called when the user reaches the bottom, opens the chat that fits on
     * screen, or jumps to the first unread message.
     */
    clearUnread() {
      if (this.unread === 0 && !chatScroll.anchor) return;

      const anchor = chatScroll.anchor;
      chatScroll.anchor = null;
      this.unread = 0;
      anchor?.removeAttribute("data-unread-anchor");
    },

    /**
     * Counts a message that arrived while the user was not at the bottom and
     * marks the first of them: the counter jumps to that message, not to the
     * newest one.
     */
    markUnread() {
      const el = chatElement();
      if (!el) return;

      chatScroll.atBottom = false;
      this.unread += 1;

      if (chatScroll.anchor?.isConnected) return;

      const message = el.lastElementChild;
      if (message) {
        chatScroll.anchor = message;
        message.dataset.unreadAnchor = "true";
      }
    },

    /** Captures the log console position before an SSE frame is swapped in. */
    rememberLogsPosition() {
      const el = logsElement();
      logsScroll.follow = Boolean(el) && shouldFollow(el);
    },

    /** Drops the counter of logs that arrived below the viewport. */
    clearLogsUnread() {
      this.logsUnread = 0;
    },

    /** Jumps to the newest log and drops the counter. */
    scrollLogsToBottom() {
      const el = logsElement();
      logsScroll.atBottom = true;
      this.clearLogsUnread();
      if (el) scrollToBottom(el);
    },

    /**
     * Applies the scroll rule to a log frame that has just been swapped in:
     * follow it only while the console is at the bottom, otherwise count it.
     */
    handleLogFrame() {
      const el = logsElement();
      if (!el) return;

      if (logsScroll.follow) {
        logsScroll.atBottom = true;
        this.clearLogsUnread();
        scrollToBottom(el);
        return;
      }

      logsScroll.atBottom = false;
      this.logsUnread += 1;
    },

    /**
     * Copies a clicked log entry. The clipboard API replaces text instead of
     * appending, so lines clicked on the log screen are written as one block.
     */
    async copyLogLine(text) {
      const line = text?.trim();
      if (!line) return;

      copiedLogLines.push(line);
      const ok = await this.copyText(copiedLogLines.join("\n"));
      if (!ok) copiedLogLines.pop();

      this.logCopyError = !ok;
      this.logCopied = true;
      clearTimeout(logCopiedTimer);
      logCopiedTimer = setTimeout(() => {
        this.logCopied = false;
      }, 3000);
    },

    unreadFor(peer) {
      return this.unreadPeers[peer] || 0;
    },

    noteUnread(peer) {
      if (!peer) return;
      this.unreadPeers = {
        ...this.unreadPeers,
        [peer]: (this.unreadPeers[peer] || 0) + 1,
      };
    },

    clearPeerUnread(peer) {
      if (!peer || !this.unreadPeers[peer]) return;
      const unreadPeers = { ...this.unreadPeers };
      delete unreadPeers[peer];
      this.unreadPeers = unreadPeers;
    },

    clearAllUnread() {
      if (this.unreadTotal === 0) return;
      this.unreadPeers = {};
    },

    /** Clears the conversation the user is currently looking at. */
    clearCurrentUnread() {
      if (this.direct) this.clearPeerUnread(this.peer.id);
      else this.clearAllUnread();
    },

    /** Scrolls to the first unread message, or to the bottom if it is gone. */
    scrollToFirstUnread() {
      const first = chatScroll.anchor;
      const el = chatElement();
      this.clearUnread();
      this.clearCurrentUnread();
      chatScroll.atBottom = false;

      if (first?.isConnected) {
        first.scrollIntoView({ behavior: "smooth", block: "start" });
        return;
      }
      if (el) el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
    },

    /**
     * Applies the scroll rule to a frame that has just been swapped into the
     * chat. Incoming messages are counted unless the user was at the bottom;
     * an outgoing message is an explicit action and is always shown.
     */
    /**
     * A history page or a search result list has replaced the chat feed: show
     * its newest message. A target is the match the user opened from a search
     * result list, so the page is scrolled to it instead.
     */
    historyLoaded(target = "") {
      const el = chatElement();
      if (!el) return;

      // A search result list is a snapshot of the history, not a visit to the
      // conversation: show its newest match and leave the unread counters alone.
      if (this.searchActive) {
        chatScroll.atBottom = true;
        scrollToBottom(el);
        return;
      }

      // A search result opens the history around the clicked message, not at
      // its end; the brief highlight shows which line was found.
      if (target) {
        const message = document.getElementById("msg-" + target);
        if (message) {
          chatScroll.atBottom = false;
          message.scrollIntoView({ block: "center" });
          message.classList.add("search-target");
          setTimeout(() => message.classList.remove("search-target"), 2000);
          return;
        }
      }

      chatScroll.atBottom = true;
      this.clearUnread();
      if (this.historyKey === "") this.clearAllUnread();
      else this.clearPeerUnread(this.historyKey);
      scrollToBottom(el);
    },

    /**
     * Loads the history page for the global feed or for one peer. The initial
     * page is requested from here instead of a static `hx-get`, because the
     * fragment route only exists on the client and may name a peer. `at` centers
     * the page on a message cursor; `target` is the row to bring into view.
     */
    /**
     * Appends messages the sync pass stored. A direct chat can use the last
     * rendered row as its cursor. The global feed mixes chats, so a newly
     * synced row may be older than the last global row and an append-after
     * request would silently miss it; reload its latest page instead.
     */
    appendSyncedHistory(peer) {
      if (this.searchActive || this.historyKey === null) return;
      if (this.historyKey !== "" && this.historyKey !== peer) return;
      if (historyUpdateBusy) {
        historyUpdatePending = true;
        historyUpdatePeer = peer;
        return;
      }
      if (this.historyKey === "") {
        this.reloadHistory();
        return;
      }

      const rows = Array.from(document.querySelectorAll("#chat-messages [data-msg-id]"));
      const after = rows.length ? rows[rows.length - 1].dataset.msgId : "";
      const target = document.getElementById("chat-history");
      if (!target) return;
      if (!after) {
        this.reloadHistory();
        return;
      }

      const form = document.getElementById("history-update-params");
      const updater = document.getElementById("history-updates");
      if (!form || !updater) return;
      const days = document.querySelectorAll("#chat-messages .day-sep");
      form.elements.peer.value = this.historyKey;
      form.elements.after.value = after;
      // Patch the rows already on screen: ACK, EDIT, DELETE and reactions are
      // state changes, not rows after the cursor. Leave an open editor or menu
      // alone; new rows still append and the next sync patches the rest.
      const canPatch = !this.edit.id && !this.messageMenu.id;
      form.elements.ids.value = canPatch
        ? rows
            .slice(-100)
            .map((row) => row.dataset.msgId)
            .join(",")
        : "";
      form.elements.day.value = days.length ? days[days.length - 1].dataset.day : "";
      historyUpdateBusy = true;
      historyUpdatePeer = peer;
      historyAppend = true;
      historyAppendAtBottom = isAtBottom(chatElement());
      window.htmx.trigger(updater, "syncMessages");
    },

    /** Reloads the currently visible history after synced events changed it. */
    reloadHistory() {
      if (this.searchActive || this.edit.id || this.messageMenu.id) return;
      const peer = this.historyKey;
      if (peer === null) return;
      this.historyKey = null;
      this.historyAt = "";
      return this.loadHistory(peer);
    },

    async loadHistory(peerID = "", { at = "", target = "" } = {}) {
      if (!at && this.historyKey === peerID && !this.historyAt) return;

      const el = document.getElementById("chat-history");
      if (!el) return;

      // The old page and the old live frames are about to disappear, so a
      // selection, an action menu or the inline editor that pointed at them
      // cannot be used.
      this.closeEdit(false);
      this.closeMessageMenu();
      this.clearForward();
      this.selecting = false;
      this.clearSelected();

      // Frames are appended next to #chat-history. When the route changes, the
      // old live messages must go together with the old history page.
      for (const child of Array.from(el.parentElement.children)) {
        if (child !== el) child.remove();
      }
      this.clearUnread();

      // Drop the previous page before the request starts: without this the
      // old peer's history stays visible until the new response is swapped in.
      el.innerHTML =
        '<div class="text-[0.5rem] opacity-20 italic tracking-[0.4em] mb-6 border-b border-purple-900/20 pb-2">--- LOADING_HISTORY ---</div>';

      this.historyKey = peerID;
      this.historyAt = at;
      historyAbort?.abort();
      const controller = new AbortController();
      historyAbort = controller;

      const params = new URLSearchParams();
      if (peerID) params.set("peer", peerID);
      if (at) params.set("at", at);
      const query = params.toString();
      const url = query ? `/history?${query}` : "/history";

      try {
        // TODO: use htmx when it can express this request's abort and
        // route-race handling; this fetch is the documented exception.
        const response = await fetch(url, { signal: controller.signal });
        if (!response.ok) throw new Error(`history request failed: ${response.status}`);

        const html = await response.text();
        if (controller.signal.aborted || this.historyKey !== peerID || this.historyAt !== at) return;

        el.innerHTML = html;
        window.htmx.process(el);
        window.refreshIcons();
        highlightCodeIn(el);
        this.historyLoaded(target);
      } catch (err) {
        if (err.name === "AbortError") return;
        console.error("❌ Failed to load chat history:", err);
        if (this.historyKey === peerID) {
          this.historyKey = null;
          this.historyAt = "";
        }
      }
    },

    /** Replaces the section header with the inline search form. */
    openSearch() {
      this.navMenu = false;
      this.closeEdit();
      this.closeMessageMenu();
      this.selecting = false;
      this.clearSelected();

      this.searchOpen = true;
      this.searchActive = false;
      this.$nextTick(() => {
        const input = this.$refs.searchInput;
        if (!input) return;
        input.focus();
        input.select();
      });
    },

    /**
     * Hides the search form. A result list that replaced the history is
     * restored to the page the user was on before the search; the header alone
     * closes without touching the history.
     */
    closeSearch(restore = true) {
      if (!this.searchOpen && !this.searchActive) return;

      const hadResults = this.searchActive;
      const peerID = this.historyKey ?? (this.direct ? this.peer.id : "");
      const at = this.historyAt || "";

      // A response that is still on its way must not swap the result list back
      // in after the header has closed. Search requests are synchronized on
      // #chat-history, so the in-flight one is stored there.
      window.htmx.trigger(document.getElementById("chat-history"), "htmx:abort");

      this.searchOpen = false;
      this.searchActive = false;
      this.searchQuery = "";
      if (!hadResults) return;

      this.historyKey = null;
      this.historyAt = "";
      if (restore && this.section === "chat") this.loadHistory(peerID, { at });
    },

    /** Leaves the result list for the history around the clicked message. */
    jumpToSearchResult(row) {
      const hit = row.closest("[data-search-cursor]");
      const cursor = hit?.dataset.searchCursor || "";
      if (!cursor) return;

      const id = row.dataset.msgId || "";
      const peerID = this.direct ? this.peer.id : "";
      this.closeSearch(false);
      this.loadHistory(peerID, { at: cursor, target: id });
    },

    /** Opens All Chats in its read-only state. */
    openFeed() {
      this.closeSearch(false);
      this.pendingPeer = "";
      this.section = "chat";
      this.clearTarget();
      this.clearAllUnread();
      this.loadHistory("");
    },

    handleChatFrame(type, peer = "") {
      const el = chatElement();
      if (!el) return;

      if (type === "Out") {
        this.clearUnread();
        this.clearCurrentUnread();
        chatScroll.atBottom = true;
        scrollToBottom(el);
        return;
      }

      if (chatScroll.follow) {
        chatScroll.atBottom = true;
        this.clearUnread();
        this.clearCurrentUnread();
        scrollToBottom(el);
        return;
      }

      if (type === "In") {
        this.markUnread();
        this.noteUnread(peer || (this.direct ? this.peer.id : ""));
      }
    },

    submitMessage() {
      if (this.sendDisabled) return;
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
      this.clearForward();

      this.$nextTick(() => {
        this.botCommand = "";
        if (tx) {
          tx.style.height = "44px";
          tx.focus();
        }
      });
    },

    selectCommand(event) {
      const item = event.currentTarget;
      const command = item.dataset.command || "";
      const arg = item.dataset.arg || "";

      this.botCommand = command;
      if (arg === "") {
        this.msgText = command;
        this.$nextTick(() => this.$refs.chatForm.requestSubmit());
      } else {
        this.msgText = command + " ";
        this.$nextTick(() => {
          this.$refs.textarea.focus();
          this.$refs.textarea.placeholder = "Enter " + arg + "...";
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

    /** The command prefix typed so far, used to filter the bot menu. */
    get commandQuery() {
      return this.msgText.trimStart().toLowerCase();
    },

    /** Reports whether a server-rendered bot command matches the typed prefix. */
    commandMatches(command) {
      const query = this.commandQuery;
      return !query || String(command || "").toLowerCase().startsWith(query);
    },

    /** Reports whether at least one command of the menu matches the typed prefix. */
    botMenuMatched(menu) {
      return Array.from(menu.querySelectorAll(".command-item")).some((item) =>
        this.commandMatches(item.dataset.command),
      );
    },

    /**
     * Moves the highlighted command in the open bot menu by one visible item;
     * the first Down selects the first match and Up selects the last, and both
     * wrap around the filtered list.
     */
    moveBotMenu(step) {
      if (!this.showCommands || !this.peer.isBot) return false;
      const menu = document.getElementById("bot-menu");
      if (!menu) return false;
      const items = Array.from(menu.querySelectorAll(".command-item")).filter((item) =>
        this.commandMatches(item.dataset.command),
      );
      if (items.length === 0) return false;

      let index = items.findIndex((item) => item.dataset.command === this.commandSelected);
      if (index === -1) index = step > 0 ? 0 : items.length - 1;
      else index = (index + step + items.length) % items.length;

      this.commandSelected = items[index].dataset.command || "";
      items[index].scrollIntoView({ block: "nearest" });
      return true;
    },

    /** Clicks the highlighted command; reports whether Enter was consumed. */
    selectBotMenuCommand() {
      if (!this.showCommands || !this.peer.isBot || !this.commandSelected) return false;
      const menu = document.getElementById("bot-menu");
      if (!menu) return false;
      const item = Array.from(menu.querySelectorAll(".command-item")).find(
        (el) => el.dataset.command === this.commandSelected && this.commandMatches(el.dataset.command),
      );
      if (!item) return false;
      item.click();
      return true;
    },

    /**
     * The roster is rendered by the server while the open chat keeps its own copy
     * of the peer, so a peer that turns out to be a bot later or goes online and
     * offline — the specification arrived, the roster was refreshed — would keep
     * the stale header and send button until it is picked in the roster again.
     * Follow the roster entry, which is where all of that state lives.
     */
    syncPeerWithRoster() {
      const peerEl = document.getElementById("peer-" + this.peer.id);
      if (!peerEl) return;

      const wasBot = this.peer.isBot;
      this.peer.isOnline = peerEl.classList.contains("online");
      this.peer.isBot = peerEl.classList.contains("is-bot");
      if (this.peer.isBot && !wasBot) this.refreshBotMenu();
    },

    /**
     * Reloads the server-rendered bot menu when the open peer turns into a bot
     * after the chat was opened — the protocol check or the manifest arrived
     * later. A menu already loaded for this peer is left alone.
     */
    refreshBotMenu() {
      if (!this.direct || !this.peer?.id || !this.peer.isBot) return;
      const menu = document.getElementById("bot-menu");
      if (!menu) return;
      if (menu.dataset.peer === this.peer.id && menu.querySelector(".command-item")) return;
      window.htmx.ajax("GET", "/bot-menu?peer=" + encodeURIComponent(this.peer.id), {
        target: "#bot-menu",
        swap: "outerHTML",
      });
    },

    /**
     * A direct chat accepts only message frames of its peer. Service frames
     * (meet, alert, info) stay global; ACK and Spec target the hidden input and
     * are filtered elsewhere. The peer comes from the data-peer attribute on
     * the message row.
     */
    framePeer(data) {
      // The peer attribute is near the top; image frames carry a large base64
      // body after it, so there is no reason to scan the whole frame.
      const match = /data-peer="([^"]*)"/.exec((data || "").slice(0, 512));
      return match ? match[1] : "";
    },

    /** Returns the message id carried by a live In/Out frame. */
    frameMessageID(data) {
      const match = /data-msg-id="([^"]+)"/.exec((data || "").slice(0, 512));
      return match ? match[1] : "";
    },

    /** Reports whether the rendered message rows follow UUIDv7 order. */
    messagesOrdered() {
      let previous = "";
      for (const row of document.querySelectorAll("#chat-messages [data-msg-id]")) {
        const id = row.dataset.msgId || "";
        if (previous && id < previous) return false;
        previous = id;
      }
      return true;
    },

    rejectFrame(type, peer) {
      // A search result list is a snapshot: a live frame would land after it and
      // mix a conversation with the matches. Closing the search reloads the
      // history, which brings the missed messages in.
      if (this.searchActive) return type === "In" || type === "Out";
      if (!this.direct || (type !== "In" && type !== "Out")) return false;
      return Boolean(peer && peer !== this.peer.id);
    },

    /** Reads the peer row from the roster so both modes share one copy. */
    peerData(id, name) {
      const peerEl = document.getElementById("peer-" + id);
      if (!peerEl) return null;

      return {
        id: id,
        name: name || id.substring(0, 8),
        isOnline: peerEl.classList.contains("online"),
        isBot: peerEl.classList.contains("is-bot"),
      };
    },

    /** Chooses the Quick Reply recipient in All Chats. */
    selectTarget(id, name) {
      const peer = this.peerData(id, name);
      if (!peer) return;

      this.closeMessageMenu();
      this.clearForward();
      this.direct = false;
      this.peer = peer;
      this.quickReplyOpen = false;
      this.showCommands = false;

      const targetInput = document.getElementById("targetID");
      if (targetInput) targetInput.value = id;

      if (this.section != "chat") this.section = "chat";
    },

    /** Leaves Quick Reply and returns All Chats to its read-only state. */
    clearTarget() {
      this.closeMessageMenu();
      this.clearForward();
      this.direct = false;
      this.peer = {
        id: "",
        name: "ghost-xxx",
        isOnline: false,
        isBot: false,
      };
      this.quickReplyOpen = false;
      this.showCommands = false;
      this.msgText = "";

      const targetInput = document.getElementById("targetID");
      if (targetInput) targetInput.value = "";

      const textarea = this.$refs.textarea;
      if (textarea) {
        textarea.value = "";
        textarea.style.height = "44px";
      }
    },

    /** Opens the DM of the current Quick Reply target. */
    openDirect() {
      if (!this.peer.id) return;
      this.selectPeer(this.peer.id, this.peer.name);
    },

    /** Shows the roster peers in the Quick Reply menu. */
    toggleQuickReply() {
      if (this.quickReplyOpen) {
        this.quickReplyOpen = false;
        return;
      }

      this.showCommands = false;
      this.targetPeers = this.rosterPeers();
      this.quickReplyOpen = true;
    },

    /** Reads the rendered roster rows, the shared source of Quick Reply and forwarding. */
    rosterPeers() {
      return Array.from(document.querySelectorAll("#peer-list .peer-id-box")).map((el) => ({
        id: el.dataset.peer || el.id.replace(/^peer-/, ""),
        name: el.querySelector(".peer-alias")?.textContent?.trim() || el.id.slice(5),
      }));
    },

    /** Enters or leaves the message selection mode used by forwarding. */
    toggleSelecting() {
      this.closeMessageMenu();
      this.selecting = !this.selecting;
      if (!this.selecting) this.clearSelected();
    },

    /** Drops the pending selection and closes the recipient picker. */
    clearSelected() {
      for (const el of document.querySelectorAll("#chat-messages [data-msg-id].selected")) {
        el.classList.remove("selected");
      }
      this.selected = [];
      this.forwardOpen = false;
      this.forwardPeers = [];
      this.forwardTargets = [];
    },

    /** Routes a chat click either to search, forwarding selection or the usual actions. */
    handleChatClick(event) {
      // The editor owns clicks inside it: they must not open the row menu or
      // toggle a forwarding selection.
      if (event.target.closest(".msg-edit")) return;

      if (this.searchActive) {
        // The list belongs to the search form: keep the click from closing the
        // header. A message row opens the history around it instead of the menu.
        if (event.target.closest("#chat-history")) event.stopPropagation();
        const row = event.target.closest(".msg-chat[data-msg-id]");
        if (row) {
          event.preventDefault();
          this.jumpToSearchResult(row);
        }
        return;
      }

      if (!this.selecting) {
        const row = event.target.closest(".msg-chat[data-msg-id]");
        const pressedRow = messageMenuPressedRow;
        messageMenuPressedRow = null;

        this.closeMessageMenu();
        if (this.pressBotButton(event)) {
          event.preventDefault();
          return;
        }
        if (this.pickMessagePeer(event)) return;
        if (this.openImage(event)) return;
        if (event.target.closest("a, button")) return;
        if (row && pressedRow === row && row.dataset.msgId === this.messageMenu.id) return;
        this.openMessageMenu(event);
        return;
      }

      const el = event.target.closest(".msg-chat[data-msg-id]");
      if (!el?.dataset.msgId || el.classList.contains("deleted")) return;

      const id = el.dataset.msgId;
      const index = this.selected.indexOf(id);
      if (index >= 0) {
        this.selected.splice(index, 1);
        el.classList.remove("selected");
        return;
      }
      if (this.selectionFull) return;
      this.selected.push(id);
      el.classList.add("selected");
    },

    /**
     * Sends a quick-command button of a bot HTML message as the user. The
     * button value is the full command and its first token is the typed bot
     * command name, so /send-bot builds the same frame as a command picked
     * from the bot menu. Reports whether the click belonged to a valid button.
     */
    pressBotButton(event) {
      const button = event.target.closest(".bot-button");
      if (!button) return false;
      if (botButtonBusy) return true;

      const command = String(button.value || "").trim();
      if (!command || command.length > BOT_BUTTON_COMMAND_MAX || !BOT_BUTTON_COMMAND.test(command)) {
        return false;
      }

      const row = button.closest(".msg-chat[data-peer]");
      const peer = row?.dataset.peer || "";
      const form = this.$refs.botButtonForm;
      if (!peer || !form) return false;

      form.elements.targetID.value = peer;
      form.elements.botCommand.value = command.split(" ")[0];
      form.elements.msgText.value = command;

      botButtonBusy = true;
      const buttons = document.querySelectorAll(".bot-button");
      for (const el of buttons) el.disabled = true;
      form.addEventListener(
        "htmx:afterRequest",
        () => {
          botButtonBusy = false;
          for (const el of buttons) el.disabled = false;
        },
        { once: true },
      );
      window.htmx.trigger(form, "confirmed");
      return true;
    },

    /**
     * Shows the action menu next to one message. The menu is a native popover
     * anchored to the row: the browser positions and light-dismisses it, and a
     * second tap on the same row hides it instead of reopening it.
     */
    openMessageMenu(event) {
      const row = event.target.closest(".msg-chat[data-msg-id]");
      if (!row?.dataset.msgId || row.classList.contains("deleted")) return false;

      const peer = row.dataset.peer || "";
      if (!peer) return false;

      const menu = this.$refs.msgMenu;
      if (!menu) return false;

      // One anchored row at a time: the CSS anchor name is shared by all rows.
      document.querySelector(".msg-chat.msg-anchor")?.classList.remove("msg-anchor");
      row.classList.add("msg-anchor");

      // TODO: edit images, forwards and formatted HTML. The domain already
      // accepts IMAGE, FORWARD and HTML replacements, but the inline editor is
      // a textarea and POST /edit always submits TEXT. An image needs either
      // caption-only editing (keep Blob and type) or a file-picker flow; a
      // forward needs a composite editor, and an HTML row would lose its markup.
      // Until then only a plain text row of our own is editable; a deleted row
      // has no payload.
      const txt = row.querySelector(":scope > div > .txt") || row.querySelector(":scope > .txt");
      const raw = txt ? composerText(txt) : null;
      const editable =
        row.classList.contains("is-out") &&
        !row.classList.contains("is-forward") &&
        !row.querySelector(".msg-image-box") &&
        raw !== null;

      // The quote copies the visible body; the quick forward previews the same
      // text but sends the full stored message by ID. For a captionless image
      // or a forward without text the fallback keeps both actions meaningful.
      const body = row.querySelector(".txt, .forward-body");
      const visible = (body?.innerText || "").trim();
      const image = row.querySelector(".msg-image-box");
      const forwarded = row.classList.contains("is-forward");
      const fallback = image ? "Photo" : forwarded ? "Forwarded message" : "Message";
      const peerName = row.querySelector(".name")?.textContent?.trim() || "";
      const author = row.classList.contains("is-out")
        ? document.getElementById("myAlias")?.value.trim() || "You"
        : peerName;
      const time = row.querySelector(".ts")?.textContent?.trim() || "";

      this.messageMenu = {
        id: row.dataset.msgId,
        peer,
        own: row.classList.contains("is-out"),
        editable,
        text: editable ? raw : "",
        quoteText: visible || fallback,
        forward: {
          name: peerName,
          author,
          time,
          preview: (visible || fallback).replace(/\s+/g, " ").trim(),
        },
      };
      if (menu.matches(":popover-open")) menu.hidePopover();

      // Chromium reuses the previous fallback side when a popover is retargeted
      // in the same frame, so wait until the hidden state has been painted.
      const show = ++messageMenuShow;
      requestAnimationFrame(() =>
        requestAnimationFrame(() => {
          if (show === messageMenuShow) menu.showPopover();
        }),
      );
      return true;
    },

    /** Hides the quick-reaction menu. */
    closeMessageMenu() {
      messageMenuShow += 1;

      const menu = this.$refs.msgMenu;
      if (menu?.matches(":popover-open")) menu.hidePopover();
    },

    /** Inserts the selected message as a manual "> " quote into the draft. */
    quoteMessage() {
      const { id, peer, quoteText, forward } = this.messageMenu;
      if (!id || !peer || !quoteText || !forward) return;

      if (this.direct) {
        if (this.peer.id !== peer) return;
      } else if (this.peer.id !== peer) {
        this.selectTarget(peer, forward.name);
        if (this.peer.id !== peer) return;
      }

      this.closeMessageMenu();
      const quote = quoteText.split("\n").map((line) => "> " + line).join("\n") + "\n\n";
      const draft = this.msgText;
      this.msgText = quote + draft;
      this.showCommands = false;
      this.quickReplyOpen = false;

      this.$nextTick(() => {
        const tx = this.$refs.textarea;
        if (!tx) return;
        tx.focus();
        // An empty draft leaves the caret right after the quote; a non-empty
        // one stays at its end, so the quote is inserted above it.
        const caret = draft.trim() ? this.msgText.length : quote.length;
        tx.setSelectionRange(caret, caret);
      });
    },

    /** Attaches the selected message to the composer for a quick forward. */
    forwardMessage() {
      const { id, peer, forward } = this.messageMenu;
      if (!id || !peer || !forward) return;

      if (this.direct) {
        if (this.peer.id !== peer) return;
      } else if (this.peer.id !== peer) {
        this.selectTarget(peer, forward.name);
        if (this.peer.id !== peer) return;
      }

      this.forwardPending = {
        id,
        name: forward.author,
        time: forward.time,
        preview: forward.preview,
      };
      this.closeMessageMenu();
      this.$nextTick(() => this.$refs.textarea?.focus());
    },

    /** Drops the pending quick forward, keeping the composer text. */
    clearForward() {
      this.forwardPending = null;
    },

    /**
     * Asks for confirmation before deleting the message selected in the menu.
     * The native dialog keeps Back/Esc from leaving the chat behind the
     * question.
     */
    openDeleteDialog() {
      if (!this.messageMenu.id || !this.messageMenu.peer) return;
      this.closeMessageMenu();

      const dialog = this.$refs.deleteDialog;
      if (!dialog || dialog.open) return;
      dialog.showModal();
      history.pushState({ ghostDelete: true }, "");
    },

    /** Closes the delete confirmation dialog. */
    closeDeleteDialog() {
      this.$refs.deleteDialog?.close();
    },

    /** Opens the revoke confirmation for one paired device. */
    openDeviceRevoke(id) {
      if (!id) return;
      this.deviceRevoke.id = id;
      const dialog = this.$refs.deviceRevokeDialog;
      if (!dialog || dialog.open) return;
      dialog.showModal();
      history.pushState({ ghostDeviceRevoke: true }, "");
    },

    /** Closes the revoke confirmation dialog. */
    closeDeviceRevokeDialog() {
      this.$refs.deviceRevokeDialog?.close();
    },

    /**
     * Opens the shared inline editor below the message selected in the menu.
     * Only our own text rows reach this point. The extra history entry makes
     * Back close the editor instead of leaving the chat.
     */
    openEdit() {
      const { id, peer, text, editable, own } = this.messageMenu;
      if (!own || !editable || !id || !peer) return;

      const row = document.getElementById("msg-" + id);
      const form = this.$refs.editForm;
      if (!row || !form) return;

      this.closeMessageMenu();
      this.edit = { id, peer, text };
      history.pushState({ ghostEdit: true }, "");

      form.querySelector(".msg-edit-status")?.replaceChildren();
      row.classList.add("is-editing");
      row.after(form);

      this.$nextTick(() => {
        const input = form.querySelector("textarea");
        if (!input) return;
        input.focus();
        input.setSelectionRange(input.value.length, input.value.length);
        this.keepEditorVisible(input);
      });
    },

    /** Returns the shared editor to its hidden parking slot. */
    parkEdit() {
      const park = document.getElementById("msg-edit-park");
      const form = this.$refs.editForm;
      if (park && form && form.parentElement !== park) park.append(form);
    },

    /**
     * Closes the inline editor and drops the draft. `back` is false when the
     * caller owns the history transition, so the close must not pop it again.
     */
    closeEdit(back = true) {
      if (!this.edit.id) return;

      document.getElementById("msg-" + this.edit.id)?.classList.remove("is-editing");
      this.parkEdit();
      this.edit = { id: "", peer: "", text: "" };
      if (back && history.state?.ghostEdit) history.back();
    },

    /**
     * Scrolls the chat just enough to keep the growing editor above the
     * composer; an editor that already fits does not move the view.
     */
    keepEditorVisible(textarea) {
      const chat = textarea.closest("#chat-messages");
      const form = textarea.closest(".msg-edit");
      if (!chat || !form) return;

      const overflow = form.getBoundingClientRect().bottom - chat.getBoundingClientRect().bottom;
      if (overflow > 0) {
        chat.scrollTo({ top: chat.scrollTop + overflow, behavior: "instant" });
      }
    },

    /**
     * Opens the full reaction palette for the message selected in the menu.
     * The native dialog gives the palette its own scroll and keeps Back/Android
     * Back closing the picker instead of leaving the chat.
     */
    openEmojiPicker() {
      if (this.messageMenu.own || !this.messageMenu.id || !this.messageMenu.peer) return;
      this.closeMessageMenu();

      const picker = this.$refs.emojiPicker;
      if (!picker || picker.open) return;
      picker.showModal();
      history.pushState({ ghostEmojiPicker: true }, "");
    },

    /** Closes the full reaction palette. */
    closeEmojiPicker() {
      this.$refs.emojiPicker?.close();
    },

    /** Opens the palette to replace one slot of the quick row. */
    openQuickPicker(slot) {
      this.quickSlot = slot;

      const picker = this.$refs.quickPicker;
      if (!picker || picker.open) return;
      picker.showModal();
      history.pushState({ ghostQuickPicker: true }, "");
    },

    /** Closes the quick reaction palette. */
    closeQuickPicker() {
      this.$refs.quickPicker?.close();
    },

    /** Opens the multi-recipient picker for the selected messages. */
    openForward() {
      if (this.selected.length === 0) return;
      this.forwardPeers = this.rosterPeers();
      this.forwardOpen = true;
      this.$nextTick(() => window.refreshIcons());
    },

    /** Toggles one recipient in the forwarding picker. */
    toggleForwardPeer(id) {
      if (!id) return;
      const index = this.forwardTargets.indexOf(id);
      if (index >= 0) {
        this.forwardTargets.splice(index, 1);
        return;
      }
      if (this.forwardTargetsFull) return;
      this.forwardTargets.push(id);
    },

    /** Reports whether the forwarding picker has selected a recipient. */
    isForwardTarget(id) {
      return this.forwardTargets.includes(id);
    },

    /** Settles the native htmx forward request. */
    forwardDone(event) {
      this.forwarding = false;
      if (!event.detail.successful) {
        alert("Failed to forward messages");
        return;
      }
      this.selecting = false;
      this.clearSelected();
      this.forwardOpen = false;
    },

    /** Reads the target from the clicked menu row, away from the x-for scope. */
    selectTargetFromMenu(event) {
      const el = event.currentTarget;
      this.selectTarget(el.dataset.peer, el.dataset.name || "");
    },

    /** A name click enters DM inside a direct chat, but only picks a target in All Chats. */
    pickMessagePeer(event) {
      const el = event.target.closest(".name");
      // A name inside the rendered body belongs to bot HTML, not to the
      // message header that switches the conversation.
      if (!el || el.closest(".txt, .forward-body")) return false;

      if (this.direct) {
        this.selectPeer(el.dataset.peer, el.dataset.name);
        return true;
      }
      this.selectTarget(el.dataset.peer, el.dataset.name);
      return true;
    },

    /**
     * Shows a chat image over the whole screen. The viewer is a native
     * `<dialog>`: it lives in the top layer, the browser handles Esc and the
     * focus trap, and the Android WebView gets the same modal without a
     * library. The extra history entry makes Back — the browser's and the
     * Android gesture, which calls WebView.goBack() — close the viewer instead
     * of leaving the chat.
     */
    openImage(event) {
      const img = event.target.closest(".msg-image");
      if (!img) return false;

      this.$refs.imageFull.src = img.src;
      this.$refs.imageFull.alt = img.alt;
      this.$refs.imageViewer.showModal();
      history.pushState({ ghostViewer: true }, "");
      return true;
    },

    closeImage() {
      this.$refs.imageViewer.close();
    },

    selectPeer(id, name) {
      const peer = this.peerData(id, name);
      if (!peer) return;

      this.closeSearch(false);
      this.direct = true;
      this.peer = peer;
      this.quickReplyOpen = false;
      this.showCommands = false;
      this.peerMenu = "";

      const targetInput = document.getElementById("targetID");
      if (targetInput) targetInput.value = id;

      if (this.section != "chat") this.section = "chat";
      this.clearPeerUnread(id);
      this.loadHistory(id);
    },

    /**
     * The screen as the fragment it is shown at. The URL itself belongs to
     * `modules/route.js`; this is the model side of it, and the `$watch` in
     * `init` mirrors it into the address bar.
     */
    get screen() {
      return route.hash(this.section, this.direct ? this.peer.id : "");
    },

    /**
     * Follows a route: a chat route selects the peer a reply is aimed at, any
     * other screen is taken as it is. That peer may arrive after the route did —
     * the roster is swapped in over SSE — so `openPeer` waits for it.
     */
    applyRoute({ section, peer }) {
      this.navMenu = false;
      this.closeEdit(false);
      this.closeSearch(false);
      const invite = route.invite();
      if (invite) {
        this.applyInvite(invite);
        return;
      }

      const pair = route.pair();
      if (pair) {
        this.applyPair(pair);
        return;
      }

      this.direct = Boolean(peer);
      this.pendingPeer = peer;
      if (peer) {
        this.openPeer(peer);
        return;
      }
      this.section = section || "logs";
      if (this.section === "chat") {
        this.clearTarget();
        this.loadHistory("");
      }
    },

    /**
     * Selects the peer a route points at, as soon as the roster has rendered it:
     * a route can arrive before the peer does, and `reconcileRoute` comes back to
     * it when the roster is there.
     */
    openPeer(id) {
      if (!id) return;

      const peerEl = document.getElementById("peer-" + id);
      if (!peerEl) return;

      this.pendingPeer = "";
      const name = peerEl.querySelector(".peer-alias")?.textContent?.trim() || "";
      this.selectPeer(id, name);
    },

    /**
     * The roster has just been rendered, and a route may have been waiting for
     * its peer to arrive with it: the peer is either there now, or it is a
     * contact that is gone — and the route goes with it, instead of leaving the
     * user on a screen that cannot be shown.
     */
    reconcileRoute() {
      if (!this.pendingPeer) return;

      if (document.getElementById("peer-" + this.pendingPeer)) {
        this.openPeer(this.pendingPeer);
        return;
      }
      route.go("roster", "", { replace: true });
    },

    triggerWelcomeGlow() {
      if (this.skipWelcome) return;
      if (this.section !== "logs") return;

      setTimeout(() => {
        this.isGlow = true;
        setTimeout(() => {
          // The boot screen is not a place Back should return to: the roster
          // takes its slot in the history instead of being pushed over it.
          route.go("roster", "", { replace: true });
          setTimeout(() => (this.isGlow = false), 1000);
        }, 2000);
      }, 500);
    },

    async handleFileSelect(e) {
      // The quick forward owns the composer; the user must cancel it before
      // attaching a file, otherwise the file would silently lose the forward.
      if (this.forwardPending) {
        e.target.value = "";
        return "";
      }
      const file = e.target.files[0];
      if (!file) return "";
      e.target.value = "";
      if (!this.peer.id) return "";
      this.fileError = "";

      // Small images keep the existing inline IMAGE path. Everything else,
      // including large images, goes through the resumable FILE transfer.
      if (file.type.startsWith("image/") && file.size <= 5 * 1024 * 1024) {
        const formData = new FormData();
        formData.append("file", file);
        formData.append("targetID", this.peer.id);
        formData.append("caption", "");

        try {
          // TODO: this is an exception while the file picker and the
          // multipart form are not owned by htmx.
          const response = await fetch("/send-image", { method: "POST", body: formData });
          if (!response.ok) throw new Error(await response.text());
        } catch (err) {
          console.error("Upload failed", err);
          const message = err instanceof Error ? err.message.trim() : "";
          this.fileError = message ? `Failed to send the image: ${message}` : "Failed to send the image";
        }
        return "";
      }

      await this.sendFile(file);
      return "";
    },

    /**
     * sendFile starts a FILE transfer. The original File is read slice by
     * slice; the Go node forwards each slice to the peer, so no full copy is
     * written locally.
     */
    async sendFile(file) {
      const id = newUUID();
      const caption = this.msgText.trim();
      // Register the waiter before the start request: the Ack frame can arrive
      // before the start response has been read.
      const ready = waitFileAck(id);

      try {
        // TODO: resumable FILE transfer needs a JSON start request and explicit
        // ACK waiting, which htmx does not own.
        const response = await fetch("/send-file/start", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            id,
            targetID: this.peer.id,
            name: file.name,
            size: file.size,
            mime: file.type || "application/octet-stream",
            caption,
          }),
        });
        if (!response.ok) throw new Error(await response.text());
        this.msgText = "";
        if (!(await ready)) return;
        await this.uploadFile(id, file);
      } catch (err) {
        fileAckWaiters.delete(id);
        console.error("File upload failed", err);
        const message = err instanceof Error ? err.message.trim() : "";
        this.fileError = message ? `Failed to send the file: ${message}` : "Failed to send the file";
      }
    },

    /**
     * uploadFile streams file slices from the last acknowledged offset until
     * the receiver confirms the whole file. The id is fresh, so the transfer
     * has no cursor yet and starts at zero.
     */
    async uploadFile(id, file) {
      let offset = 0;

      for (;;) {
        if (offset >= file.size) {
          this.setFileProgress(id, file.size, file.size);
          return;
        }
        const result = await this.uploadSlice(id, offset, file);
        if (result.offset >= file.size) {
          this.setFileProgress(id, file.size, file.size);
          return;
        }
        if (result.status && result.status !== "delivered") return;
        offset = result.offset;
        await sleep(1000);
      }
    },

    /** uploadSlice sends the file from offset as the body of one request. */
    async uploadSlice(id, offset, file) {
      try {
        // TODO: raw resumable chunks and their offset response are a streaming
        // protocol; htmx requests cannot carry this loop.
        const response = await fetch(`/send-file/body?id=${encodeURIComponent(id)}&offset=${offset}`, {
          method: "PUT",
          headers: { "Content-Type": "application/octet-stream" },
          body: file.slice(offset),
        });
        const payload = await response.json().catch(() => null);
        return {
          offset: payload?.offset ?? offset,
          status: payload?.status ?? "",
        };
      } catch {
        return { offset, status: "" };
      }
    },

    /** setFileProgress fills the outgoing FILE row progress bar. */
    setFileProgress(id, done, total) {
      const bar = document.getElementById(`file-progress-${id}`);
      if (bar) bar.value = total > 0 ? Math.min(100, Math.floor((done * 100) / total)) : 100;
      if (done < total) return;

      const row = document.getElementById(`msg-${id}`);
      const state = row?.querySelector(".msg-file-state");
      if (state) state.textContent = "sent";
    },

    /** Loads the invite of this node (empty id) or of a saved contact. */
    async openShare(id = "", name = "") {
      const named = name && !name.startsWith("ghost-");
      this.share = {
        title: id ? (named ? `Share ${name}` : "Share contact") : "Share my contact",
        link: "",
        qr: "",
      };
      this.shareStatus = "";
      this.shareError = false;

      shareAbort?.abort();
      const controller = new AbortController();
      shareAbort = controller;

      try {
        const suffix = id ? `?id=${encodeURIComponent(id)}` : "";
        // TODO: the share link is plain text and needs abort handling; this is
        // the documented exception until it gets an htmx fragment.
        const response = await fetch(`/share${suffix}`, { signal: controller.signal });
        if (!response.ok) throw new Error(`share request failed: ${response.status}`);
        const link = (await response.text()).trim();
        if (controller.signal.aborted) return;
        this.share.link = link;
        this.share.qr = `/share/qr${suffix}`;
      } catch (err) {
        if (err.name === "AbortError" || controller.signal.aborted) return;
        console.error("❌ Failed to create the invite:", err);
        this.shareError = true;
        this.shareStatus = "Failed to create the invite";
      }

      const dialog = this.$refs.shareDialog;
      if (dialog && !dialog.open) {
        dialog.showModal();
        if (!history.state?.ghostShare) history.pushState({ ghostShare: true }, "");
      }
    },

    /** Closes the dialog; the close handler pops the history entry it pushed. */
    closeShare() {
      const dialog = this.$refs.shareDialog;
      if (dialog?.open) dialog.close();
    },

    /**
     * Opens the tag dialog. The panel itself is requested and swapped by htmx
     * from the Tag menu button; this only opens the dialog, clears the previous
     * panel and adds the history entry.
     */
    openTags() {
      this.peerMenu = "";

      const panel = document.getElementById("contact-tags-panel");
      if (panel) {
        panel.innerHTML = '<div class="text-[0.6rem] italic opacity-40">Loading tags…</div>';
      }

      const dialog = this.$refs.tagsDialog;
      if (dialog && !dialog.open) {
        dialog.showModal();
        if (!history.state?.ghostTags) history.pushState({ ghostTags: true }, "");
      }
    },

    /** Closes the tag dialog; the close handler pops the history entry it pushed. */
    closeTags() {
      const dialog = this.$refs.tagsDialog;
      if (dialog?.open) dialog.close();
    },

    /** Copies text with the async Clipboard API and a WebView-safe fallback. */
    async copyText(text) {
      if (!text) return false;

      try {
        await navigator.clipboard.writeText(text);
        return true;
      } catch {
        const el = document.createElement("textarea");
        el.value = text;
        el.setAttribute("readonly", "");
        el.style.position = "fixed";
        el.style.opacity = "0";
        document.body.appendChild(el);
        el.select();

        let ok = false;
        try {
          ok = document.execCommand("copy");
        } catch {
          ok = false;
        } finally {
          el.remove();
        }
        return ok;
      }
    },

    async copyID(id) {
      const ok = await this.copyText(id);
      this.identityError = !ok;
      this.identityStatus = ok ? "ID copied" : "Copy failed";
    },

    async copyDeviceID(id) {
      const ok = await this.copyText(id);
      this.deviceCopyID = id;
      this.deviceCopyError = !ok;
    },

    async copyShare() {
      const ok = await this.copyText(this.share.link);
      this.shareError = !ok;
      this.shareStatus = ok ? "Link copied" : "Copy failed";
    },

    async shareShare() {
      if (!this.share.link) return;

      // The Android WebView has no Web Share API: the bridge opens the system
      // chooser. A browser keeps navigator.share and copies when it has none.
      if (this.isAndroid) {
        window.GhostAndroid.share(this.share.title, this.share.link);
        return;
      }

      if (!navigator.share) {
        await this.copyShare();
        return;
      }

      try {
        await navigator.share({ title: this.share.title, text: this.share.link });
      } catch (err) {
        if (err.name === "AbortError") return;
        console.error("❌ Failed to share the invite:", err);
        await this.copyShare();
      }
    },

    /**
     * Finishes an htmx add-contact request: clears the form and refreshes the
     * roster on success. The #add/<link> route uses pendingInvite to move to
     * the roster only after the server accepted the invite.
     */
    contactRequestDone(event) {
      if (!event.detail.successful) {
        if (this.pendingInvite) {
          this.pendingInvite = "";
          route.go("settings", "", { replace: true });
        }
        return;
      }

      this.invite = "";
      this.$refs.addContactForm?.reset();

      if (this.pendingInvite) {
        this.pendingInvite = "";
        route.go("roster", "", { replace: true });
      }
    },

    /**
     * Handles the #add/<encoded link> fragment. The invite is replaced with the
     * result, so Back does not return to an import screen that cannot be shown.
     */
    applyInvite(link) {
      if (!link || this.pendingInvite === link) return;

      this.pendingInvite = link;
      this.invite = link;
      this.$nextTick(() => this.$refs.addContactForm?.requestSubmit());
    },

    /**
     * Handles the #pair/<encoded link> fragment: opens Settings with the link
     * filled in. The form is not submitted here, so a link handed over by
     * another app cannot pair a device without the user pressing Pair.
     */
    applyPair(link) {
      if (!link) return;

      this.pairLink = link;
      this.direct = false;
      this.pendingPeer = "";
      this.section = "settings";
      route.go("settings", "", { replace: true });
      this.$nextTick(() => this.$refs.pairingLink?.focus());
    },

    init() {
      // The page is a single document and the screens are sections of it, so
      // nothing tells the WebView that it moved: the fragment is what makes the
      // Android Back walk the screens and offer to exit only at the root of the
      // app, and what a reload, a bookmark and the Android app come back through.
      // `modules/route.js` owns the URL; the state follows it here and on every
      // change of it, and the `$watch` below mirrors the state back.
      // The console is the screen the page is drawn with, and the welcome glow is
      // what carries it on to the roster once the node announces itself. Only a
      // chat route has to keep the console in place: it is waiting there for the
      // roster to bring its peer in.
      this.skipWelcome =
        Boolean(route.read().peer) || Boolean(route.invite()) || Boolean(route.pair());
      route.follow((r) => this.applyRoute(r));

      // The viewer entry is pushed when an image opens. Every way of closing
      // ends in `close`; only a close that still sits on the viewer entry has
      // to pop it, because Back has already popped it by the time it closes.
      const viewer = this.$refs.imageViewer;
      viewer.addEventListener("close", () => {
        this.$refs.imageFull.removeAttribute("src");
        if (history.state?.ghostViewer) history.back();
      });

      // The share dialog keeps the same contract as the viewer: it lives in the
      // top layer, Back closes it, and the extra history entry is popped only
      // when the close did not come from Back.
      const shareDialog = this.$refs.shareDialog;
      shareDialog.addEventListener("close", () => {
        this.shareStatus = "";
        if (history.state?.ghostShare) history.back();
      });

      // The tags dialog follows the same contract: it is opened per contact,
      // and its own history entry lets Back close it instead of leaving the
      // screen behind it.
      const tagsDialog = this.$refs.tagsDialog;
      tagsDialog.addEventListener("close", () => {
        if (history.state?.ghostTags) history.back();
      });

      // The reaction palette is a native dialog too: Back closes it, and the
      // extra history entry is popped only when the close did not come from Back.
      const emojiPicker = this.$refs.emojiPicker;
      emojiPicker.addEventListener("close", () => {
        if (history.state?.ghostEmojiPicker) history.back();
      });

      // The settings quick reaction palette follows the same contract.
      const quickPicker = this.$refs.quickPicker;
      quickPicker.addEventListener("close", () => {
        if (history.state?.ghostQuickPicker) history.back();
      });

      // The delete confirmation is a native dialog too: Back closes only the
      // question, and the extra history entry is popped when the close did not
      // come from Back.
      const deleteDialog = this.$refs.deleteDialog;
      deleteDialog.addEventListener("close", () => {
        if (history.state?.ghostDelete) history.back();
      });

      const deviceRevokeDialog = this.$refs.deviceRevokeDialog;
      deviceRevokeDialog.addEventListener("close", () => {
        if (history.state?.ghostDeviceRevoke) history.back();
      });

      // The in-place editor keeps the same contract: Back closes it, and the
      // popstate handler drops the draft without popping the entry again.
      window.addEventListener("popstate", () => {
        if (viewer.open) viewer.close();
        if (shareDialog.open) shareDialog.close();
        if (tagsDialog.open) tagsDialog.close();
        if (emojiPicker.open) emojiPicker.close();
        if (quickPicker.open) quickPicker.close();
        if (deleteDialog.open) deleteDialog.close();
        if (deviceRevokeDialog.open) deviceRevokeDialog.close();
        if (this.edit.id) this.closeEdit(false);
      });

      // The action menu is a native popover: the browser closes it on a click
      // outside it, on Escape and when another popover opens.

      // The screen, its direct mode and the open peer are part of the fragment.
      this.$watch("screen", () => route.go(this.section, this.direct ? this.peer.id : ""));

      this.$watch("sendIcon", () => {
        this.$nextTick(() => window.refreshIcons());
      });

      // A closed menu must not keep a highlighted command for its next open.
      this.$watch("showCommands", (open) => {
        if (!open) this.commandSelected = "";
      });

      // A scroll event can fire several times per frame. Coalesce the work to
      // one measurement per frame, and keep the position in plain state so a
      // scroll does not schedule Alpine updates on its own.
      const chat = chatElement();

      // The width a picture is measured against changes with rotation, the
      // scrollbar and the switch from a hidden section to a visible one: refit
      // every image when the chat itself is resized. `load` handles the rest.
      const fitImages = () => chat?.querySelectorAll(".msg-image").forEach(fitChatImage);
      fitImages();
      if (chat && window.ResizeObserver) new ResizeObserver(fitImages).observe(chat);

      let scrollFrame = 0;
      chat?.addEventListener(
        "scroll",
        () => {
          if (scrollFrame) return;
          scrollFrame = requestAnimationFrame(() => {
            scrollFrame = 0;
            if (!chat) return;

            chatScroll.atBottom = isAtBottom(chat);
            if (chatScroll.atBottom) {
              this.clearUnread();
              this.clearCurrentUnread();
            }
          });
        },
        { passive: true },
      );

      const logs = logsElement();
      let logsScrollFrame = 0;
      logs?.addEventListener(
        "scroll",
        () => {
          if (logsScrollFrame) return;
          logsScrollFrame = requestAnimationFrame(() => {
            logsScrollFrame = 0;
            if (!logs) return;

            logsScroll.atBottom = isAtBottom(logs);
            if (logsScroll.atBottom) this.clearLogsUnread();
          });
        },
        { passive: true },
      );

      // A screen that fits on screen is at the bottom as soon as it is shown:
      // entries counted while another section was open have been seen too.
      // The measurement waits for the frame: `x-show` has just been applied,
      // and a hidden section reports a zero-sized layout that would look like
      // the bottom.
      this.$watch("section", (section) => {
        // A copy block belongs to one visit to the log screen: leaving it starts
        // a new block on the next visit while the clipboard keeps the copied text.
        if (section !== "logs") copiedLogLines = [];

        this.$nextTick(() => {
          requestAnimationFrame(() => {
            if (this.section === "logs") {
              const logsEl = logsElement();
              if (logsEl && isVisible(logsEl)) {
                logsScroll.atBottom = isAtBottom(logsEl);
                if (logsScroll.atBottom) this.clearLogsUnread();
              }
            }

            const el = chatElement();
            if (this.section !== "chat" || !el || !isVisible(el)) return;

            chatScroll.atBottom = isAtBottom(el);
            if (chatScroll.atBottom) {
              this.clearUnread();
              this.clearCurrentUnread();
            }
          });
        });
      });

      // The Android keyboard changes the viewport, and the open screens have
      // to keep their bottom edge. Coalesce the burst of resize events to one
      // frame. The chat is pinned only when it was at the bottom before the
      // resize: a user reading history must not be pulled down.
      if (window.visualViewport) {
        let viewportFrame = 0;
        window.visualViewport.addEventListener(
          "resize",
          () => {
            if (viewportFrame) return;
            viewportFrame = requestAnimationFrame(() => {
              viewportFrame = 0;

              if (logs && isVisible(logs) && logsScroll.atBottom) scrollToBottom(logs);

              const el = chatElement();
              if (el && isVisible(el) && chatScroll.atBottom) scrollToBottom(el);
            });
          },
          { passive: true },
        );
      }
    },
  }));
});

Alpine.start();

// The body is the one `x-data="ghost"` root, and it is initialized now; the
// stream handlers below can reuse the data object instead of looking it up on
// every frame.
const ghost = Alpine.$data?.(document.body);

// SSE appends log rows without Alpine scanning them, so copy clicks are
// delegated from the console container.
document.getElementById("global-logs")?.addEventListener("click", (event) => {
  const entry = event.target?.closest?.("[data-log-entry]");
  if (entry) ghost?.copyLogLine?.(entry.textContent);
});

// Hiding the page also ends the block: the next click after returning starts fresh.
document.addEventListener("visibilitychange", () => {
  if (document.hidden) copiedLogLines = [];
});

// The direct chat shows the local alias on outgoing messages: the frame names
// the recipient, which is the useful name in the global feed. The alias comes
// from the name field on the roster and follows it; the settings card mirrors
// the same value without carrying a second form.
const selfAliasInput = document.getElementById("myAlias");
const settingsAliasName = document.getElementById("settingsAliasName");

function syncSelfAlias() {
  const alias = selfAliasInput?.value.trim() || "";
  if (settingsAliasName) settingsAliasName.textContent = alias;

  const root = document.documentElement;
  root.classList.toggle("has-self-alias", alias !== "");
  if (alias) root.style.setProperty("--self-alias", JSON.stringify(alias));
  else root.style.removeProperty("--self-alias");
}

syncSelfAlias();
selfAliasInput?.closest("form")?.addEventListener("htmx:afterRequest", (e) => {
  if (e.detail.successful) syncSelfAlias();
});

// Chat images arrive with the history page and with SSE frames, and `load`
// does not bubble: capture it so an image is sized as soon as its intrinsic
// width is known.
document.addEventListener(
  "load",
  (e) => {
    if (e.target instanceof HTMLImageElement && e.target.classList.contains("msg-image")) {
      fitChatImage(e.target);
    }
  },
  true,
);

// A sync update uses the native hx-get element. The promise-free htmx request
// settles after its optional OOB patches and append, so reset the scroll guard
// here and scroll only if the reader was already at the bottom.
document.body.addEventListener("htmx:afterRequest", (e) => {
  if (e.detail.elt?.id !== "history-updates") return;
  const atBottom = historyAppendAtBottom;
  const failed = e.detail.failed;
  const peer = historyUpdatePeer;
  const unordered = historyAppend && !ghost?.messagesOrdered?.();
  historyAppend = false;
  historyAppendAtBottom = false;
  historyUpdateBusy = false;
  historyUpdatePeer = "";

  if (failed || unordered) {
    historyUpdatePending = false;
    ghost?.reloadHistory?.();
    return;
  }
  if (atBottom) scrollToBottom(chatElement());
  if (historyUpdatePending) {
    historyUpdatePending = false;
    ghost?.appendSyncedHistory?.(peer);
  }
});

document.addEventListener("DOMContentLoaded", () => {
  window.refreshIcons();
  highlightCodeIn(document);
});
document.body.addEventListener("htmx:afterOnload", () => window.refreshIcons());
document.body.addEventListener("htmx:afterSwap", (e) => {
  // afterSwap is triggered on each settled element: for an outerHTML swap it
  // is the new element, while detail.target can still point at the old one.
  refreshIconsIn(e.target);
  highlightCodeIn(e.target);

  if (
    e.target?.id === "history-head" ||
    e.detail?.target?.id === "history-head" ||
    e.detail?.target?.classList?.contains("history-more")
  ) {
    // Older messages are inserted at the top; stay at the top so the newly
    // loaded page is visible instead of scrolling down to the old anchor.
    const el = chatElement();
    if (el) el.scrollTop = 0;
    return;
  }

  if (e.detail?.target?.id === "chat-history") {
    if (historyAppend) return;
    ghost?.historyLoaded?.();
    return;
  }
  if (e.detail?.target?.id === "chat-messages") dedupeChatRows();
  if (!["roster-lists", "peer-list", "nearby-list"].includes(e.detail?.target?.id)) return;

  // A roster section was re-rendered: a peer may have been flagged as a bot
  // since the chat was opened, and the open chat has to follow it.
  ghost?.syncPeerWithRoster?.();

  // A route may have been waiting for this roster to bring its peer in.
  ghost?.reconcileRoute?.();
});

document.body.addEventListener("htmx:oobAfterSwap", (e) => {
  // htmx triggers this on the freshly swapped elements; detail.target still
  // points at the old, detached target, so use the event target.
  refreshIconsIn(e.target);
  highlightCodeIn(e.target);
});

// Native popovers light-dismiss on pointerdown, so the click handler sees an
// already closed menu. Remember which message row dismissed it; a second tap
// on that row then stays closed instead of reopening the menu.
document.addEventListener(
  "pointerdown",
  (event) => {
    const menu = document.getElementById("msg-menu");
    messageMenuPressedRow = menu?.matches(":popover-open")
      ? event.target.closest(".msg-chat[data-msg-id]")
      : null;
  },
  true,
);

// The scroll rule needs the container position from before the swap: after it
// the container has already grown. Ack and Spec frames target the hidden input,
// and only the chat and log frames matter here. An outgoing frame is pinned by
// `handleChatFrame` anyway, so it does not need the layout measurement.
document.body.addEventListener("htmx:sseBeforeMessage", (e) => {
  if (e.target?.id === "global-logs") {
    ghost?.rememberLogsPosition?.();
    return;
  }
  if (e.target?.id !== "chat-messages") return;

  const peer = ghost?.framePeer?.(e.detail.data) || "";
  if (ghost?.rejectFrame?.(e.detail.type, peer)) {
    if (e.detail.type === "In") ghost?.noteUnread?.(peer);
    e.preventDefault();
    return;
  }
  // The same message can arrive live from the offline queue and later from
  // sync (or the reverse). The projection is deduplicated, but the DOM is not:
  // keep only the first rendered row.
  const messageID = ghost?.frameMessageID?.(e.detail.data) || "";
  if (messageID && document.getElementById("msg-" + messageID)) {
    e.preventDefault();
    return;
  }
  if (e.detail?.type === "Out") return;
  ghost?.rememberChatPosition?.();
});

// The welcome screen has no useful controls after pairing starts. Remove it
// before rendering the stage timeline so the QR and link do not linger next to
// the progress list. Both events are used: Paired may arrive before the first
// explicit stage frame.
function closeOnboardingIntro() {
  document.getElementById("onboarding-intro")?.remove();
  document.getElementById("onboarding-generate")?.remove();
}

document.body.addEventListener("htmx:sseMessage", (e) => {
  if (e.detail.type === "Revoked") {
    window.location.replace("/");
    return;
  }

  if (e.detail.type === "Paired" || e.detail.type === "Sync-Stage") {
    closeOnboardingIntro();
  }

  if (e.detail.type === "Failed") {
    markMessageFailed(e.detail.data);
    resolveFileAck(e.detail.data, false);
    return;
  }

  if (e.detail.type === "Ack") {
    const msgEl = document.getElementById("msg-" + e.detail.data);
    if (msgEl) msgEl.classList.add("ack");
    resolveFileAck(e.detail.data, true);
    return;
  }

  if (e.detail.type === "React") {
    applyReaction(e.detail.data);
    return;
  }

  if (e.detail.type === "ReactDel") {
    applyReactionDelete(e.detail.data);
    return;
  }

  // The master's pairing form and the asynchronous Paired event update the
  // same status element; remember that the event settled it first.
  if (e.detail.type === "Paired" || e.detail.type === "PairFailed") {
    const status = document.getElementById("pairing-status");
    if (status) status.dataset.settled = "1";
  }
  if (e.detail.type === "Paired") {
    const input = document.querySelector('#pairing-form input[name="link"]');
    if (input) {
      input.value = "";
      input.dispatchEvent(new Event("input", { bubbles: true }));
    }
  }

  // Synced history changed the open conversation or the global feed. Reload
  // only the visible history so the projection becomes visible without an
  // unread marker or an incoming-message frame.
  if (e.detail.type === "Sync-Messages") {
    const peer = e.detail.data;
    if (!ghost) return;

    clearTimeout(syncReloadTimer);
    syncReloadTimer = setTimeout(() => {
      syncReloadTimer = null;
      ghost?.appendSyncedHistory(peer);
    }, 120);
    return;
  }

  // A contact state was merged outside the initial snapshot flow: reload only
  // the roster fragment.
  if (e.detail.type === "Sync-Contacts-Merged") {
    document.body.dispatchEvent(new CustomEvent("contactsChanged", { bubbles: true }));
    return;
  }

  // A bot manifest marks its sender as a bot in storage: reload the roster so
  // the row switches to the bot icon and the open chat follows it.
  if (e.detail.type === "Spec") {
    document.body.dispatchEvent(new CustomEvent("contactsChanged", { bubbles: true }));
    return;
  }

  // The initial contact snapshot arrives as a separate asynchronous event.
  // Refresh the roster on every status and leave the onboarding screen only
  // after the snapshot has been applied: the reload renders the full-screen
  // syncing overlay, then the restart screen.
  if (e.detail.type === "Sync-Contacts" || e.detail.type === "Sync-Contacts-Done") {
    document.body.dispatchEvent(new CustomEvent("contactsChanged", { bubbles: true }));
  }
  if (
    e.detail.type === "Sync-Contacts-Done" &&
    (document.getElementById("contacts-syncing") || document.getElementById("onboarding-status"))
  ) {
    // Keep the final status readable instead of replacing the screen in the
    // same task as the SSE event.
    if (!onboardingReloadTimer) {
      onboardingReloadTimer = setTimeout(() => {
        onboardingReloadTimer = null;
        window.location.reload();
      }, onboardingReloadDelay);
    }
    return;
  }

  // An accepted meet request and a contact's name change both arrive as Meet:
  // the contact list has changed, so refresh it without waiting for the timer.
  if (e.detail.type === "Meet") {
    document.body.dispatchEvent(new CustomEvent("contactsChanged", { bubbles: true }));
  }

  // A new MEET request is stored before its prompt is published: refresh the
  // PENDING MEETS fragment as well, so a closed prompt remains reachable.
  if (e.detail.type === "PromptMeet") {
    document.body.dispatchEvent(new CustomEvent("pendingMeetsChanged", { bubbles: true }));
  }

  // Presence carries the fresh contact row, including its online and bot
  // classes. The open chat keeps its own copy of the peer, so take the state
  // straight from the frame instead of waiting for the out-of-band swap to
  // land in the DOM. Frames are emitted on transitions only, and most of them
  // name another contact: skip those before paying for the HTML parse.
  if (e.detail.type === "Presence" && ghost?.direct && ghost.peer?.id) {
    const id = "peer-" + ghost.peer.id;
    if (e.detail.data.includes(`id="${id}"`)) {
      const row = new DOMParser().parseFromString(e.detail.data, "text/html").getElementById(id);
      if (row) {
        const wasBot = ghost.peer.isBot;
        ghost.peer.isOnline = row.classList.contains("online");
        ghost.peer.isBot = row.classList.contains("is-bot");
        if (ghost.peer.isBot && !wasBot) ghost.refreshBotMenu?.();
      }
    }
  }

  if (e.target?.id === "global-logs") {
    ghost?.handleLogFrame?.();
    return;
  }

  if (e.target?.id !== "chat-messages") return;

  // Only an outgoing frame can be the one a Failed frame was waiting for.
  if (e.detail.type === "Out") applyPendingFailures();

  ghost?.handleChatFrame?.(e.detail.type, ghost?.framePeer?.(e.detail.data) || "");
});

// The pairing POST response can land after the asynchronous Paired event and
// overwrite the completed status. A new request clears the marker; a response
// that arrives after the event is dropped.
document.body.addEventListener("htmx:beforeRequest", (e) => {
  if (!e.detail.elt?.closest?.("#pairing-form")) return;
  const status = document.getElementById("pairing-status");
  if (status) delete status.dataset.settled;
});
document.body.addEventListener("htmx:beforeSwap", (e) => {
  if (e.detail.target?.id !== "pairing-status") return;
  if (e.detail.requestConfig?.verb === "post" && e.detail.target.dataset.settled) {
    e.detail.shouldSwap = false;
  }
});
