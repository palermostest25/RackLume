// SPDX-License-Identifier: MIT
import type { Status } from './types';

export function temp(c: number | undefined, unit: 'C' | 'F' = 'C'): string {
  if (c === undefined || c === null || Number.isNaN(c)) return '—';
  const v = unit === 'F' ? c * 9 / 5 + 32 : c;
  return `${Math.round(v)}`;
}

export function tempUnit(unit: 'C' | 'F' = 'C') { return unit === 'F' ? '°F' : '°C'; }

export function pct(p: number | undefined): string {
  if (p === undefined || p === null || Number.isNaN(p)) return '—';
  if (p > 0 && p < 1) return '<1%';
  return `${Math.round(p)}%`;
}

// Binary units, explicitly labelled (TiB, not TB).
export function bytes(n: number | undefined): string {
  if (n === undefined || n === null) return '—';
  const u = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return `${v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)} ${u[i]}`;
}

export function bits(bps: number | undefined): string {
  if (bps === undefined || bps === null) return '—';
  const u = ['b/s', 'kb/s', 'Mb/s', 'Gb/s', 'Tb/s'];
  let i = 0;
  let v = bps;
  while (v >= 1000 && i < u.length - 1) { v /= 1000; i++; }
  return `${v >= 100 ? Math.round(v) : v.toFixed(1)} ${u[i]}`;
}

export function age(iso: string | undefined, now = Date.now()): string {
  if (!iso) return 'never';
  const t = Date.parse(iso);
  if (!t || t < 0) return 'never';
  const s = Math.max(0, Math.round((now - t) / 1000));
  if (s < 5) return 'just now';
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 172800) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
}

export function duration(sec: number | undefined): string {
  if (!sec) return '—';
  const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}

export const statusLabel: Record<Status, string> = {
  ok: 'OK', warning: 'Warning', critical: 'Critical', stale: 'Stale', offline: 'Offline', unknown: 'Unknown',
};

export function clock(d: Date, h24: boolean): string {
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: !h24 });
}

// Severity for a usage bar.
export function barLevel(p: number | undefined, warn = 85, crit = 95): Status {
  if (p === undefined) return 'unknown';
  if (p >= crit) return 'critical';
  if (p >= warn) return 'warning';
  return 'ok';
}
