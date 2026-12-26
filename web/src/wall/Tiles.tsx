// SPDX-License-Identifier: MIT
// Wallboard tiles. One renderer per kind of equipment; every tile adapts to
// the space the layout gives it (units wide × units tall) and shows the most
// important information first: temperatures, then health, then capacity.
import type { CardDevice, Check, Guest, Sensor, Status } from '../types';
import type { Size } from '../layout';
import { Icon, kindIcon } from '../icons';
import { age, bits, coolerMode, duration, ms, onOff, pct, plural, temp, tempUnit, timeLeft, type Unit } from '../format';
import type { CardDevice as CD } from '../types';
import { Bays, Dots, FillChart, KV, Meter, Ports, Spark, T, Tag, TempBig, dotCounts } from './bits';

export type Shape = 'gateway' | 'switch' | 'ap' | 'ups' | 'env' | 'cooler' | 'checks' | 'monitor' | 'docker' | 'host' | 'storage' | 'plain';

export function shapeOf(d: CardDevice): Shape {
  if (d.cooler) return 'cooler';
  if (d.kind === 'service') return d.sources?.some(s => s.type === 'checkmk') ? 'monitor' : 'checks';
  if (d.network?.wan !== undefined && d.network.wan !== '') return 'gateway';
  if (d.kind === 'network' && d.icon === 'wifi') return 'ap';
  if (d.kind === 'network') return 'switch';
  if (d.ups) return 'ups';
  if (d.kind === 'environment') return 'env';
  const hasCompute = d.cpu !== undefined || (d.temps?.some(t => t.role === 'cpu') ?? false);
  if (!hasCompute && d.kind === 'storage') return 'storage';
  if (d.appDots && d.appDots.length > 0 && !d.guestDots) return 'docker';
  if (hasCompute || (d.disks?.length ?? 0) > 0) return 'host';
  return 'plain';
}

/** Preferred size in grid units (12 × 6 on a 16:9 TV). */
export function tileSize(d: CardDevice): Size {
  const s = shapeOf(d);
  const wide = d.wide ? 2 : 0;
  switch (s) {
    case 'host': case 'docker': return { w: 4 + wide, h: 3 };
    case 'storage': return { w: 3 + wide, h: 2 };
    case 'gateway': return { w: 4 + wide, h: 2 };
    case 'switch': return { w: 4 + wide, h: (d.network?.ports?.length ?? 0) > 10 ? 2 : 1 };
    case 'ap': return { w: 2 + wide, h: 1 };
    case 'ups': case 'env': return { w: 2 + wide, h: 2 };
    case 'checks': return { w: 4 + wide, h: (d.checks?.length ?? 0) > 14 ? 3 : 2 };
    case 'monitor': return { w: 4 + wide, h: (d.checks?.length ?? 0) > 0 ? 2 : 1 };
    default: return { w: 3 + wide, h: 2 };
  }
}

interface TileProps { d: CardDevice; unit: Unit; focused: boolean; onOpen: () => void; tileRef?: (el: HTMLElement | null) => void; w?: number; h?: number; style?: Record<string, string | number> }

export function Tile(p: TileProps) {
  const { d } = p;
  const s = shapeOf(d);
  const h = p.h ?? 9, w = p.w ?? 12;
  const body = (() => {
    switch (s) {
      case 'host': case 'docker': return <HostBody d={d} unit={p.unit} w={w} h={h} />;
      case 'storage': return <StorageBody d={d} h={h} />;
      case 'gateway': return <GatewayBody d={d} unit={p.unit} w={w} h={h} />;
      case 'switch': return <SwitchBody d={d} unit={p.unit} h={h} />;
      case 'ap': return <APBody d={d} unit={p.unit} />;
      case 'ups': return <UPSBody d={d} unit={p.unit} h={h} />;
      case 'cooler': return <CoolerBody d={d} unit={p.unit} />;
      case 'env': return <EnvBody d={d} unit={p.unit} />;
      case 'checks': return <ChecksBody d={d} w={w} h={h} />;
      case 'monitor': return <MonitorBody d={d} h={h} />;
      default: return <PlainBody d={d} unit={p.unit} />;
    }
  })();
  const reason = d.reasons?.[0];
  const showReason = reason && d.status !== 'ok' && s !== 'monitor' && s !== 'checks';
  return (
    <button ref={p.tileRef} class={`tile sh-${s} s-${d.status} ${p.focused ? 'focused' : ''} h${Math.min(h, 4)}`} style={p.style}
      onClick={p.onOpen} tabIndex={p.focused ? 0 : -1}
      aria-label={`${d.name}, ${d.status}${reason ? ', ' + reason.text : ''}. Press OK for details.`}>
      <header class="tile-head">
        <Icon name={kindIcon(d.kind, d.icon)} class="tile-icon" />
        <span class="tile-name">{d.name}</span>
        {h > 1 && d.subtitle && <span class="tile-sub">{d.subtitle}</span>}
        {d.demo && <span class="demo-badge">DEMO</span>}
        <Tag status={d.status} short={(p.w ?? 12) <= 2} />
      </header>
      <div class="tile-body">{body}</div>
      {(showReason || h > 1) && (
        <footer class="tile-foot">
          {showReason
            ? <span class={`reason ${reason!.severity}`}>{reason!.text}{(d.reasons?.length ?? 0) > 1 ? <em> +{d.reasons!.length - 1} more</em> : null}</span>
            : <span class="foot-facts">{footFacts(d)}</span>}
          <span class="age">{d.status === 'stale' || d.status === 'offline' ? `last data ${age(d.lastSeen)}` : ''}</span>
        </footer>
      )}
    </button>
  );
}

