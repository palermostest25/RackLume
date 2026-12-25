// SPDX-License-Identifier: MIT
// Interactive 24–48h multi-line temperature graphs for WebUI (desktop/mobile)
// and 10-foot paged TV wallboards.
import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { api, navigate } from '../api';
import { temp, tempUnit, type Unit } from '../format';
import { Icon } from '../icons';
import type { TempQueryResult, TempSeriesOut, ThermalConfig } from '../types';

export const PALETTE = [
  '#3FB8A8', '#F0B429', '#5FA8FF', '#F2545B', '#B388FF',
  '#7CC46A', '#FF8A65', '#4DD0E1', '#F48FB1', '#DCE775',
  '#80CBC4', '#FFD54F', '#90CAF9', '#EF9A9A', '#CE93D8',
];

function fmtTimeTick(unix: number, clock24h: boolean, spanHours: number): string {
  const d = new Date(unix * 1000);
  const hh = d.getHours();
  const mm = String(d.getMinutes()).padStart(2, '0');
  const t = clock24h ? `${String(hh).padStart(2, '0')}:${mm}` : `${((hh + 11) % 12) + 1}:${mm}${hh < 12 ? 'a' : 'p'}`;
  if (spanHours > 24) {
    const day = d.toLocaleDateString(undefined, { weekday: 'short' });
    return `${day} ${t}`;
  }
  return t;
}

function fmtTooltipTime(unix: number, clock24h: boolean): string {
  const d = new Date(unix * 1000);
  const day = d.toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' });
  const hh = d.getHours();
  const mm = String(d.getMinutes()).padStart(2, '0');
  const t = clock24h ? `${String(hh).padStart(2, '0')}:${mm}` : `${((hh + 11) % 12) + 1}:${mm} ${hh < 12 ? 'AM' : 'PM'}`;
  return `${day} · ${t}`;
}

function nearestValue(pts: { t: number; v: number }[], targetT: number): number | undefined {
  if (!pts.length) return undefined;
  let lo = 0, hi = pts.length - 1;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (pts[mid].t < targetT) lo = mid + 1;
    else hi = mid;
  }
  const cand = pts[lo];
  const prev = lo > 0 ? pts[lo - 1] : cand;
  const best = Math.abs(prev.t - targetT) < Math.abs(cand.t - targetT) ? prev : cand;
  return best.v;
}

export interface TempLineChartProps {
  series: TempSeriesOut[];
  from: number;
  to: number;
  unit: Unit;
  clock24h: boolean;
  showThresholds: boolean;
  height?: number;
  tv?: boolean;
  title?: string;
  subtitle?: string;
  onOpenDevice?: (deviceId: string) => void;
  showDeviceInLegend?: boolean;
}

/** Multi-line temperature chart with Y-axis ticks, time labels, threshold lines,
 *  clickable legend toggles, and hover/touch crosshair scrubbing. */
