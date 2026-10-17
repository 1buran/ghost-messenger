/**
 * The scroll rule of the chat screen.
 *
 * The chat follows new messages only while the user is already at the bottom.
 * A user who has scrolled up keeps the position, and the messages that arrive
 * are counted instead: the counter remembers the first of them and brings the
 * user back to it when asked.
 *
 * The rule lives here, apart from Alpine, htmx and SSE, so the expected
 * behaviour has a single home and the callers only decide when to apply it.
 */

// A fractional layout and the smooth scrollbar can leave the container a pixel
// or two short of the bottom; that still counts as the bottom.
const BOTTOM_THRESHOLD = 8;

/** Whether the scroll container is at (or close enough to) the bottom. */
export function isAtBottom(el, threshold = BOTTOM_THRESHOLD) {
  return el.scrollHeight - el.scrollTop - el.clientHeight <= threshold;
}

/** Whether the scroll container is on screen; hidden sections have no layout. */
export function isVisible(el) {
  return el.offsetParent !== null;
}

/**
 * Whether the chat should follow a new message: only when the user is looking
 * at the screen and has not scrolled away from the bottom.
 */
export function shouldFollow(el) {
  return isVisible(el) && isAtBottom(el);
}

/** Pins the chat to the bottom, as if the new message were the follow-up. */
export function scrollToBottom(el) {
  // `instant` overrides the smooth `scroll-behavior` the chat stylesheet sets,
  // so following a message does not animate behind the next one.
  el.scrollTo({ top: el.scrollHeight, behavior: "instant" });
}
