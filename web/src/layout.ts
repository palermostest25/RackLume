// SPDX-License-Identifier: MIT
// Pure wallboard layout + spatial focus logic (unit tested in layout.test.ts).
//
// The TV board is a unit grid (default 12 × 6). Every tile asks for a size
// in units; tiles are packed first-fit in board order, a page at a time, and
// then grown into any space left over so a page never looks half empty.
// Focus moves geometrically, which works for any mix of tile sizes.

export interface Size { w: number; h: number }
export interface Rect { x: number; y: number; w: number; h: number }
export interface Placed<T> extends Rect { item: T }
export type Dir = 'left' | 'right' | 'up' | 'down';

/** Unit grid for the board area (pixels) at the current rem size. Cells
 *  are roughly 9.6 × 8.4 rem, so a 1080p TV gets 12 × 6 and a portrait
 *  screen 6 × 12; tiles keep a readable size on every screen. */
export function unitGrid(width: number, height: number, rem = 16): { cols: number; rows: number } {
  const cols = Math.max(4, Math.min(20, Math.round(width / (9.6 * rem))));
  const rows = Math.max(3, Math.min(12, Math.round(height / (8.4 * rem))));
  return { cols, rows };
}

/** First-fit packing into pages of cols × rows, then gap filling. Items that
 *  do not fit on a page move to the next one while smaller items behind them
 *  back-fill the gap, so pages are as full as possible. */
export function pack<T>(items: T[], size: (t: T) => Size, cols: number, rows: number, grow = true): Placed<T>[][] {
  const pages: Placed<T>[][] = [];
  let grid: boolean[][] = [];
  const fits = (x: number, y: number, w: number, h: number) => {
    if (x + w > cols || y + h > rows) return false;
    for (let j = y; j < y + h; j++) for (let i = x; i < x + w; i++) if (grid[j][i]) return false;
    return true;
  };
  const mark = (r: Rect) => { for (let j = r.y; j < r.y + r.h; j++) for (let i = r.x; i < r.x + r.w; i++) grid[j][i] = true; };
  const place = (w: number, h: number): Rect | null => {
    for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) if (fits(x, y, w, h)) return { x, y, w, h };
    return null;
  };
  let queue = items.map(item => {
    const s = size(item);
    return { item, w: Math.max(1, Math.min(cols, Math.round(s.w))), h: Math.max(1, Math.min(rows, Math.round(s.h))) };
  });
  while (queue.length) {
    grid = Array.from({ length: rows }, () => Array(cols).fill(false));
    const cur: Placed<T>[] = [];
    const spill: typeof queue = [];
    for (const q of queue) {
      const r = place(q.w, q.h);
      if (r) { mark(r); cur.push({ ...r, item: q.item }); } else spill.push(q);
    }
    if (grow) fill(cur, grid, cols, rows);
    pages.push(cur);
    queue = spill;
  }
  if (!pages.length) pages.push([]);
  return pages;
}

/** Grow tiles right, then down, into free cells (in place). */
function fill<T>(cells: Placed<T>[], grid: boolean[][], cols: number, rows: number) {
  const free = (x: number, y: number) => x < cols && y < rows && !grid[y][x];
  // Grow right first: wider tiles read better on a TV than taller ones.
  for (const c of [...cells].sort((a, b) => a.x + a.w - (b.x + b.w) || a.y - b.y).reverse()) {
    for (;;) {
      const nx = c.x + c.w;
      let ok = nx < cols;
      for (let j = c.y; ok && j < c.y + c.h; j++) ok = free(nx, j);
      if (!ok) break;
      for (let j = c.y; j < c.y + c.h; j++) grid[j][nx] = true;
      c.w++;
    }
  }
  for (const c of [...cells].sort((a, b) => b.y + b.h - (a.y + a.h))) {
    for (;;) {
      const ny = c.y + c.h;
      let ok = ny < rows;
      for (let i = c.x; ok && i < c.x + c.w; i++) ok = free(i, ny);
      if (!ok) break;
      for (let i = c.x; i < c.x + c.w; i++) grid[ny][i] = true;
      c.h++;
    }
  }
}

export type Move = { kind: 'focus'; index: number } | { kind: 'edge'; dir: Dir } | { kind: 'none' };

/** Spatial focus movement between arbitrary rectangles. */
export function move(rects: Rect[], index: number, dir: Dir): Move {
  const cur = rects[index];
  if (!cur) return rects.length ? { kind: 'focus', index: 0 } : { kind: 'none' };
  const cx = cur.x + cur.w / 2, cy = cur.y + cur.h / 2;
  let best = -1, bestScore = Infinity;
  rects.forEach((r, i) => {
    if (i === index) return;
    let gap: number, off: number;
    switch (dir) {
      case 'right': if (r.x < cur.x + cur.w) return; gap = r.x - (cur.x + cur.w); off = overlap(cur.y, cur.h, r.y, r.h) ? 0 : Math.abs(r.y + r.h / 2 - cy); break;
      case 'left': if (r.x + r.w > cur.x) return; gap = cur.x - (r.x + r.w); off = overlap(cur.y, cur.h, r.y, r.h) ? 0 : Math.abs(r.y + r.h / 2 - cy); break;
      case 'down': if (r.y < cur.y + cur.h) return; gap = r.y - (cur.y + cur.h); off = overlap(cur.x, cur.w, r.x, r.w) ? 0 : Math.abs(r.x + r.w / 2 - cx); break;
      case 'up': if (r.y + r.h > cur.y) return; gap = cur.y - (r.y + r.h); off = overlap(cur.x, cur.w, r.x, r.w) ? 0 : Math.abs(r.x + r.w / 2 - cx); break;
    }
    // Prefer aligned neighbours; break ties by distance along the
    // perpendicular axis, then reading order.
    const perp = dir === 'left' || dir === 'right' ? Math.abs(r.y + r.h / 2 - cy) : Math.abs(r.x + r.w / 2 - cx);
    const score = gap * 10 + off * 20 + perp + (dir === 'left' || dir === 'right' ? r.y : r.x) * 0.01;
    if (score < bestScore) { bestScore = score; best = i; }
  });
  if (best >= 0) return { kind: 'focus', index: best };
  return dir === 'left' || dir === 'right' ? { kind: 'edge', dir } : { kind: 'none' };
}

function overlap(a: number, al: number, b: number, bl: number) { return a < b + bl && b < a + al; }

/** Where focus lands after a page change: the tile at the near edge closest
 *  to the vertical position focus came from. */
export function entryIndex(rects: Rect[], fromEnd: boolean, y = 0): number {
  if (!rects.length) return -1;
  let best = 0, bestScore = Infinity;
  rects.forEach((r, i) => {
    const edge = fromEnd ? -(r.x + r.w) : r.x;
    const score = edge * 100 + Math.abs(r.y + r.h / 2 - y);
    if (score < bestScore) { bestScore = score; best = i; }
  });
  return best;
}
