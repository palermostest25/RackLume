// SPDX-License-Identifier: MIT
import type { CardDevice, Sensor, Status } from '../types';
import { Icon, StatusIcon, kindIcon } from '../icons';
import { age, barLevel, bits, duration, pct, statusLabel, temp, tempUnit } from '../format';

export function Pill({ status }: { status: Status }) {
  return <span class={`pill ${status}`}><StatusIcon status={status} />{statusLabel[status]}</span>;
}

export function Bar({ label, p, value, warn, crit }: { label: string; p?: number; value?: string; warn?: number; crit?: number }) {
  const lvl = barLevel(p, warn, crit);
  return (
    <div class="m">
      <span class="m-label">{label}</span>
      <span class={`bar ${lvl}`} role="meter" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={p === undefined ? undefined : Math.round(p)}>
        <i style={{ width: `${Math.max(0, Math.min(100, p ?? 0))}%` }} />
      </span>
      <span class="m-val num">{value ?? pct(p)}</span>
    </div>
  );
}

function BigTemp({ s, unit, small }: { s?: Sensor; unit: 'C' | 'F'; small?: boolean }) {
  if (!s) return null;
  const valid = s.valid && s.value !== undefined;
  return (
    <div class="big">
      <span class="big-label">{s.label}</span>
      {valid
        ? <span class={`big-value num ${small ? 'small' : ''} ${s.status && s.status !== 'ok' ? 'st-' + s.status : ''}`}>{temp(s.value, unit)}<span class="unit">{tempUnit(unit)}</span></span>
        : <span class="big-value na">unavailable</span>}
    </div>
  );
}

/** Pick headline sensors: the primary, plus a second socket / GPU when it
 *  adds information. Never lists every core. */
function headline(d: CardDevice): Sensor[] {
  const temps = (d.temps ?? []).filter(t => !t.hidden);
  const primary = temps.find(t => t.id === d.primary);
  if (!primary) return [];
  const out = [primary];
  if (primary.role === 'cpu') {
    const other = temps.find(t => t.role === 'cpu' && t.id !== primary.id && t.group !== primary.group);
    if (other) out.push(other);
  }
  const gpu = temps.find(t => t.role === 'gpu' && t.id !== primary.id);
  if (gpu && out.length < 2) out.push(gpu);
  return out;
}

export function Card({ d, unit, focused, onOpen, cardRef }: { d: CardDevice; unit: 'C' | 'F'; focused: boolean; onOpen: () => void; cardRef?: (el: HTMLElement | null) => void }) {
  const heads = headline(d);
  const reason = d.reasons?.[0];
  const show = (m: string) => !d.metrics || d.metrics.length === 0 || d.metrics.includes(m);
  return (
    <button ref={cardRef} class={`card s-${d.status} ${focused ? 'focused' : ''}`} style={d.wide ? { gridColumn: 'span 2' } : undefined}
      onClick={onOpen} aria-label={`${d.name}, ${statusLabel[d.status]}. Press OK for details.`} tabIndex={focused ? 0 : -1}>
      <div class="card-head">
        <Icon name={kindIcon(d.kind, d.icon)} class="card-icon" />
        <div class="card-title">
          <div class="card-name">{d.name}</div>
          <div class="card-sub">{[d.subtitle, d.location].filter(Boolean).join(' · ')}</div>
        </div>
        {d.demo && <span class="demo-badge">DEMO</span>}
        <Pill status={d.status} />
      </div>

      {d.kind === 'ups' && d.ups ? <UPSBody d={d} unit={unit} />
        : d.kind === 'environment' ? <EnvBody d={d} unit={unit} />
        : d.kind === 'network' ? <NetBody d={d} unit={unit} heads={heads} />
        : (
          <>
            {heads.length > 0 && (
              <div class="big-row">{heads.map((s, i) => <BigTemp key={s.id} s={s} unit={unit} small={i > 0} />)}</div>
            )}
            <div class="metrics">
              {show('cpu') && d.cpu !== undefined && <Bar label="CPU" p={d.cpu} />}
              {show('memory') && d.memory && <Bar label="RAM" p={d.memory.percent} warn={90} crit={97} />}
              {show('gpu') && (d.gpus ?? []).slice(0, d.wide ? 2 : 1).map(g => (
                <Bar key={g.id} label={g.name.replace(/^(NVIDIA |AMD |Intel )/, '')} p={g.utilization}
                  value={g.utilization !== undefined ? pct(g.utilization) : g.temperature !== undefined ? `${temp(g.temperature, unit)}°` : '—'} />
              ))}
              {show('storage') && (d.volumes ?? []).map(v => (
                <Bar key={v.id} label={v.name} p={v.usage?.percent} warn={90} crit={97} value={v.status === 'critical' || v.status === 'warning' ? (v.health && v.health !== 'ONLINE' ? v.health : pct(v.usage?.percent)) : pct(v.usage?.percent)} />
              ))}
              {show('disks') && d.disks && d.disks.problems > 0 && (
                <div class="kv"><span class="st-warning">Disks</span><b class="st-warning">{d.disks.problems} of {d.disks.count} need attention</b></div>
              )}
              {show('fans') && d.fans && d.fans.bad > 0 && <div class="kv"><span>Fans</span><b class="st-warning">{d.fans.bad} not reporting</b></div>}
              {show('power') && d.powerW !== undefined && d.kind !== 'server' && <div class="kv"><span>Power</span><b class="num">{Math.round(d.powerW)} W</b></div>}
            </div>
          </>
        )}

      <div class="card-foot">
        {reason && d.status !== 'ok'
          ? <span class={`reason ${reason.severity}`}>{reason.text}</span>
          : <span class="reason">{d.moreVolumes ? `+${d.moreVolumes} more volumes · ` : ''}{d.guests ? `${d.guests.running}/${d.guests.total} guests` : d.uptimeSec ? `Up ${duration(d.uptimeSec)}` : ''}</span>}
        <span class="age">{d.status === 'stale' || d.status === 'offline' ? `Last data ${age(d.lastSeen)}` : age(d.lastSeen)}</span>
      </div>
    </button>
  );
}