function footFacts(d: CardDevice): string {
  const out: string[] = [];
  if (d.uptimeSec) out.push(`up ${duration(d.uptimeSec)}`);
  if (d.powerW !== undefined) out.push(`${Math.round(d.powerW)} W`);
  if (d.fanSummary && d.fanSummary.count) out.push(d.fanSummary.bad ? `${d.fanSummary.bad} fan${d.fanSummary.bad > 1 ? 's' : ''} silent` : `${d.fanSummary.count} fans${d.fanSummary.min !== undefined ? ` ≥${Math.round(d.fanSummary.min)}${d.fanSummary.unit === '%' ? '%' : ' rpm'}` : ''}`);
  if (d.moreVolumes) out.push(`+${d.moreVolumes} volumes`);
  return out.join('  ·  ');
}

/* ---------------- Hosts (servers, NAS, Docker hosts) ---------------- */

function cpuTemps(d: CardDevice): Sensor[] {
  const t = (d.temps ?? []).filter(s => s.valid && s.value !== undefined);
  const primary = t.find(s => s.id === d.primarySensor);
  const cpus = t.filter(s => s.role === 'cpu');
  const list = primary ? [primary, ...cpus.filter(s => s.id !== primary.id && !(primary.group && s.group === primary.group))] : cpus;
  return list.slice(0, 3);
}

function otherTemps(d: CardDevice, exclude: Set<string>): Sensor[] {
  const rank: Record<string, number> = { inlet: 0, ambient: 1, gpu: 2, exhaust: 3, board: 4, chassis: 5, network: 6, other: 7 };
  return (d.temps ?? []).filter(s => s.valid && s.value !== undefined && !exclude.has(s.id) && s.role !== 'cpu' && s.role !== 'disk')
    .sort((a, b) => (rank[a.role] ?? 9) - (rank[b.role] ?? 9) || (b.value ?? 0) - (a.value ?? 0));
}

function diskTempsFromSensors(d: CardDevice) {
  return (d.temps ?? []).filter(s => s.role === 'disk' && s.valid && s.value !== undefined);
}

