// The inline comment popover must open next to what the user just
// selected or picked, and never off-screen.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  COMMENT_ANCHOR_GAP,
  COMMENT_EDGE_MARGIN,
  COMMENT_PLACEMENT,
  POINTER_ANCHOR_MIN_WIDTH,
  POINTER_CLEARANCE,
  elementAnchorOffset,
  elementAnchorRect,
  isAnchorOffscreen,
  placeCommentPopover,
  pointerAnchorOffset,
} from './commentpos.js';

const viewport = { width: 1200, height: 800 };
const size = { width: 300, height: 70 };

test('opens under the anchor, aligned to its left edge', () => {
  const anchor = { left: 200, top: 100, bottom: 140 };
  assert.deepEqual(placeCommentPopover({ anchor, size, viewport }), {
    left: 200,
    top: 140 + COMMENT_ANCHOR_GAP,
    placement: COMMENT_PLACEMENT.BELOW,
  });
});

test('flips above an anchor near the viewport floor', () => {
  const anchor = { left: 200, top: 740, bottom: 780 };
  assert.deepEqual(placeCommentPopover({ anchor, size, viewport }), {
    left: 200,
    top: 740 - COMMENT_ANCHOR_GAP - size.height,
    placement: COMMENT_PLACEMENT.ABOVE,
  });
});

test('stays on screen when neither side of the anchor has room', () => {
  const anchor = { left: 200, top: 20, bottom: 790 };
  const placed = placeCommentPopover({ anchor, size, viewport });
  assert.equal(placed.placement, COMMENT_PLACEMENT.BELOW);
  assert.equal(placed.top, viewport.height - size.height - COMMENT_EDGE_MARGIN);
});

test('clamps horizontally at both viewport edges', () => {
  const right = placeCommentPopover({ anchor: { left: 1100, top: 100, bottom: 140 }, size, viewport });
  assert.equal(right.left, viewport.width - size.width - COMMENT_EDGE_MARGIN);
  const left = placeCommentPopover({ anchor: { left: -40, top: 100, bottom: 140 }, size, viewport });
  assert.equal(left.left, COMMENT_EDGE_MARGIN);
});

test('a viewport narrower than the popover keeps its left edge visible', () => {
  const narrow = { width: 280, height: 800 };
  const placed = placeCommentPopover({ anchor: { left: 100, top: 100, bottom: 140 }, size, viewport: narrow });
  assert.equal(placed.left, COMMENT_EDGE_MARGIN);
});

test('a small element is its own anchor', () => {
  const rect = { left: 100, top: 200, bottom: 240, width: 120, height: 40 };
  const offset = elementAnchorOffset({ rect, pointer: { x: 150, y: 220 }, viewport });
  assert.deepEqual(offset, { x: null, y: null, clearance: 0 });
  assert.deepEqual(elementAnchorRect(rect, offset), { left: 100, top: 200, bottom: 240 });
});

test('a wide element anchors horizontally at the click', () => {
  const rect = { left: 0, top: 200, bottom: 240, width: POINTER_ANCHOR_MIN_WIDTH + 1, height: 40 };
  const offset = elementAnchorOffset({ rect, pointer: { x: 500, y: 220 }, viewport });
  assert.deepEqual(offset, { x: 500, y: null, clearance: 0 });
  assert.deepEqual(elementAnchorRect(rect, offset), { left: 500, top: 200, bottom: 240 });
});

test('a tall element anchors vertically at the click and follows a scroll', () => {
  const rect = { left: 100, top: 0, bottom: 2000, width: 300, height: 2000 };
  const offset = elementAnchorOffset({ rect, pointer: { x: 150, y: 300 }, viewport });
  assert.deepEqual(offset, { x: null, y: 300, clearance: 0 });
  const scrolled = { ...rect, top: -250, bottom: 1750 };
  assert.deepEqual(elementAnchorRect(scrolled, offset), { left: 100, top: 50, bottom: 50 });
});

test('an anchor is offscreen only when fully outside the viewport', () => {
  assert.equal(isAnchorOffscreen({ top: -50, bottom: -1 }, viewport), true);
  assert.equal(isAnchorOffscreen({ top: 801, bottom: 840 }, viewport), true);
  assert.equal(isAnchorOffscreen({ top: -10, bottom: 5 }, viewport), false);
});

test('a group comment anchors at the cursor and follows a scroll', () => {
  const rect = { left: 100, top: 200, bottom: 240, width: 120, height: 40 };
  const offset = pointerAnchorOffset({ rect, pointer: { x: 130, y: 215 } });
  assert.deepEqual(elementAnchorRect(rect, offset), {
    left: 130, top: 215 - POINTER_CLEARANCE, bottom: 215 + POINTER_CLEARANCE,
  });
  const scrolled = { ...rect, top: 100, bottom: 140 };
  assert.equal(elementAnchorRect(scrolled, offset).top, 115 - POINTER_CLEARANCE);
});

test('a cursor-anchored popover clears the cursor on either side', () => {
  const rect = { left: 100, top: 700, bottom: 740, width: 120, height: 40 };
  const below = { x: 130, y: 300 };
  const placedBelow = placeCommentPopover({
    anchor: elementAnchorRect(rect, pointerAnchorOffset({ rect, pointer: below })), size, viewport,
  });
  assert.equal(placedBelow.top, below.y + POINTER_CLEARANCE + COMMENT_ANCHOR_GAP);
  const nearFloor = { x: 130, y: 780 };
  const placedAbove = placeCommentPopover({
    anchor: elementAnchorRect(rect, pointerAnchorOffset({ rect, pointer: nearFloor })), size, viewport,
  });
  assert.equal(placedAbove.placement, COMMENT_PLACEMENT.ABOVE);
  assert.equal(placedAbove.top + size.height, nearFloor.y - POINTER_CLEARANCE - COMMENT_ANCHOR_GAP);
});
