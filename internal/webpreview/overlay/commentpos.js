// commentpos.js — pure geometry for the inline comment popover: where it
// sits relative to its anchor, and which part of a picked element is the
// anchor. overlay.js owns the DOM reads/writes; `node --test
// commentpos_test.mjs` covers the edges.

export const COMMENT_EDGE_MARGIN = 8;
export const COMMENT_ANCHOR_GAP = 8;
export const COMMENT_PLACEMENT = Object.freeze({ BELOW: 'below', ABOVE: 'above' });

// Elements larger than this on an axis anchor the popover at the click
// point on that axis, so it never opens far from where the user looks.
export const POINTER_ANCHOR_MIN_WIDTH = 600;
export const POINTER_ANCHOR_VIEWPORT_HEIGHT_RATIO = 0.5;

const clampAxis = (v, lo, hi) => Math.max(Math.min(v, hi), lo);

// placeCommentPopover puts the popover under the anchor's left edge,
// flips it above when only that side has room, and keeps it in the viewport.
export const placeCommentPopover = ({ anchor, size, viewport }) => {
  const below = anchor.bottom + COMMENT_ANCHOR_GAP;
  const above = anchor.top - COMMENT_ANCHOR_GAP - size.height;
  const fitsBelow = below + size.height <= viewport.height - COMMENT_EDGE_MARGIN;
  const fitsAbove = above >= COMMENT_EDGE_MARGIN;
  const placement = !fitsBelow && fitsAbove ? COMMENT_PLACEMENT.ABOVE : COMMENT_PLACEMENT.BELOW;
  const top = placement === COMMENT_PLACEMENT.ABOVE ? above : below;
  const maxLeft = Math.max(COMMENT_EDGE_MARGIN, viewport.width - size.width - COMMENT_EDGE_MARGIN);
  const maxTop = Math.max(COMMENT_EDGE_MARGIN, viewport.height - size.height - COMMENT_EDGE_MARGIN);
  return {
    left: clampAxis(anchor.left, COMMENT_EDGE_MARGIN, maxLeft),
    top: clampAxis(top, COMMENT_EDGE_MARGIN, maxTop),
    placement,
  };
};

// elementAnchorOffset returns the click point relative to the element's
// top-left for each axis the element is too large on, null otherwise.
// Element-relative so the anchor follows the element through a scroll.
export const elementAnchorOffset = ({ rect, pointer, viewport }) => ({
  x: rect.width > POINTER_ANCHOR_MIN_WIDTH ? pointer.x - rect.left : null,
  y: rect.height > viewport.height * POINTER_ANCHOR_VIEWPORT_HEIGHT_RATIO ? pointer.y - rect.top : null,
  clearance: 0,
});

// WHOLE_ELEMENT_ANCHOR anchors at the element's own box on both axes.
export const WHOLE_ELEMENT_ANCHOR = Object.freeze({ x: null, y: null, clearance: 0 });

// Air kept around the cursor by a popover opened at it, above or below.
export const POINTER_CLEARANCE = 12;

// pointerAnchorOffset anchors the popover at the cursor rather than at
// any one element: a group comment belongs to no single member.
// Relative to `rect` so the anchor still follows the page on scroll.
export const pointerAnchorOffset = ({ rect, pointer }) => ({
  x: pointer.x - rect.left,
  y: pointer.y - rect.top,
  clearance: POINTER_CLEARANCE,
});

// elementAnchorRect resolves the anchor for the element's current rect.
export const elementAnchorRect = (rect, offset) => {
  const left = offset.x === null ? rect.left : rect.left + offset.x;
  if (offset.y === null) return { left, top: rect.top, bottom: rect.bottom };
  const y = rect.top + offset.y;
  return { left, top: y - offset.clearance, bottom: y + offset.clearance };
};

// isAnchorOffscreen reports whether the anchor has scrolled out of view.
export const isAnchorOffscreen = (anchor, viewport) => anchor.bottom < 0 || anchor.top > viewport.height;