function HostBody({ d, unit, w, h }: { d: CardDevice; unit: Unit; w: number; h: number }) {
  const cpus = cpuTemps(d);
  const main = cpus[0];
  const others = otherTemps(d, new Set(cpus.map(c => c.id)));
  const disks = (d.disks ?? []).filter(x => x.temperature !== undefined || x.status !== 'ok');
  const sensorDisks = disks.length ? [] : diskTempsFromSensors(d);
  const hottestDisk = disks.reduce<number | undefined>((m, x) => x.temperature !== undefined && (m === undefined || x.temperature > m) ? x.temperature : m, undefined)
    ?? sensorDisks.reduce<number | undefined>((m, x) => m === undefined || x.value! > m ? x.value : m, undefined);
  const side = [
    ...cpus.slice(1).map(s => ({ k: s.label, v: s.value, role: s.role, warn: s.warn, crit: s.crit })),
    ...(hottestDisk !== undefined ? [{ k: `Drives${disks.length + sensorDisks.length > 1 ? ` (${disks.length || sensorDisks.length})` : ''}`, v: hottestDisk, role: 'disk', warn: undefined, crit: undefined, max: true }] : []),
    ...others.slice(0, 3).map(s => ({ k: s.label, v: s.value, role: s.role, warn: s.warn, crit: s.crit })),
  ].slice(0, h >= 3 ? 4 : 3);
  const vols = (d.volumes ?? []).filter(v => v.usage?.percent !== undefined || v.status !== 'ok');
  const g = dotCounts(d.guestDots), a = dotCounts(d.appDots);
  const attention = (d.guestList ?? []).filter(x => x.status === 'unhealthy' || x.status === 'attention');
  const showBays = h >= 3 && disks.some(x => x.temperature !== undefined);
  const volRows = h >= 3 ? (showBays ? 2 : 3) : 1;
  const hasTherm = !!main || hottestDisk !== undefined || side.length > 0;
  const odd = (d.guestList ?? []).filter(x => x.status !== 'running');
  const docker = !!d.appDots && !d.guestDots;
  const updates = d.facts?.find(f => f.label === 'Updates')?.value;
  const listRows = docker ? h * 2 : h >= 4 ? 3 : 0;
  return (
    <>
      {hasTherm && (
        <div class="therm">
          {main
            ? <TempBig value={main.value} label={main.label === 'CPU' || !main.label ? 'CPU' : main.label} role={main.role} warn={main.warn} crit={main.crit} unit={unit} size={h >= 3 && w >= 4 ? 'xl' : 'lg'} spark={h >= 3 ? d.spark?.temp : undefined} />
            : hottestDisk !== undefined
              ? <TempBig value={hottestDisk} label="Hottest drive" role="disk" unit={unit} size="lg" spark={h >= 3 ? d.spark?.disk : undefined} />
              : null}
          {side.length > 0 && (
            <div class="therm-side">
              {side.map(x => (
                <div class="ts-row" key={x.k}><span>{x.k}{(x as any).max ? <em> max</em> : null}</span><T v={x.v} role={x.role} warn={x.warn} crit={x.crit} unit={unit} /></div>
              ))}
            </div>
          )}
        </div>
      )}
      {docker && d.appDots && (
        <div class="dock">
          <div class="dock-big"><b class="num">{a.r + a.u}<small>/{d.appDots.length}</small></b><span>containers running</span></div>
          <div class="dock-stats">
            {a.u > 0 && <span class="st-critical"><Icon name="warning" />{a.u} unhealthy</span>}
            {a.s > 0 && <span class="muted">{a.s} stopped</span>}
            {a.p > 0 && <span class="st-warning">{a.p} paused</span>}
            {!a.u && !a.s && !a.p && <span class="st-ok"><Icon name="ok" />all healthy</span>}
            {updates && updates !== 'up to date' && <span class="muted">OS: {updates}</span>}
          </div>
        </div>
      )}
      {docker && d.appDots && <Dots code={d.appDots} label="Containers" />}
      {showBays && <Bays disks={d.disks!} unit={unit} max={w >= 5 ? 16 : 12} labels={false} />}
      <div class={`meters ${w >= 5 || (docker && w >= 4) ? 'two' : ''}`}>
        {d.cpu !== undefined && <Meter label="CPU" p={d.cpu} />}
        {d.memory && <Meter label="RAM" p={d.memory.percent} warn={90} crit={97} />}
        {vols.slice(0, docker ? 2 : volRows).map(v => (
          <Meter key={v.id} label={v.name} p={v.usage?.percent} warn={85} crit={95}
            value={v.health && v.health !== 'ONLINE' && v.status !== 'ok' ? v.health : pct(v.usage?.percent)} />
        ))}
      </div>
      {listRows > 0 && odd.length > 0 && (
        <div class="odd" style={{ gridTemplateColumns: w >= 5 ? '1fr 1fr' : '1fr' }}>
          {odd.slice(0, listRows * (w >= 5 ? 2 : 1)).map(x => (
            <div key={x.id} class={`odd-row g-${x.status}`}><i class="g-led" /><span class="odd-n">{x.name}</span><span class="odd-d">{x.detail ?? x.status}</span></div>
          ))}
          {odd.length > listRows * (w >= 5 ? 2 : 1) && <div class="odd-more muted">+{odd.length - listRows * (w >= 5 ? 2 : 1)} more · OK for details</div>}
        </div>
      )}
      <FillChart title="30 min" series={hostSeries(d, unit)} />
      {h >= 2 && !docker && (d.guestDots || d.appDots) && (
        <div class="fleet">
          {d.guestDots && <div class="fleet-row"><span class="fleet-k">VMs · CTs</span><b class="num">{g.r}<small>/{d.guestDots.length}</small></b><Dots code={d.guestDots} label="Guests" /></div>}
          {d.appDots && <div class="fleet-row"><span class="fleet-k">Containers</span><b class="num">{a.r + a.u}<small>/{d.appDots.length}</small></b><Dots code={d.appDots} label="Containers" /></div>}
          {attention.length > 0 && h >= 3 && listRows === 0 && (h >= 4 || !showBays) && <div class="fleet-alert">{attention.slice(0, 3).map(x => <span key={x.id}><Icon name="warning" />{x.name}</span>)}{attention.length > 3 && <span>+{attention.length - 3}</span>}</div>}
        </div>
      )}
    </>
  );
}

