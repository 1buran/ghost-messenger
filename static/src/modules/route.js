/**
 * The screen of the client lives in the URL fragment: `#roster`, `#logs`,
 * `#settings`, `#chat/<peer>` for the peer a reply is aimed at, and
 * `#add/<encoded invite>` or `#pair/<encoded link>` for the links an Android
 * deep link or a QR scan hands over. The fragment is the source of truth — a
 * reload, a bookmark, a deep link and the Android app (which remembers it) all
 * come back through it — and the browser owns the history, so Back and Forward
 * arrive here as `hashchange`
 * instead of having to be mirrored by hand.
 *
 * The module knows nothing about Alpine: it turns a fragment into a route, a
 * route into a fragment, follows one and writes the other.
 */

// The screens that are routes of their own. `chat` is one of them, and it takes
// the peer a reply is aimed at.
const SECTIONS = ["roster", "logs", "settings", "chat"];
const CHAT = "chat/";
const ADD = "add/";
const PAIR = "pair/";

/** The route of a fragment: the screen, and the peer a reply is aimed at. */
export function read(fragment = window.location.hash) {
  const raw = (fragment || "").replace(/^#/, "");

  if (raw.startsWith(CHAT) && raw.length > CHAT.length) {
    return { section: "chat", peer: decodeURIComponent(raw.slice(CHAT.length)) };
  }
  if (SECTIONS.includes(raw)) {
    return { section: raw, peer: "" };
  }

  // No fragment, or one that is not a route: the client starts on the boot
  // console, which is the section the page is drawn with.
  return { section: "", peer: "" };
}

/**
 * Returns the invite carried by an `#add/<encoded link>` fragment, or an empty
 * string when the fragment is not an invite. The link is decoded here; the Go
 * side owns the one parser that validates it.
 */
export function invite(fragment = window.location.hash) {
  return payload(fragment, ADD);
}

/**
 * Returns the pairing link carried by a `#pair/<encoded link>` fragment, or an
 * empty string when the fragment is not a pairing link. The settings form is
 * only filled in with it; pressing the button stays the approval.
 */
export function pair(fragment = window.location.hash) {
  return payload(fragment, PAIR);
}

/** Decodes the value of a fragment that starts with prefix. */
function payload(fragment, prefix) {
  const raw = (fragment || "").replace(/^#/, "");
  if (!raw.startsWith(prefix)) return "";

  try {
    return decodeURIComponent(raw.slice(prefix.length));
  } catch {
    return "";
  }
}

/** The fragment a screen is shown at. */
export function hash(section, peer) {
  if (section === "chat" && peer) {
    return `#${CHAT}${encodeURIComponent(peer)}`;
  }
  return `#${section}`;
}

/**
 * Calls the handler with the route of the current fragment right away, and again
 * on every change of it — which is Back and Forward as well.
 */
export function follow(handler) {
  const announce = () => handler(read());
  window.addEventListener("hashchange", announce);
  announce();
}

/**
 * Shows a screen: the fragment is written by assigning it, and the browser turns
 * that into a navigation, so nothing here keeps a history of its own. A fragment
 * that is not a route, and a `replace`, are replaced rather than pushed — Back
 * has no business returning to a screen that cannot be shown.
 */
export function go(section, peer, { replace = false } = {}) {
  const target = hash(section, peer);
  if (window.location.hash === target) return;

  if (replace || !read().section) {
    window.location.replace(target);
  } else {
    window.location.hash = target;
  }
}
