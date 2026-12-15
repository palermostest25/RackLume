// SPDX-License-Identifier: MIT
// Small instrument-panel primitives shared by tiles, the thermal strip and
// the detail view.
import type { ComponentChildren } from 'preact';
import type { Disk, Port, Status } from '../types';
import { barLevel, heat, heatColor, pct, speed, statusLabel, temp, tempDefaults, tempUnit, type Unit } from '../format';
import { StatusIcon } from '../icons';

export function Tag({ status, short }: { status: Status; short?: boolean }) {
  return <span class={`tag-st ${status}`}><StatusIcon status={status} />{!short && statusLabel[status]}</span>;
}

/** Sparkline: a thin trace with a faint fill. Scales to its box. */
export function Spark({ data, color = 'currentColor', min, max, class: cls }: { data?: number[]; color?: string; min?: number; max?: number; class?: string }) {
  if (!data || data.length < 3) return <svg class={`spark ${cls ?? ''}`} aria-hidden="true" />;
  let lo = Math.min(...data), hi = Math.max(...data);
  if (min !== undefined) lo = Math.min(lo, min);
  if (max !== undefined) hi = Math.max(hi, max);
  if (hi - lo < 4) { const m = (hi + lo) / 2; lo = m - 2; hi = m + 2; } // flat lines stay flat, not noisy
  const n = data.length - 1;
  const pts = data.map((v, i) => `${(i / n) * 100},${30 - ((v - lo) / (hi - lo)) * 26 - 2}`);
  return (
    <svg class={`spark ${cls ?? ''}`} viewBox="0 0 100 30" preserveAspectRatio="none" aria-hidden="true">
      <path d={`M0,30 L${pts.join(' L')} L100,30 Z`} fill={color} opacity=".12" />
      <path d={`M${pts.join(' L')}`} fill="none" stroke={color} stroke-width="1.5" vector-effect="non-scaling-stroke" stroke-linejoin="round" />
    </svg>
  );
}

/** Large temperature readout coloured on its own thermal scale. */
export function TempBig({ value, label, role = 'cpu', warn, crit, unit, size = 'lg', sub, spark }: {
  value?: number; label: string; role?: string; warn?: number; crit?: number; unit: Unit; size?: 'xl' | 'lg' | 'md' | 'sm'; sub?: ComponentChildren; spark?: number[];
}) {
  const [dw, dc] = tempDefaults(role);
  const w = warn ?? dw, c = crit ?? dc;
  const col = value === undefined ? 'var(--off)' : heatColor(heat(value, w, c));
  return (
    <div class={`tbig ${size}`}>
      <div class="tbig-label">{label}</div>
      <div class="tbig-val num" style={{ color: col }}>
        {value === undefined ? '—' : temp(value, unit)}<span class="tbig-unit">{tempUnit(unit)}</span>
      </div>
      <Scale value={value} warn={w} crit={c} />
      {spark && <Spark data={spark} color={col} />}
      {sub && <div class="tbig-sub">{sub}</div>}
    </div>
  );
}

/** Thin thermal scale with warn/crit ticks and a marker for the value. */
export function Scale({ value, warn, crit }: { value?: number; warn: number; crit: number }) {
  const h = heat(value, warn, crit);
  return (
    <div class="tscale" aria-hidden="true">
      <i class="tscale-fill" style={{ width: `${Math.max(2, h * 100)}%`, background: heatColor(h) }} />
      <i class="tscale-tick" style={{ left: '70%' }} /><i class="tscale-tick crit" style={{ left: '95%' }} />
    </div>
  );
}

/** Compact inline temperature: "48°" coloured. */
export function T({ v, role = 'cpu', warn, crit, unit, diskType }: { v?: number; role?: string; warn?: number; crit?: number; unit: Unit; diskType?: string }) {
  const [dw, dc] = tempDefaults(role, diskType);
  if (v === undefined) return <span class="t num muted">—</span>;
  return <span class="t num" style={{ color: heatColor(heat(v, warn ?? dw, crit ?? dc)) }}>{temp(v, unit)}°</span>;
}

export function Meter({ label, p, value, warn = 85, crit = 95, title }: { label: string; p?: number; value?: string; warn?: number; crit?: number; title?: string }) {
  const lvl = barLevel(p, warn, crit);
  return (
    <div class="meter" title={title}>
      <span class="meter-label">{label}</span>
      <span class={`meter-bar ${lvl}`} role="meter" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={p === undefined ? undefined : Math.round(p)}>
        <i style={{ width: `${Math.max(0, Math.min(100, p ?? 0))}%` }} />
      </span>
      <span class="meter-val num">{value ?? pct(p)}</span>
    </div>
  );
}

/** Drive bays: one cell per disk, tinted by temperature; problems outlined. */
export function Bays({ disks, unit, max = 24, labels = true }: { disks: Disk[]; unit: Unit; max?: number; labels?: boolean }) {
  const shown = disks.slice(0, max);
  return (
    <div class="bays" role="list" aria-label="Drives">
      {shown.map(d => {
        const [w, c] = tempDefaults('disk', d.type);
        const h = d.temperature === undefined ? -1 : heat(d.temperature, w, c);
        const bad = d.status === 'critical' || d.status === 'warning';
        return (
          <div role="listitem" key={d.id} class={`bay ${bad ? 'bad ' + d.status : ''} ${h < 0 ? 'na' : ''}`}
            style={h >= 0 ? { '--heat': heatColor(h) } as any : undefined}
            title={`${d.device}${d.model ? ' · ' + d.model : ''}${d.temperature !== undefined ? ` · ${temp(d.temperature, unit)}${tempUnit(unit)}` : ''}${d.notes?.length ? ' · ' + d.notes.join('; ') : ''}`}>
            <span class="bay-t num">{d.temperature === undefined ? '—' : temp(d.temperature, unit)}</span>
            {labels && <span class="bay-n">{shortDev(d.device)}</span>}
          </div>
        );
      })}
      {disks.length > max && <div class="bay more num">+{disks.length - max}</div>}
    </div>
  );
}