function hostSeries(d: CD, unit: Unit) {
  const t = (v: number) => `${temp(v, unit)}°`;
  return [
    { label: 'CPU temp', data: d.spark?.temp, color: 'var(--warn)', fmt: t, span: 20 },
    { label: 'Drives', data: d.spark?.disk, color: 'var(--accent-2)', fmt: t, span: 20 },
    { label: 'CPU', data: d.spark?.cpu, color: 'var(--accent)', fmt: (v: number) => pct(v), lo: 0, hi: 100 },
  ];
}

function StorageBody({ d, h }: { d: CardDevice; h: number }) {
  const vols = d.volumes ?? [];
  return (
    <div class="meters">
      {vols.slice(0, h >= 3 ? 6 : 3).map(v => (
        <Meter key={v.id} label={v.name} p={v.usage?.percent} warn={85} crit={95} value={v.health && v.status !== 'ok' ? v.health : pct(v.usage?.percent)} />
      ))}
      {vols.length === 0 && <span class="muted">No volumes reported</span>}
    </div>
  );
}

/* ---------------- Network ---------------- */

function GatewayBody({ d, unit, w, h }: { d: CardDevice; unit: Unit; w: number; h: number }) {
  const n = d.network!;
  const up = n.wan === 'up';
  const t = (d.temps ?? []).filter(s => s.valid && s.value !== undefined).sort((a, b) => (b.value ?? 0) - (a.value ?? 0))[0];
  return (
    <>
      <div class="wan">
        <div class={`wan-state ${up ? 'up' : 'down'}`}>
          <Icon name="globe" />
          <div><b>{up ? 'Internet up' : 'Internet down'}</b><span>{[n.isp, n.wanIp].filter(Boolean).join(' · ')}</span></div>
        </div>
        <div class="wan-num">
          <span class="lbl">Latency</span>
          <b class="num">{n.latencyMs !== undefined ? Math.round(n.latencyMs) : '—'}<small>ms</small></b>
          {h >= 2 && <Spark data={d.spark?.latency} color="var(--accent)" />}
        </div>
        {w >= 4 && (
          <div class="wan-num">
            <span class="lbl">Traffic</span>
            <b class="num tp"><span><Icon name="arrowdown" />{bits(n.inBps)}</span><span><Icon name="arrowup" />{bits(n.outBps)}</span></b>
            {h >= 2 && <Spark data={d.spark?.net} color="var(--accent-2)" />}
          </div>
        )}
      </div>
      {h >= 3 && <FillChart title="30 min" series={[
        { label: 'Latency', data: d.spark?.latency, color: 'var(--accent)', fmt: v => ms(v), lo: 0, span: 100 },
        { label: 'Traffic', data: d.spark?.net, color: 'var(--accent-2)', fmt: v => bits(v), lo: 0 },
      ]} />}
      <div class="facts-row">
        {n.clients !== undefined && <KV k="Clients">{n.clients}</KV>}
        {t && <KV k={t.label === 'Local' ? 'Temp' : t.label}><T v={t.value} role={t.role === 'other' ? 'board' : t.role} warn={t.warn} crit={t.crit} unit={unit} /></KV>}
        {d.cpu !== undefined && <KV k="CPU">{pct(d.cpu)}</KV>}
        {d.memory?.percent !== undefined && <KV k="RAM">{pct(d.memory.percent)}</KV>}
      </div>
    </>
  );
}

