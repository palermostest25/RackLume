// SPDX-License-Identifier: MIT
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { entryIndex, move, pack, unitGrid, type Rect } from './layout.ts';

type T = { id: number; w: number; h: number };
const sz = (t: T) => ({ w: t.w, h: t.h });
const items = (...s: [number, number][]) => s.map(([w, h], id) => ({ id, w, h }));
const covered = (cells: Rect[], cols: number, rows: number) => {
  const g = Array.from({ length: rows }, () => Array(cols).fill(0));
  for (const c of cells) for (let y = c.y; y < c.y + c.h; y++) for (let x = c.x; x < c.x + c.w; x++) g[y][x]++;
  return g;
};

test('unit grid follows the board area', () => {
  assert.deepEqual(unitGrid(1828, 850, 16), { cols: 12, rows: 6 }); // 1080p TV
  assert.deepEqual(unitGrid(990, 1600, 16), { cols: 6, rows: 12 }); // portrait
  assert.deepEqual(unitGrid(3300, 1150, 21.3), { cols: 16, rows: 6 }); // ultrawide
  assert.deepEqual(unitGrid(300, 200, 16), { cols: 4, rows: 3 }); // never degenerate
});

test('packs first-fit in order without overlap and pages when full', () => {
  const pages = pack(items([4, 3], [4, 3], [4, 3], [4, 2], [4, 2], [4, 2], [4, 3]), sz, 12, 6, false);
  assert.equal(pages.length, 2);
  assert.deepEqual(pages[0].map(c => [c.item.id, c.x, c.y]), [[0, 0, 0], [1, 4, 0], [2, 8, 0], [3, 0, 3], [4, 4, 3], [5, 8, 3]]);
  assert.deepEqual(pages[1].map(c => c.item.id), [6]);
  for (const row of covered(pages[0], 12, 6)) for (const n of row) assert.ok(n <= 1);
});

test('small tiles back-fill gaps on the current page', () => {
  const pages = pack(items([8, 2], [4, 4], [2, 1], [2, 1]), sz, 12, 6, false);
  assert.equal(pages.length, 1);
  assert.deepEqual(pages[0].map(c => [c.x, c.y]), [[0, 0], [8, 0], [0, 2], [2, 2]]);
});

test('grows tiles so a page has no holes', () => {
  const pages = pack(items([4, 3], [4, 3], [4, 2]), sz, 12, 6);
  const g = covered(pages[0], 12, 6);
  for (const row of g) for (const n of row) assert.equal(n, 1);
});

test('oversized tiles are clamped to the grid', () => {
  const p = pack(items([20, 9]), sz, 12, 6, false);
  assert.deepEqual([p[0][0].w, p[0][0].h], [12, 6]);
});

test('spatial focus moves between mixed tile sizes', () => {
  //  [0 0 1]
  //  [0 0 2]
  //  [3 4 4]
  const r: Rect[] = [{ x: 0, y: 0, w: 2, h: 2 }, { x: 2, y: 0, w: 1, h: 1 }, { x: 2, y: 1, w: 1, h: 1 }, { x: 0, y: 2, w: 1, h: 1 }, { x: 1, y: 2, w: 2, h: 1 }];
  assert.deepEqual(move(r, 0, 'right'), { kind: 'focus', index: 1 });
  assert.deepEqual(move(r, 2, 'left'), { kind: 'focus', index: 0 });
  assert.deepEqual(move(r, 2, 'down'), { kind: 'focus', index: 4 });
  assert.deepEqual(move(r, 0, 'down'), { kind: 'focus', index: 3 });
  assert.deepEqual(move(r, 4, 'up'), { kind: 'focus', index: 2 });
  assert.deepEqual(move(r, 3, 'up'), { kind: 'focus', index: 0 });
  assert.deepEqual(move(r, 1, 'right'), { kind: 'edge', dir: 'right' });
  assert.deepEqual(move(r, 3, 'left'), { kind: 'edge', dir: 'left' });
  assert.deepEqual(move(r, 1, 'up'), { kind: 'none' });
});

test('page entry lands on the near edge closest to the previous row', () => {
  const r: Rect[] = [{ x: 0, y: 0, w: 4, h: 3 }, { x: 4, y: 0, w: 8, h: 3 }, { x: 0, y: 3, w: 6, h: 3 }, { x: 6, y: 3, w: 6, h: 3 }];
  assert.equal(entryIndex(r, false, 0), 0);
  assert.equal(entryIndex(r, false, 5), 2);
  assert.equal(entryIndex(r, true, 5), 3);
  assert.equal(entryIndex([], false), -1);
});

test('a tile that does not fit moves on while smaller ones fill the page', () => {
  const pages = pack(items([8, 4], [8, 4], [4, 2]), sz, 12, 6, false);
  assert.equal(pages.length, 2);
  assert.deepEqual(pages[0].map(c => [c.item.id, c.x, c.y]), [[0, 0, 0], [2, 8, 0]]);
  assert.deepEqual(pages[1].map(c => c.item.id), [1]);
});
