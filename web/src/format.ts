// SPDX-License-Identifier: MIT
import type { Status } from './types';

export type Unit = 'C' | 'F';

export function temp(c: number | undefined, unit: Unit = 'C'): string {
  if (c === undefined || c === null || Number.isNaN(c)) return '—';
  const v = unit === 'F' ? c * 9 / 5 + 32 : c;
  return `${Math.round(v)}`;
}

export function tempUnit(unit: Unit = 'C') { return unit === 'F' ? '°F' : '°C'; }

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
  return `${v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)} ${u[i]}`;
}

export function speed(mbps: number | undefined): string {
  if (!mbps) return '';
  return mbps >= 1000 ? `${mbps / 1000}G` : `${mbps}M`;
}

export function ms(v: number | undefined): string {
  if (v === undefined || v === null) return '—';
  return v < 10 ? `${v.toFixed(1)} ms` : `${Math.round(v)} ms`;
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

export function dateLine(d: Date): string {
  return d.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' });
}

// Severity for a usage bar.
export function barLevel(p: number | undefined, warn = 85, crit = 95): Status {
  if (p === undefined) return 'unknown';
  if (p >= crit) return 'critical';
  if (p >= warn) return 'warning';
  return 'ok';
}

/** Default thresholds by sensor role (mirror internal/thermal.Defaults). */
export function tempDefaults(role: string, diskType?: string): [number, number] {
  switch (role) {
    case 'cpu': case 'gpu': return [85, 95];
    case 'disk': return diskType?.toLowerCase() === 'nvme' ? [70, 80] : [55, 65];
    case 'ambient': return [30, 35];
    case 'inlet': return [32, 38];
    case 'exhaust': return [45, 55];
    case 'ups': return [40, 50];
    case 'network': return [90, 105];
    default: return [70, 85];
  }
}

/** 0..1 position of a temperature on its own scale: 0 = cool, 1 = critical.
 *  The "comfortable" band is the lower 60 % so normal readings sit in the
 *  cool-to-green range and only genuinely hot parts turn amber/red. */
export function heat(v: number | undefined, warn: number, crit: number): number {
  if (v === undefined) return 0;
  const cool = warn - (crit - warn) * 3; // e.g. CPU 85/95 → cool at 55
  if (v <= cool) return Math.max(0, (v - (cool - 25)) / 25) * 0.35;
  if (v < warn) return 0.35 + (v - cool) / (warn - cool) * 0.35;
  if (v < crit) return 0.7 + (v - warn) / (crit - warn) * 0.25;
  return 1;
}

/** Thermal colour ramp: steel → teal → green → amber → red. */
export function heatColor(h: number): string {
  const stops: [number, [number, number, number]][] = [
    [0, [94, 129, 172]], [0.3, [72, 186, 196]], [0.55, [120, 200, 120]], [0.72, [235, 190, 70]], [0.88, [240, 130, 60]], [1, [235, 72, 72]],
  ];
  for (let i = 1; i < stops.length; i++) {
    if (h <= stops[i][0]) {
      const [a, ca] = stops[i - 1], [b, cb] = stops[i];
      const t = (h - a) / (b - a);
      const c = ca.map((x, k) => Math.round(x + (cb[k] - x) * t));
      return `rgb(${c[0]},${c[1]},${c[2]})`;
    }
  }
  return 'rgb(235,72,72)';
}

export function tempColor(v: number | undefined, warn: number, crit: number): string {
  return heatColor(heat(v, warn, crit));
}

export function tempStatus(v: number | undefined, warn: number, crit: number): Status {
  if (v === undefined) return 'unknown';
  if (v >= crit) return 'critical';
  if (v >= warn) return 'warning';
  return 'ok';
}

export function plural(n: number, one: string, many = one + 's') { return `${n} ${n === 1 ? one : many}`; }

/* ---------------- Cooler ---------------- */

export function onOff(on: boolean | null | undefined): string { return on === true ? 'On' : on === false ? 'Off' : 'Unknown'; }
export function coolerMode(mode: string): string { return mode === 'auto' ? 'automatic' : mode === 'on' || mode === 'off' ? 'manual' : mode; }
export function wh(v: number | undefined): string { return v === undefined ? '—' : v >= 1000 ? `${(v / 1000).toFixed(v >= 10000 ? 0 : 1)} kWh` : `${Math.round(v)} Wh`; }
/** Time left until an instant, or undefined once it has passed. */
export function timeLeft(iso: string | undefined, now = Date.now()): string | undefined {
  const s = iso ? (Date.parse(iso) - now) / 1000 : NaN;
  return s > 0 ? duration(Math.max(60, s)) : undefined;
}
/** One line on what the temperature rule will do. Degrees are always Celsius here, like the settings. */
export function autoLine(c: { autoEnabled?: boolean; autoBlocked?: boolean; onAboveC?: number; minOnSec?: number; autoPausedUntil?: string }): string {
  if (c.autoEnabled === undefined) return '';
  if (!c.autoEnabled) return 'Automatic is off: it only runs when you turn it on';
  if (c.autoBlocked) return "Automatic can't act: RackPilot's master switch is off";
  const p = timeLeft(c.autoPausedUntil);
  if (p) return `Automatic is paused for ${p}`;
  return `Automatic is on${c.onAboveC !== undefined ? `: starts above ${c.onAboveC} °C` : ''}${c.minOnSec ? `, runs at least ${duration(c.minOnSec)}` : ''}`;
}