function SwitchBody({ d, unit, h }: { d: CardDevice; unit: Unit; h: number }) {
  const n = d.network;
  const t = (d.temps ?? []).find(s => s.valid && s.value !== undefined);
  return (
    <>
      {n?.ports?.length ? <Ports ports={n.ports} /> : null}
      {h >= 2 && <FillChart series={[{ label: 'Uplink traffic', data: d.spark?.net, color: 'var(--accent-2)', fmt: v => bits(v), lo: 0 }]} />}
      <div class="facts-row">
        {n && <KV k="Ports">{n.portsUp}/{n.portsTotal}</KV>}
        {n?.poeW !== undefined && n.poeW > 0 && <KV k="PoE">{Math.round(n.poeW)} W</KV>}
        {n?.clients !== undefined && <KV k="Clients">{n.clients}</KV>}
        {t && <KV k="Temp"><T v={t.value} role={t.role} warn={t.warn} crit={t.crit} unit={unit} /></KV>}
        {h >= 2 && n && (n.inBps !== undefined || n.outBps !== undefined) && <KV k="Uplink">{bits(n.inBps)} ↓ {bits(n.outBps)} ↑</KV>}
      </div>
    </>
  );
}

function APBody({ d, unit }: { d: CardDevice; unit: Unit }) {
  const n = d.network;
  const t = (d.temps ?? []).find(s => s.valid && s.value !== undefined);
  if (d.status === 'offline') return <div class="ap off">Last seen {age(d.lastSeen)}</div>;
  return (
    <div class="ap">
      <span class="ap-big num">{n?.clients ?? '—'}<small>clients</small></span>
      {t && <T v={t.value} role={t.role} unit={unit} />}
    </div>
  );
}

/* ---------------- Power & environment ---------------- */

function UPSBody({ d, unit, h }: { d: CardDevice; unit: Unit; h: number }) {
  const u = d.ups!;
  const t = (d.temps ?? []).find(s => s.valid && s.value !== undefined);
  const lvl: Status = u.lowBattery ? 'critical' : u.onBattery ? 'warning' : 'ok';
  return (
    <>
      <div class="ups-top">
        <div class={`ups-batt ${lvl}`}>
          <i style={{ height: `${Math.max(3, Math.min(100, u.charge ?? 0))}%` }} />
        </div>
        <div class="ups-main">
          <b class="num">{u.charge !== undefined ? Math.round(u.charge) : '—'}<small>%</small></b>
          <span class={u.onBattery ? 'st-warning' : 'muted'}>{u.onBattery ? 'On battery' : u.statusText}</span>
        </div>
      </div>
      <div class="facts-col">
        <KV k="Runtime">{u.runtimeSec !== undefined ? duration(u.runtimeSec) : '—'}</KV>
        {u.loadPercent !== undefined && <KV k="Load">{pct(u.loadPercent)}{d.powerW !== undefined ? ` · ${Math.round(d.powerW)} W` : ''}</KV>}
        {h >= 2 && u.inputV !== undefined && <KV k="Input">{Math.round(u.inputV)} V</KV>}
        {h >= 2 && t && <KV k="Temp"><T v={t.value} role="ups" unit={unit} /></KV>}
      </div>
      {h >= 3 && <FillChart series={[{ label: 'Load', data: d.spark?.load, color: 'var(--warn)', fmt: v => pct(v), lo: 0, hi: 100 }]} />}
    </>
  );
}

function EnvBody({ d, unit }: { d: CardDevice; unit: Unit }) {
  const temps = (d.temps ?? []).filter(s => s.valid && s.value !== undefined);
  const main = temps[0];
  return (
    <div class="env">
      {main ? <TempBig value={main.value} label={main.label} role={main.role} warn={main.warn} crit={main.crit} unit={unit} size="lg" spark={d.spark?.ambient ?? d.spark?.temp} /> : <span class="muted">No reading</span>}
      <div class="facts-col">
        {d.humidity !== undefined && <KV k="Humidity">{Math.round(d.humidity)}%</KV>}
        {temps.slice(1, 3).map(s => <KV key={s.id} k={s.label}><T v={s.value} role={s.role} unit={unit} /></KV>)}
      </div>
    </div>
  );
}

