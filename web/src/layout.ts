// SPDX-License-Identifier: MIT
// Pure wallboard layout + spatial focus logic (unit tested in layout.test.ts).

export interface Placed<T> { item: T; row: number; col: number; span: number }
export interface Page<T> { cells: Placed<T>[] }

/** Automatic grid for a viewport. Never shrinks cards indefinitely: when
 *  there are more devices than slots, we paginate instead. */
export function autoGrid(width: number, height: number, n: number, compact: boolean): { cols: number; rows: number } {
  const aspect = width / Math.max(1, height);
  let cols = aspect >= 1.5 ? 3 : aspect >= 1.1 ? 3 : 2;
  let rows = 2;
  if (compact) { cols = aspect >= 1.5 ? 4 : 3; rows = 3; }
  // Few devices: bigger cards, but never a single card stretched across the
  // whole TV (it reads as broken and wastes the space for future devices).
  if (n <= 4 && !compact) { cols = 2; rows = 2; }
  return { cols, rows };
}

/** Deterministic pagination; wide cards span two columns. */
export function paginate<T extends { wide?: boolean }>(items: T[], cols: number, rows: number): Page<T>[] {
  const pages: Page<T>[] = [];
  let cur: Page<T> = { cells: [] };
  let row = 0, col = 0;
  for (const item of items) {
    const span = item.wide && cols >= 2 ? 2 : 1;
    if (col + span > cols) { row++; col = 0; }
    if (row >= rows) { pages.push(cur); cur = { cells: [] }; row = 0; col = 0; }
    cur.cells.push({ item, row, col, span });
    col += span;
  }
  if (cur.cells.length || pages.length === 0) pages.push(cur);
  return pages;
}

export type Dir = 'left' | 'right' | 'up' | 'down';
export type Move = { kind: 'focus'; index: number } | { kind: 'page'; delta: 1 | -1; row: number; fromEnd: boolean } | { kind: 'none' };

/** Spatial focus movement on one page. Moving left from the first column or
 *  right from the last column changes page (the documented edge rule). */
export function move<T>(cells: Placed<T>[], index: number, dir: Dir): Move {
  const cur = cells[index];
  if (!cur) return cells.length ? { kind: 'focus', index: 0 } : { kind: 'none' };
  const center = cur.col + cur.span / 2;
  if (dir === 'left' || dir === 'right') {
    const sameRow = cells.map((c, i) => ({ c, i })).filter(x => x.c.row === cur.row).sort((a, b) => a.c.col - b.c.col);
    const pos = sameRow.findIndex(x => x.i === index);
    const next = sameRow[pos + (dir === 'right' ? 1 : -1)];
    if (next) return { kind: 'focus', index: next.i };
    return { kind: 'page', delta: dir === 'right' ? 1 : -1, row: cur.row, fromEnd: dir === 'left' };
  }
  const targetRow = cur.row + (dir === 'down' ? 1 : -1);
  const cand = cells.map((c, i) => ({ c, i })).filter(x => x.c.row === targetRow);
  if (!cand.length) return { kind: 'none' };
  cand.sort((a, b) => Math.abs(a.c.col + a.c.span / 2 - center) - Math.abs(b.c.col + b.c.span / 2 - center) || a.c.col - b.c.col);
  return { kind: 'focus', index: cand[0].i };
}

/** Where focus lands after a page change: same row, at the near edge. */
export function entryIndex<T>(cells: Placed<T>[], row: number, fromEnd: boolean): number {
  if (!cells.length) return -1;
  const maxRow = Math.max(...cells.map(c => c.row));
  const r = Math.min(row, maxRow);
  const inRow = cells.map((c, i) => ({ c, i })).filter(x => x.c.row === r).sort((a, b) => a.c.col - b.c.col);
  if (!inRow.length) return 0;
  return (fromEnd ? inRow[inRow.length - 1] : inRow[0]).i;
}
