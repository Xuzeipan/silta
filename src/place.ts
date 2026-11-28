export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

export interface Placement {
  left: number;
  top: number;
}

function overlaps(a: Box, b: Box): boolean {
  return a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;
}

function onScreen(bounds: Box, box: Box): boolean {
  return (
    box.left >= bounds.left - 0.5 &&
    box.top >= bounds.top - 0.5 &&
    box.right <= bounds.right + 0.5 &&
    box.bottom <= bounds.bottom + 0.5
  );
}

function boxAt(left: number, top: number, width: number, height: number): Box {
  return { left, top, right: left + width, bottom: top + height };
}

/** Keep the float's left edge on the selection, shifting only enough to stay on screen. */
function alignLeft(selection: Box, width: number, bounds: Box): number {
  const maxLeft = Math.max(bounds.left, bounds.right - width);
  return Math.min(Math.max(selection.left, bounds.left), maxLeft);
}

/**
 * Default is directly under the selection, lined up with its left edge.
 * If that covers the next line or leaves the screen, use above or beside it.
 * The float stays attached to the selection instead of jumping to a screen corner.
 */
export function placeFloatBox(input: {
  selection: Box;
  nextLine: Box | null;
  width: number;
  height: number;
  bounds: Box;
  gap?: number;
}): Placement {
  const gap = input.gap ?? 10;
  const { selection, nextLine, width, height, bounds } = input;
  const left = alignLeft(selection, width, bounds);
  const besideTop = nextLine
    ? Math.min(selection.top, nextLine.top - gap - height)
    : selection.top;
  const candidates = [
    { left, top: selection.bottom + gap },
    { left, top: selection.top - gap - height },
    { left: selection.right + gap, top: besideTop },
    { left: selection.left - gap - width, top: besideTop },
  ];

  for (const candidate of candidates) {
    const placed = boxAt(candidate.left, candidate.top, width, height);
    if (!onScreen(bounds, placed)) continue;
    if (overlaps(placed, selection)) continue;
    if (nextLine && overlaps(placed, nextLine)) continue;
    return candidate;
  }

  const belowTop = selection.bottom + gap;
  const belowBox = boxAt(left, belowTop, width, height);
  const belowBlocked =
    belowTop + height > bounds.bottom || (nextLine !== null && overlaps(belowBox, nextLine));
  const rawTop = belowBlocked ? selection.top - gap - height : belowTop;
  const top = Math.min(Math.max(rawTop, bounds.top), Math.max(bounds.top, bounds.bottom - height));
  return { left, top };
}