function CoolerBody({ d, unit }: { d: CardDevice; unit: Unit }) {
  const c = d.cooler!;
  const run = timeLeft(c.runUntil), min = timeLeft(c.minOnUntil), paused = timeLeft(c.autoPausedUntil);
  return (
    <div class="cooler">
      <div class={`cooler-state ${c.on === true ? 'on' : c.on === false ? 'off' : 'unknown'}`}>
        <Icon name="cooler" />
        <div><b>{onOff(c.on)}</b><span>{coolerMode(c.mode)}</span></div>
      </div>
      <div class="facts-col">
        {c.powerW !== undefined && <KV k="Draw">{Math.round(c.powerW)} W</KV>}
        {run ? <KV k="Turns off in">{run}</KV> : min ? <KV k="Stays on">{min}</KV> : paused ? <KV k="Auto in">{paused}</KV>
          : c.temperatureC !== undefined && !c.temperatureOld ? <KV k="Rack air">{temp(c.temperatureC, unit)}°</KV> : null}
      </div>
    </div>
  );
}

/* ---------------- Services & monitoring ---------------- */

const rank: Record<string, number> = { critical: 0, offline: 1, warning: 2, stale: 3, unknown: 4, ok: 5 };

function ChecksBody({ d, w, h }: { d: CardDevice; w: number; h: number }) {
  const checks = [...(d.checks ?? [])].sort((a, b) => (rank[a.status] ?? 9) - (rank[b.status] ?? 9));
  const bad = checks.filter(c => c.status !== 'ok').length;
  const cols = w >= 6 ? 3 : w >= 4 ? 2 : 1;
  const max = cols * (h >= 3 ? 9 : h >= 2 ? 5 : 2);
  return (
    <>
      <div class="checks-sum"><b class="num">{checks.length - bad}<small>/{checks.length}</small></b><span>{bad ? `${plural(bad, 'service')} need attention` : 'all services responding'}</span></div>
      <div class="checks" style={{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` }}>
        {checks.slice(0, max).map(c => <CheckChip key={c.id} c={c} />)}
      </div>
      {checks.length > max && <div class="muted more">+{checks.length - max} more · OK for all</div>}
    </>
  );
}

function CheckChip({ c }: { c: Check }) {
  const extra = c.status !== 'ok' ? (c.text ?? '') : c.certDays !== undefined && c.certDays < 21 ? `cert ${Math.floor(c.certDays)}d` : ms(c.latencyMs);
  return (
    <div class={`chk ${c.status}`} title={`${c.group ? c.group + ' / ' : ''}${c.name}: ${c.text ?? c.status}`}>
      <i class="chk-led" /><span class="chk-name">{c.name}</span><span class="chk-x num">{extra}</span>
    </div>
  );
}

function MonitorBody({ d, h }: { d: CardDevice; h: number }) {
  const checks = [...(d.checks ?? [])].sort((a, b) => (rank[a.status] ?? 9) - (rank[b.status] ?? 9));
  const facts = d.facts ?? [];
  if (!checks.length) return <div class="mon-ok"><Icon name="ok" /><span>All Checkmk checks OK</span><small>{facts.map(f => `${f.value} ${f.label.toLowerCase()}`).join(' · ')}</small></div>;
  return (
    <div class="mon">
      {checks.slice(0, h >= 3 ? 8 : h >= 2 ? 4 : 1).map(c => (
        <div key={c.id} class={`mon-row ${c.status}`}>
          <Tag status={c.status} short />
          <span class="mon-host">{c.group}</span>
          <span class="mon-svc">{c.name}</span>
          <span class="mon-text">{c.text}</span>
        </div>
      ))}
      {checks.length > (h >= 3 ? 8 : 4) && <div class="muted more">+{checks.length - (h >= 3 ? 8 : 4)} more</div>}
    </div>
  );
}

function PlainBody({ d, unit }: { d: CardDevice; unit: Unit }) {
  const t = (d.temps ?? []).filter(s => s.valid && s.value !== undefined).slice(0, 3);
  return (
    <div class="facts-col">
      {t.map(s => <KV key={s.id} k={s.label}><T v={s.value} role={s.role} warn={s.warn} crit={s.crit} unit={unit} /></KV>)}
      {(d.facts ?? []).slice(0, 4).map(f => <KV key={f.label} k={f.label}>{f.value}</KV>)}
    </div>
  );
}

export function guestLine(g: Guest) {
  return `${g.name}${g.cpu !== undefined ? ` · ${pct(g.cpu)} CPU` : ''}`;
}

export { temp, tempUnit };