export function TempLineChart({
  series, from, to, unit, clock24h, showThresholds, height = 250, tv = false,
  title, subtitle, onOpenDevice, showDeviceInLegend = true,
}: TempLineChartProps) {
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  const [hoverT, setHoverT] = useState<number | null>(null);
  const svgRef = useRef<SVGSVGElement>(null);

  const visible = useMemo(() => series.filter(s => !hidden.has(s.key) && s.points.length > 0), [series, hidden]);
  const spanHours = Math.max(1, Math.round((to - from) / 3600));

  // Compute Y domain in °C with comfortable padding & minimum 8°C span.
  const { lo, hi, warnLine, critLine } = useMemo(() => {
    let minV = Infinity, maxV = -Infinity;
    let wMin = Infinity, cMin = Infinity;
    for (const s of visible) {
      for (const p of s.points) {
        if (p.v < minV) minV = p.v;
        if (p.v > maxV) maxV = p.v;
      }
      if (s.warn !== undefined && s.warn < wMin) wMin = s.warn;
      if (s.crit !== undefined && s.crit < cMin) cMin = s.crit;
    }
    if (!isFinite(minV)) { minV = 20; maxV = 60; }
    let span = maxV - minV;
    if (span < 8) {
      const mid = (minV + maxV) / 2;
      minV = mid - 4;
      maxV = mid + 4;
    } else {
      minV -= span * 0.1;
      maxV += span * 0.12;
    }
    // Include warn line if within 12°C of peak so it's visible without crushing the scale.
    const wl = showThresholds && isFinite(wMin) && wMin <= maxV + 12 && wMin >= minV - 6 ? wMin : undefined;
    const cl = showThresholds && isFinite(cMin) && cMin <= maxV + 10 && cMin >= minV - 6 ? cMin : undefined;
    if (wl !== undefined) maxV = Math.max(maxV, wl + 2);
    if (cl !== undefined) maxV = Math.max(maxV, cl + 2);
    return { lo: Math.floor(minV), hi: Math.ceil(maxV), warnLine: wl, critLine: cl };
  }, [visible, showThresholds]);

  const W = 1000;
  const H = Math.max(160, height);
  const padL = 52;
  const padR = 16;
  const padT = 14;
  const padB = 28;
  const plotW = W - padL - padR;
  const plotH = H - padT - padB;
  const tSpan = Math.max(60, to - from);
  const ySpan = Math.max(1, hi - lo);

  const xOf = (t: number) => padL + ((t - from) / tSpan) * plotW;
  const yOf = (v: number) => padT + (1 - (v - lo) / ySpan) * plotH;

  const yTicks = [0, 0.25, 0.5, 0.75, 1].map(f => lo + f * ySpan);
  const xTickCount = spanHours >= 36 ? 6 : 4;
  const xTicks = Array.from({ length: xTickCount + 1 }, (_, i) => Math.round(from + (i / xTickCount) * tSpan));

  const onPointer = (clientX: number) => {
    if (tv) return;
    const el = svgRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const rel = ((clientX - rect.left) / Math.max(1, rect.width)) * W;
    const clamped = Math.max(padL, Math.min(W - padR, rel));
    const t = Math.round(from + ((clamped - padL) / plotW) * tSpan);
    setHoverT(t);
  };

  const toggleSeries = (key: string, solo = false) => {
    if (tv) return;
    setHidden(prev => {
      if (solo) {
        const allOthersHidden = series.every(s => s.key === key || prev.has(s.key));
        if (allOthersHidden) return new Set();
        return new Set(series.filter(s => s.key !== key).map(s => s.key));
      }
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else if (series.length - next.size > 1) next.add(key);
      return next;
    });
  };

  const labelOf = (s: TempSeriesOut) => {
    if (!showDeviceInLegend) return s.label;
    if (s.label.toLowerCase() === s.deviceName.toLowerCase()) return s.deviceName;
    return `${s.deviceName} · ${s.label}`;
  };

  const hoverRows = hoverT !== null
    ? visible.map((s) => ({ s, color: PALETTE[series.indexOf(s) % PALETTE.length], v: nearestValue(s.points, hoverT) }))
      .filter((r): r is { s: TempSeriesOut; color: string; v: number } => r.v !== undefined)
      .sort((a, b) => b.v - a.v)
    : [];

  return (
    <div class={`tchart-card ${tv ? 'is-tv' : ''}`}>
      {(title || subtitle) && (
        <div class="tchart-head">
          <div>
            {title && (onOpenDevice && series[0] ? (
              <button class="tchart-title-btn" onClick={() => onOpenDevice(series[0].deviceId)}>{title}</button>
            ) : <h3 class="tchart-title">{title}</h3>)}
            {subtitle && <span class="tchart-sub">{subtitle}</span>}
          </div>
          {series.length === 1 && series[0].current !== undefined && (
            <div class="tchart-stat num">
              <b>{temp(series[0].current, unit)}{tempUnit(unit)}</b>
              <span class="muted">min {temp(series[0].min, unit)}° · max {temp(series[0].max, unit)}°</span>
            </div>
          )}
        </div>
      )}

      <div class="tchart-wrap">
        <svg
          ref={svgRef}
          class="tchart-svg"
          viewBox={`0 0 ${W} ${H}`}
          preserveAspectRatio="none"
          onMouseMove={e => onPointer(e.clientX)}
          onMouseLeave={() => setHoverT(null)}
          onTouchMove={e => { if (e.touches[0]) onPointer(e.touches[0].clientX); }}
          onTouchEnd={() => setHoverT(null)}
        >
          {/* Horizontal grid + Y labels */}
          {yTicks.map((v, i) => {
            const y = yOf(v);
            return (
              <g key={i}>
                <line x1={padL} x2={W - padR} y1={y} y2={y} class="tc-grid" />
                <text x={padL - 8} y={y + 4} text-anchor="end" class="tc-axis">{temp(v, unit)}°</text>
              </g>
            );
          })}

          {/* Vertical grid + X time labels */}
          {xTicks.map((t, i) => {
            const x = xOf(t);
            return (
              <g key={i}>
                <line x1={x} x2={x} y1={padT} y2={H - padB} class="tc-grid v" />
                <text x={x} y={H - 7} text-anchor={i === 0 ? 'start' : i === xTicks.length - 1 ? 'end' : 'middle'} class="tc-axis">
                  {i === xTicks.length - 1 ? 'Now' : fmtTimeTick(t, clock24h, spanHours)}
                </text>
              </g>
            );
          })}

          {/* Threshold reference lines */}
          {warnLine !== undefined && (
            <g>
              <line x1={padL} x2={W - padR} y1={yOf(warnLine)} y2={yOf(warnLine)} class="tc-thresh warn" />
              <text x={W - padR - 4} y={yOf(warnLine) - 4} text-anchor="end" class="tc-thresh-lbl warn">warn {temp(warnLine, unit)}°</text>
            </g>
          )}
          {critLine !== undefined && (
            <g>
              <line x1={padL} x2={W - padR} y1={yOf(critLine)} y2={yOf(critLine)} class="tc-thresh crit" />
              <text x={W - padR - 4} y={yOf(critLine) - 4} text-anchor="end" class="tc-thresh-lbl crit">crit {temp(critLine, unit)}°</text>
            </g>
          )}

          {/* Data polylines (break lines on gaps > 15 min so outages don't draw fake ramps) */}
          {visible.map(s => {
            const color = PALETTE[series.indexOf(s) % PALETTE.length];
            const gapSec = Math.max(900, tSpan / 16);
            const segs: string[] = [];
            let cur: string[] = [];
            for (let i = 0; i < s.points.length; i++) {
              const p = s.points[i];
              if (i > 0 && p.t - s.points[i - 1].t > gapSec) {
                if (cur.length) segs.push(`M${cur.join(' L')}`);
                cur = [];
              }
              cur.push(`${xOf(p.t).toFixed(1)},${yOf(p.v).toFixed(1)}`);
            }
            if (cur.length) segs.push(`M${cur.join(' L')}`);
            const last = s.points[s.points.length - 1];
            return (
              <g key={s.key}>
                {segs.map((d, idx) => (
                  <path key={idx} d={d} fill="none" stroke={color} stroke-width={tv ? 2.6 : 2} stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke" />
                ))}
                {last && <circle cx={xOf(last.t)} cy={yOf(last.v)} r={tv ? 4 : 3.2} fill={color} />}
              </g>
            );
          })}

          {/* Hover crosshair */}
          {hoverT !== null && (
            <g>
              <line x1={xOf(hoverT)} x2={xOf(hoverT)} y1={padT} y2={H - padB} class="tc-crosshair" />
              {hoverRows.slice(0, 12).map(r => (
                <circle key={r.s.key} cx={xOf(hoverT)} cy={yOf(r.v)} r="4" fill={r.color} stroke="var(--bg)" stroke-width="1.5" />
              ))}
            </g>
          )}
        </svg>

        {hoverT !== null && hoverRows.length > 0 && (
          <div class="tchart-tip" style={{ left: xOf(hoverT) > W * 0.58 ? '12px' : undefined, right: xOf(hoverT) <= W * 0.58 ? '12px' : undefined }}>
            <div class="tchart-tip-time num">{fmtTooltipTime(hoverT, clock24h)}</div>
            {hoverRows.slice(0, 10).map(r => (
              <div key={r.s.key} class="tchart-tip-row">
                <i style={{ background: r.color }} />
                <span>{labelOf(r.s)}</span>
                <b class="num">{temp(r.v, unit)}{tempUnit(unit)}</b>
              </div>
            ))}
            {hoverRows.length > 10 && <div class="muted" style={{ fontSize: '11px' }}>+{hoverRows.length - 10} more</div>}
          </div>
        )}
      </div>

      {/* Interactive legend with current / min / max / delta */}
      <div class="tchart-legend">
        {series.map((s, idx) => {
          const color = PALETTE[idx % PALETTE.length];
          const off = hidden.has(s.key);
          const delta = s.delta ?? 0;
          return (
            <button
              key={s.key}
              class={`tc-leg ${off ? 'off' : ''}`}
              onClick={() => toggleSeries(s.key, false)}
              onDblClick={() => toggleSeries(s.key, true)}
              title="Click to toggle · Double-click to solo"
              tabIndex={tv ? -1 : 0}
            >
              <i style={{ background: color }} />
              <span class="tc-leg-name">{labelOf(s)}</span>
              <b class="num">{temp(s.current, unit)}{tempUnit(unit)}</b>
              <span class="tc-leg-mm num">{temp(s.min, unit)}–{temp(s.max, unit)}°</span>
              {Math.abs(delta) >= 0.5 && (
                <span class={`tc-leg-d num ${delta > 0 ? 'up' : 'dn'}`}>{delta > 0 ? '+' : ''}{temp(delta, unit === 'F' ? 'C' : 'C')}°</span>
              )}
            </button>
          );
        })}
      </div>
    </div>
  );
}

