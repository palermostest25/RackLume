// SPDX-License-Identifier: MIT
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { autoGrid, entryIndex, move, paginate } from './layout.ts';

const items = (n: number, wide: number[] = []) => Array.from({ length: n }, (_, i) => ({ id: i, wide: wide.includes(i) }));

test('paginates deterministically into cols x rows', () => {
  const pages = paginate(items(14), 3, 2);
  assert.equal(pages.length, 3);
  assert.deepEqual(pages.map(p => p.cells.length), [6, 6, 2]);
  assert.deepEqual(pages[0].cells.map(c => [c.row, c.col]), [[0, 0], [0, 1], [0, 2], [1, 0], [1, 1], [1, 2]]);
});

test('wide cards span two columns and wrap', () => {
  const pages = paginate(items(5, [2]), 3, 2);
  const c = pages[0].cells;
  assert.deepEqual(c.map(x => [x.row, x.col, x.span]), [[0, 0, 1], [0, 1, 1], [1, 0, 2], [1, 2, 1]]);
  assert.equal(pages[1].cells.length, 1);
});

test('empty board still has one page', () => {
  assert.equal(paginate([], 3, 2).length, 1);
});

test('arrow keys move spatially and change page at edges', () => {
  const cells = paginate(items(6), 3, 2)[0].cells;
  assert.deepEqual(move(cells, 0, 'right'), { kind: 'focus', index: 1 });
  assert.deepEqual(move(cells, 1, 'down'), { kind: 'focus', index: 4 });
  assert.deepEqual(move(cells, 4, 'up'), { kind: 'focus', index: 1 });
  assert.deepEqual(move(cells, 2, 'right'), { kind: 'page', delta: 1, row: 0, fromEnd: false });
  assert.deepEqual(move(cells, 3, 'left'), { kind: 'page', delta: -1, row: 1, fromEnd: true });
  assert.deepEqual(move(cells, 4, 'down'), { kind: 'none' });
});

test('page entry keeps the row and near edge', () => {
  const cells = paginate(items(6), 3, 2)[0].cells;
  assert.equal(entryIndex(cells, 1, true), 5);
  assert.equal(entryIndex(cells, 1, false), 3);
  const short = paginate(items(2), 3, 2)[0].cells;
  assert.equal(entryIndex(short, 1, false), 0); // row clamps
});

test('down from a wide card picks the nearest column', () => {
  const cells = paginate(items(5, [0]), 3, 2)[0].cells; // [wide 0-1][1] / [2][3][4]
  const r = move(cells, 0, 'down');
  assert.equal(r.kind, 'focus');
  assert.ok(r.kind === 'focus' && (r.index === 2 || r.index === 3));
});

test('auto grid prefers 3x2 on 16:9 and bigger cards for small racks', () => {
  assert.deepEqual(autoGrid(1920, 1080, 9, false), { cols: 3, rows: 2 });
  assert.deepEqual(autoGrid(1280, 720, 3, false), { cols: 2, rows: 2 });
  assert.deepEqual(autoGrid(1920, 1080, 2, false), { cols: 2, rows: 2 });
  assert.deepEqual(autoGrid(1920, 1080, 1, false), { cols: 2, rows: 2 });
});