function shortDev(s: string) {
  return s.replace(/^\/dev\//, '').replace(/^nvme(\d+)n1$/, 'nvme$1').slice(0, 6);
}

/** Switch faceplate: one cell per port. */
export function Ports({ ports }: { ports: Port[] }) {
  return (
    <div class="ports" role="list" aria-label="Ports">
      {ports.map(p => (
        <div role="listitem" key={p.n} class={`port ${p.up ? 'up' : 'down'} ${p.disabled ? 'off' : ''} ${p.uplink ? 'uplink' : ''} ${p.sfp ? 'sfp' : ''} ${p.speedMbps && p.speedMbps < 1000 ? 'slow' : ''}`}
          title={`Port ${p.n}${p.name ? ' · ' + p.name : ''} · ${p.disabled ? 'disabled' : p.up ? speed(p.speedMbps) || 'up' : 'down'}${p.poe ? ' · PoE' : ''}${p.uplink ? ' · uplink' : ''}`}>
          <span class="port-n num">{p.n}</span>
          <span class="port-s num">{p.up ? speed(p.speedMbps) : ''}</span>
          {p.poe && <i class="port-poe" />}
        </div>
      ))}
    </div>
  );
}

/** One dot per guest/container: running, unhealthy, paused, stopped. */
export function Dots({ code, label }: { code?: string; label: string }) {
  if (!code) return null;
  const n = { r: 0, u: 0, p: 0, s: 0 } as Record<string, number>;
  for (const c of code) n[c] = (n[c] ?? 0) + 1;
  const order = 'urps';
  const sorted = [...code].sort((a, b) => order.indexOf(a) - order.indexOf(b));
  return (
    <div class="dots-strip" role="img" aria-label={`${label}: ${n.r} running${n.u ? `, ${n.u} unhealthy` : ''}${n.p ? `, ${n.p} paused` : ''}${n.s ? `, ${n.s} stopped` : ''}`}>
      {sorted.map((c, i) => <i key={i} class={`d-${c}`} />)}
    </div>
  );
}

export function dotCounts(code?: string) {
  const n = { r: 0, u: 0, p: 0, s: 0 } as Record<string, number>;
  for (const c of code ?? '') n[c] = (n[c] ?? 0) + 1;
  return n;
}

export function KV({ k, children, cls }: { k: ComponentChildren; children: ComponentChildren; cls?: string }) {
  return <div class={`kv ${cls ?? ''}`}><span>{k}</span><b class="num">{children}</b></div>;
}

/** History chart that takes whatever height its tile has left. Each series
 *  is scaled on its own (they have different units); the legend shows the
 *  latest value of each. Collapses to nothing when there is no room. */
export interface Series {
  label: string; data?: number[]; color: string; fmt: (v: number) => string;
  /** Fixed floor/ceiling (e.g. 0 for rates, 0–100 for percentages). */
  lo?: number; hi?: number;
  /** Smallest range shown, so sensor noise does not fill the chart. */
  span?: number;
}

export function FillChart({ series, title }: { series: Series[]; title?: string }) {
  const live = series.filter(s => s.data && s.data.length >= 3);
  if (!live.length) return <div class="fill-chart empty" aria-hidden="true" />;
  return (
    <div class="fill-chart" aria-hidden="true">
      <div class="fc-legend">
        {title && <span class="fc-title">{title}</span>}
        {live.map(s => <span key={s.label}><i style={{ background: s.color }} />{s.label} <b class="num">{s.fmt(s.data![s.data!.length - 1])}</b></span>)}
      </div>
      <svg viewBox="0 0 100 40" preserveAspectRatio="none">
        {[10, 20, 30].map(y => <line key={y} x1="0" x2="100" y1={y} y2={y} class="fc-grid" />)}
        {live.map(s => {
          const d = s.data!;
          let lo = Math.min(...d), hi = Math.max(...d);
          const pad = Math.max(hi - lo, 1e-9) * 0.15;
          lo = s.lo ?? lo - pad;
          hi = s.hi ?? hi + pad;
          const span = s.span ?? 0;
          if (hi - lo < span) {
            if (s.lo !== undefined) hi = lo + span;
            else if (s.hi !== undefined) lo = hi - span;
            else { const mid = (hi + lo) / 2; lo = mid - span / 2; hi = mid + span / 2; }
          }
          if (hi - lo < 1e-9) hi = lo + 1;
          const n = d.length - 1;
          const pts = d.map((v, i) => `${((i / n) * 100).toFixed(2)},${(40 - ((v - lo) / (hi - lo)) * 40).toFixed(2)}`).join(' L');
          return <path key={s.label} d={`M${pts}`} fill="none" stroke={s.color} stroke-width="1.6" vector-effect="non-scaling-stroke" stroke-linejoin="round" />;
        })}
      </svg>
    </div>
  );
}