const ROLES = [
  { id: '', label: 'All roles' },
  { id: 'ambient,inlet,exhaust', label: 'Air' },
  { id: 'cpu', label: 'CPU' },
  { id: 'disk', label: 'Drives' },
  { id: 'gpu', label: 'GPU' },
  { id: 'board,other', label: 'Board / Net' },
];

export function TempsView({
  unit, clock24h, wall, role, thermal, page, onPages, onOpenDevice,
}: {
  unit: Unit;
  clock24h: boolean;
  wall: boolean;
  role: string;
  thermal?: ThermalConfig;
  page: number;
  onPages: (n: number) => void;
  onOpenDevice: (id: string) => void;
}) {
  const defaultHours = thermal?.defaultWindowHours || 24;
  const retention = thermal?.retentionHours || 24;
  const [hours, setHours] = useState<number>(defaultHours);
  const [mode, setMode] = useState<'simple' | 'detail'>(thermal?.defaultMode || 'simple');
  const [groupBy, setGroupBy] = useState<'device' | 'role' | 'overlay'>(thermal?.groupBy || 'device');
  const [roleFilter, setRoleFilter] = useState<string>('');
  const [deviceFilter, setDeviceFilter] = useState<string>('');
  const [includeHidden, setIncludeHidden] = useState<boolean>(!!thermal?.includeHidden);
  const [showThresholds, setShowThresholds] = useState<boolean>(thermal?.showThresholds !== false);
  const [data, setData] = useState<TempQueryResult | null>(null);
  const [err, setErr] = useState<string>('');

  // Sync defaults when server thermal config changes (e.g. from Admin).
  useEffect(() => {
    if (!thermal) return;
    setHours(thermal.defaultWindowHours || 24);
    setMode(thermal.defaultMode || 'simple');
    setGroupBy(thermal.groupBy || 'device');
    setIncludeHidden(!!thermal.includeHidden);
    setShowThresholds(thermal.showThresholds !== false);
  }, [thermal?.defaultWindowHours, thermal?.defaultMode, thermal?.groupBy, thermal?.includeHidden, thermal?.showThresholds]);

  useEffect(() => {
    let alive = true;
    const load = () => {
      const qs = new URLSearchParams({
        hours: String(hours),
        mode: wall ? 'simple' : mode,
        maxPoints: wall ? '240' : '360',
        includeHidden: includeHidden ? '1' : '0',
      });
      if (!wall && roleFilter) qs.set('roles', roleFilter);
      if (!wall && deviceFilter) qs.set('device', deviceFilter);
      api.get<TempQueryResult>(`/api/temps?${qs}`)
        .then(r => { if (alive) { setData(r); setErr(''); } })
        .catch(e => alive && setErr(String(e.message || e)));
    };
    load();
    const t = setInterval(load, 20000);
    return () => { alive = false; clearInterval(t); };
  }, [hours, mode, roleFilter, deviceFilter, includeHidden, wall]);

  // Also load detail data on TV page 1+ so TV pages show per-device sensors too.
  const [tvDetail, setTvDetail] = useState<TempQueryResult | null>(null);
  useEffect(() => {
    if (!wall) return;
    let alive = true;
    const load = () => {
      api.get<TempQueryResult>(`/api/temps?hours=${hours}&mode=detail&maxPoints=180&includeHidden=${includeHidden ? '1' : '0'}`)
        .then(r => { if (alive) setTvDetail(r); })
        .catch(() => {});
    };
    load();
    const t = setInterval(load, 30000);
    return () => { alive = false; clearInterval(t); };
  }, [wall, hours, includeHidden]);

  const series = data?.series ?? [];

  // Group series by device or role for chart cards.
  const deviceGroups = useMemo(() => {
    const src = wall ? (tvDetail?.series ?? series) : series;
    const m = new Map<string, { id: string; name: string; series: TempSeriesOut[] }>();
    for (const s of src) {
      const g = m.get(s.deviceId) ?? { id: s.deviceId, name: s.deviceName, series: [] };
      g.series.push(s);
      m.set(s.deviceId, g);
    }
    return [...m.values()];
  }, [series, tvDetail, wall]);

  const roleGroups = useMemo(() => {
    const buckets: { id: string; title: string; roles: Set<string>; series: TempSeriesOut[] }[] = [
      { id: 'air', title: 'Rack air & inlet', roles: new Set(['ambient', 'inlet', 'exhaust']), series: [] },
      { id: 'cpu', title: 'CPUs & GPUs', roles: new Set(['cpu', 'gpu']), series: [] },
      { id: 'disk', title: 'Drives', roles: new Set(['disk']), series: [] },
      { id: 'other', title: 'Board, network & other', roles: new Set(['board', 'vrm', 'dimm', 'other']), series: [] },
    ];
    for (const s of series) {
      const b = buckets.find(x => x.roles.has(s.role)) ?? buckets[3];
      b.series.push(s);
    }
    return buckets.filter(b => b.series.length > 0);
  }, [series]);

  // TV pagination: page 0 = big rack overview multi-line graph; pages 1..N = 4 device charts per page.
  const tvPerPage = 4;
  const tvPages = wall ? 1 + Math.ceil(deviceGroups.length / tvPerPage) : 1;
  useEffect(() => { onPages(Math.max(1, tvPages)); }, [tvPages]);

  const windowChoices = useMemo(() => {
    const base = [1, 6, 12, 24, 36, 48];
    if (retention > 48) base.push(72);
    if (retention >= 168) base.push(168);
    return base.filter(h => h <= Math.max(retention, 24));
  }, [retention]);

  const allDevices = useMemo(() => {
    const m = new Map<string, string>();
    for (const s of data?.allSensors ?? []) m.set(s.deviceId, s.deviceName);
    return [...m.entries()];
  }, [data?.allSensors]);

  const stats = useMemo(() => {
    let air: TempSeriesOut | undefined;
    let hottest: TempSeriesOut | undefined;
    let peakDrive: TempSeriesOut | undefined;
    for (const s of series) {
      if ((s.role === 'ambient' || s.deviceKind === 'environment') && (!air || s.primary)) air = s;
      if (s.current !== undefined && (!hottest || (hottest.current ?? -999) < s.current)) hottest = s;
      if (s.role === 'disk' && s.current !== undefined && (!peakDrive || (peakDrive.current ?? -999) < s.current)) peakDrive = s;
    }
    return { air, hottest, peakDrive };
  }, [series]);

  if (err) return <div class="msg err" style={{ margin: '1rem' }}>Could not load temperature history: {err}</div>;
  if (!data) return <div class="empty"><Icon name="thermometer" /><b>Loading temperature graphs…</b></div>;

  // ---- TV wallboard mode (paged 10-foot full-screen charts) ----
  if (wall) {
    const pg = Math.min(page, Math.max(0, tvPages - 1));
    if (pg === 0) {
      return (
        <div class="temps-tv">
          <div class="temps-tv-head">
            <span class="temps-tv-title"><Icon name="thermometer" />Rack Temperatures — Last {data.hours}h</span>
            <span class="muted num">Logging {data.allSensors.length} sensors · {data.retentionHours}h retention ({data.sampleIntervalSec}s interval)</span>
          </div>
          {series.length === 0 ? (
            <div class="empty"><Icon name="thermometer" /><b>Collecting temperature samples…</b><span class="muted">Graphs populate automatically within a minute.</span></div>
          ) : (
            <TempLineChart
              series={series}
              from={data.from}
              to={data.to}
              unit={unit}
              clock24h={clock24h}
              showThresholds={showThresholds}
              height={460}
              tv
            />
          )}
        </div>
      );
    }
    const slice = deviceGroups.slice((pg - 1) * tvPerPage, pg * tvPerPage);
    return (
      <div class="temps-tv">
        <div class="temps-tv-head">
          <span class="temps-tv-title"><Icon name="thermometer" />Per-Device Temperatures — Last {data.hours}h (Page {pg + 1}/{tvPages})</span>
          <span class="muted num">{slice.map(g => g.name).join(' · ')}</span>
        </div>
        <div class={`temps-tv-grid n-${Math.min(4, slice.length)}`}>
          {slice.map(g => (
            <TempLineChart
              key={g.id}
              title={g.name}
              subtitle={`${g.series.length} sensor${g.series.length === 1 ? '' : 's'}`}
              series={g.series}
              from={tvDetail?.from ?? data.from}
              to={tvDetail?.to ?? data.to}
              unit={unit}
              clock24h={clock24h}
              showThresholds={showThresholds}
              height={220}
              tv
              showDeviceInLegend={false}
            />
          ))}
        </div>
      </div>
    );
  }

  // ---- Interactive Desktop & Mobile WebUI mode ----
  return (
    <div class="temps-view">
      {/* Top control bar */}
      <div class="temps-bar">
        <div class="seg" role="group" aria-label="Detail level">
          <button class={mode === 'simple' ? 'on' : ''} onClick={() => setMode('simple')}>Simple</button>
          <button class={mode === 'detail' ? 'on' : ''} onClick={() => setMode('detail')}>Detail</button>
        </div>

        <div class="seg" role="group" aria-label="Time window">
          {windowChoices.map(h => (
            <button key={h} class={hours === h ? 'on' : ''} onClick={() => setHours(h)}>{h}h</button>
          ))}
        </div>

        <div class="seg" role="group" aria-label="Layout">
          <button class={groupBy === 'device' ? 'on' : ''} onClick={() => setGroupBy('device')}>By device</button>
          <button class={groupBy === 'overlay' ? 'on' : ''} onClick={() => setGroupBy('overlay')}>Combined</button>
          <button class={groupBy === 'role' ? 'on' : ''} onClick={() => setGroupBy('role')}>By role</button>
        </div>

        <span class="spacer" />

        <label class="tc-chk"><input type="checkbox" checked={showThresholds} onChange={e => setShowThresholds((e.target as HTMLInputElement).checked)} />Thresholds</label>
        {mode === 'detail' && (
          <label class="tc-chk"><input type="checkbox" checked={includeHidden} onChange={e => setIncludeHidden((e.target as HTMLInputElement).checked)} />Hidden sensors</label>
        )}
        <a class="btn sm" href={`/api/temps/export?hours=${hours}&format=csv`}><Icon name="arrowdown" />CSV</a>
        {role === 'admin' && (
          <button class="btn sm primary" onClick={() => navigate('/admin/thermal')}><Icon name="settings" />Configure</button>
        )}
      </div>

      {/* Detail filters (role & device) */}
      {mode === 'detail' && (
        <div class="temps-filters">
          <div class="seg sm">
            {ROLES.map(r => (
              <button key={r.id} class={roleFilter === r.id ? 'on' : ''} onClick={() => setRoleFilter(r.id)}>{r.label}</button>
            ))}
          </div>
          <select class="input sm" style={{ width: 'auto', minWidth: '10rem' }} value={deviceFilter} onChange={e => setDeviceFilter((e.target as HTMLSelectElement).value)}>
            <option value="">All devices ({allDevices.length})</option>
            {allDevices.map(([id, nm]) => <option key={id} value={id}>{nm}</option>)}
          </select>
        </div>
      )}

      {/* KPI summary row */}
      <div class="temps-kpis">
        {stats.air && (
          <div class="tkpi" onClick={() => onOpenDevice(stats.air!.deviceId)}>
            <span class="th-k">Rack air</span>
            <b class="num">{temp(stats.air.current, unit)}{tempUnit(unit)}</b>
            <span class="muted num">min {temp(stats.air.min, unit)}° · max {temp(stats.air.max, unit)}° · avg {temp(stats.air.avg, unit)}°</span>
          </div>
        )}
        {stats.hottest && (
          <div class="tkpi" onClick={() => onOpenDevice(stats.hottest!.deviceId)}>
            <span class="th-k">Hottest now</span>
            <b class="num" style={{ color: 'var(--warn)' }}>{temp(stats.hottest.current, unit)}{tempUnit(unit)}</b>
            <span class="muted">{stats.hottest.deviceName} · {stats.hottest.label} (peak {temp(stats.hottest.max, unit)}°)</span>
          </div>
        )}
        {stats.peakDrive && (
          <div class="tkpi" onClick={() => onOpenDevice(stats.peakDrive!.deviceId)}>
            <span class="th-k">Warmest drive</span>
            <b class="num">{temp(stats.peakDrive.current, unit)}{tempUnit(unit)}</b>
            <span class="muted">{stats.peakDrive.deviceName} · {stats.peakDrive.label}</span>
          </div>
        )}
        <div class="tkpi">
          <span class="th-k">Temp logger</span>
          <b class="num">{data.series.length} / {data.allSensors.length}</b>
          <span class="muted num">{data.hours}h shown · {data.retentionHours}h logged · {data.sampleIntervalSec}s step</span>
        </div>
      </div>

      {series.length === 0 ? (
        <div class="empty" style={{ padding: '3rem 1rem' }}>
          <Icon name="thermometer" />
          <b>No temperature samples in this selection yet</b>
          <span class="muted">RackLume logs every sensor every {data.sampleIntervalSec}s — graphs appear as soon as samples arrive.</span>
        </div>
      ) : groupBy === 'overlay' ? (
        <TempLineChart
          title={`All ${mode === 'simple' ? 'key' : 'logged'} temperatures (${hours}h)`}
          subtitle="Click a sensor in the legend to hide it · double-click to solo"
          series={series}
          from={data.from}
          to={data.to}
          unit={unit}
          clock24h={clock24h}
          showThresholds={showThresholds}
          height={340}
        />
      ) : groupBy === 'role' ? (
        <div class="temps-grid">
          {roleGroups.map(g => (
            <TempLineChart
              key={g.id}
              title={g.title}
              subtitle={`${g.series.length} sensor${g.series.length === 1 ? '' : 's'} · ${hours}h`}
              series={g.series}
              from={data.from}
              to={data.to}
              unit={unit}
              clock24h={clock24h}
              showThresholds={showThresholds}
              height={240}
            />
          ))}
        </div>
      ) : (
        <>
          {!deviceFilter && (
            <TempLineChart
              title={`Rack temperature overview (${hours}h)`}
              subtitle="Combined trend · hover or scrub to inspect exact timestamps"
              series={series.slice(0, 14)}
              from={data.from}
              to={data.to}
              unit={unit}
              clock24h={clock24h}
              showThresholds={showThresholds}
              height={260}
            />
          )}
          <div class="temps-grid">
            {deviceGroups.map(g => (
              <TempLineChart
                key={g.id}
                title={g.name}
                subtitle={`${g.series.length} sensor${g.series.length === 1 ? '' : 's'} · ${hours}h`}
                series={g.series}
                from={data.from}
                to={data.to}
                unit={unit}
                clock24h={clock24h}
                showThresholds={showThresholds}
                height={220}
                onOpenDevice={onOpenDevice}
                showDeviceInLegend={false}
              />
            ))}
          </div>
        </>
      )}
    </div>
  );
}