function UPSBody({ d, unit }: { d: CardDevice; unit: 'C' | 'F' }) {
  const u = d.ups!;
  return (
    <>
      <div class="big-row">
        <div class="big"><span class="big-label">Status</span><span class={`big-value small ${u.onBattery ? 'st-warning' : ''}`}>{u.statusText}</span></div>
        {u.charge !== undefined && <div class="big"><span class="big-label">Charge</span><span class="big-value small num">{Math.round(u.charge)}<span class="unit">%</span></span></div>}
      </div>
      <div class="metrics">
        <Bar label="Battery" p={u.charge} value={pct(u.charge)} warn={101} crit={101} />
        {u.loadPercent !== undefined && <Bar label="Load" p={u.loadPercent} warn={80} crit={95} />}
        <div class="kv"><span>Runtime</span><b class="num">{u.runtimeSec !== undefined ? duration(u.runtimeSec) : 'not reported'}</b></div>
        {u.inputV !== undefined && <div class="kv"><span>Input</span><b class="num">{Math.round(u.inputV)} V</b></div>}
        {(d.temps ?? []).filter(t => !t.hidden).slice(0, 1).map(t => <div class="kv" key={t.id}><span>{t.label} temp</span><b class="num">{temp(t.value, unit)}{tempUnit(unit)}</b></div>)}
      </div>
    </>
  );
}

function EnvBody({ d, unit }: { d: CardDevice; unit: 'C' | 'F' }) {
  const temps = (d.temps ?? []).filter(t => !t.hidden);
  return (
    <>
      <div class="big-row">
        {temps.slice(0, 2).map((t, i) => <BigTemp key={t.id} s={t} unit={unit} small={i > 0} />)}
        {d.humidity !== undefined && <div class="big"><span class="big-label">Humidity</span><span class="big-value small num">{Math.round(d.humidity)}<span class="unit">%</span></span></div>}
      </div>
      {temps.length === 0 && d.humidity === undefined && <div class="big-value na">no readings</div>}
    </>
  );
}

function NetBody({ d, unit, heads }: { d: CardDevice; unit: 'C' | 'F'; heads: Sensor[] }) {
  const n = d.network;
  return (
    <>
      {heads.length > 0 && <div class="big-row">{heads.slice(0, 1).map(s => <BigTemp key={s.id} s={s} unit={unit} />)}</div>}
      <div class="metrics">
        {n && <div class="kv"><span>Ports up</span><b class="num">{n.portsUp}/{n.portsTotal}</b></div>}
        {n?.uplink && <div class="kv"><span>Uplink</span><b class="num">{n.uplink}</b></div>}
        {n && (n.inBps !== undefined || n.outBps !== undefined) && <div class="kv"><span>{n.uplink ? 'Uplink' : 'Total'} in / out</span><b class="num">{bits(n.inBps)} / {bits(n.outBps)}</b></div>}
        {d.uptimeSec ? <div class="kv"><span>Uptime</span><b class="num">{duration(d.uptimeSec)}</b></div> : null}
        {!n && d.memory && <Bar label="RAM" p={d.memory.percent} />}
        {!n && d.cpu !== undefined && <Bar label="CPU" p={d.cpu} />}
      </div>
    </>
  );
}
