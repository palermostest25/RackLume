// SPDX-License-Identifier: MIT
// Full-screen device detail. Opens with OK on a tile; Back closes it; the
// D-pad scrolls. Everything the device reports is here.
import { useEffect, useRef, useState } from 'preact/hooks';
import { api } from '../api';
import type { Check, Cooler, Device, Guest, Sensor, TempSeriesOut } from '../types';
import { Icon, kindIcon } from '../icons';
import { age, autoLine, bits, bytes, clock, coolerMode, duration, onOff, timeLeft, wh, ms, pct, temp, tempDefaults, tempUnit, type Unit } from '../format';
import { Bays, Meter, Ports, Scale, Spark, T, Tag } from './bits';
import { TempLineChart } from './TempsView';

interface Point { t: number; temp?: number; cpu?: number; mem?: number; powerW?: number; netBps?: number; latencyMs?: number; load?: number; ambient?: number; disk?: number }
interface DetailResp {
  device: Device;
  history: Point[];
  tempSeries?: TempSeriesOut[];
  hours?: number;
  retentionHours?: number;
  sources: { integration: string; type: string; detail?: string; lastSeen: string }[];
  link?: string;
  canControl?: boolean;
}

function Trend({ pts, label, fmt, color }: { pts: (number | undefined)[]; label: string; fmt: (v: number) => string; color: string }) {
  const vals = pts.filter((v): v is number => v !== undefined);
  if (vals.length < 3) return null;
  const min = Math.min(...vals), max = Math.max(...vals);
  return (
    <div class="trend">
      <div class="trend-head"><span>{label}</span><b class="num">{fmt(vals[vals.length - 1])}</b><span class="muted num">{fmt(min)} – {fmt(max)}</span></div>
      <Spark data={vals} color={color} />
    </div>
  );
}

function SensorList({ list, unit, showAll }: { list: Sensor[]; unit: Unit; showAll: boolean }) {
  const rows = list.filter(s => showAll || !s.hidden);
  return (
    <div class="slist">
      {rows.map(s => {
        const isT = s.unit === 'C';
        const [dw, dc] = tempDefaults(s.role);
        return (
          <div key={s.id} class={`srow ${s.hidden ? 'dim' : ''}`}>
            <span class="srow-k">{s.label}</span>
            {isT && s.valid && s.value !== undefined ? <Scale value={s.value} warn={s.warn ?? dw} crit={s.crit ?? dc} /> : <span />}
            <span class="srow-v num">
              {!s.valid || s.value === undefined ? <span class="muted">n/a</span>
                : isT ? <T v={s.value} role={s.role} warn={s.warn} crit={s.crit} unit={unit} />
                  : `${Math.round(s.value * 10) / 10} ${s.unit === 'RPM' ? 'rpm' : s.unit}`}
            </span>
          </div>
        );
      })}
    </div>
  );
}

function GuestTable({ list }: { list: Guest[] }) {
  return (
    <div class="gtable">
      {list.map(g => (
        <div key={g.id} class={`grow g-${g.status}`}>
          <i class="g-led" />
          <span class="g-type">{g.type === 'docker' || g.type === 'app' ? 'app' : g.type}</span>
          <span class="g-name">{g.name}</span>
          {g.status !== 'running' || g.detail
            ? <span class="g-why" title={g.detail || g.status}>{g.detail || g.status}</span>
            : <>
              <span class="g-v num">{g.cpu !== undefined ? pct(g.cpu) : ''}</span>
              <span class="g-v num">{g.memUsed ? bytes(g.memUsed) : ''}</span>
            </>}
        </div>
      ))}
    </div>
  );
}

function CheckTable({ list }: { list: Check[] }) {
  const groups = new Map<string, Check[]>();
  for (const c of list) {
    const g = c.group || 'Checks';
    groups.set(g, [...(groups.get(g) ?? []), c]);
  }
  return (
    <>
      {[...groups.entries()].map(([g, cs]) => (
        <div key={g} class="cgroup">
          <div class="cgroup-h">{g}</div>
          {cs.map(c => (
            <div key={c.id} class={`crow ${c.status}`}>
              <Tag status={c.status} short />
              <span class="crow-n">{c.name}</span>
              <span class="crow-t">{c.text}</span>
              <span class="num muted">{c.latencyMs !== undefined ? ms(c.latencyMs) : ''}{c.certDays !== undefined ? ` · cert ${Math.floor(c.certDays)}d` : ''}</span>
            </div>
          ))}
        </div>
      ))}
    </>
  );
}

const COMMANDS = [['on', 'On'], ['off', 'Off'], ['auto', 'Automatic']] as const;

function CoolerPanel({ id, c, unit, canControl, onChange }: { id: string; c: Cooler; unit: Unit; canControl: boolean; onChange: (c: Cooler) => void }) {
  const [busy, setBusy] = useState('');
  const [err, setErr] = useState('');
  const [edit, setEdit] = useState<{ on: number; off: number; hours: number; auto: boolean } | null>(null);
  const url = `/api/devices/${encodeURIComponent(id)}/cooler`;
  const act = async (key: string, f: () => Promise<{ cooler: Cooler }>) => {
    setBusy(key); setErr('');
    try { onChange((await f()).cooler); return true; }
    catch (e: any) { setErr(String(e?.message || e)); return false; }
    finally { setBusy(''); }
  };
  const send = (command: string, runSec?: number) => act(runSec ? `run${runSec}` : command, () => api.post(url, { command, runSec }));
  const save = async (e: Event) => {
    e.preventDefault();
    if (edit && await act('rule', () => api.put(`${url}/rule`, { onAboveC: edit.on, offAtOrBelowC: edit.off, minOnSec: Math.round(edit.hours * 3600), autoEnabled: edit.auto }))) setEdit(null);
  };
  const num = (k: 'on' | 'off' | 'hours') => (e: Event) => setEdit(x => x && { ...x, [k]: (e.target as HTMLInputElement).valueAsNumber });
  const run = timeLeft(c.runUntil);
  const t = (v: number) => `${temp(v, unit)}${tempUnit(unit)}`;
  const min = timeLeft(c.minOnUntil), paused = timeLeft(c.autoPausedUntil);
  return (
    <section class="panel"><h3><Icon name="cooler" />Cooler</h3>
      <div class={`cooler-state big ${c.on === true ? 'on' : c.on === false ? 'off' : 'unknown'}`}>
        <Icon name="cooler" />
        <div><b>{onOff(c.on)}</b><span>{coolerMode(c.mode)}{c.powerW !== undefined ? ` · ${Math.round(c.powerW)} W` : ''}</span></div>
      </div>
      {c.reason && <div class="note">{c.reason}</div>}
      {canControl
        ? <div class="seg cooler-seg" role="group" aria-label="Cooler control">
          {COMMANDS.map(([k, label]) => <button key={k} class={c.mode === k ? 'on' : ''} aria-pressed={c.mode === k} disabled={!!busy} onClick={() => send(k)}>{busy === k ? 'Switching…' : label}</button>)}
        </div>
        : <div class="note">{c.canControl ? 'Sign in as administrator to switch it.' : 'RackPilot is not accepting commands for it.'}</div>}
      {canControl && c.canTimer && (
        <div class="cooler-run" role="group" aria-label="Turn on for">
          <span>Turn on for</span>
          {[1, 2, 4, 8, 12, 24].map(h => <button key={h} class="btn sm" disabled={!!busy} onClick={() => send('on', h * 3600)}>{busy === `run${h * 3600}` ? '…' : `${h}h`}</button>)}
        </div>
      )}
      {err && <div class="msg err" role="alert">{err}</div>}
      {run && <div class="kv"><span>Turns off</span><b class="num">{clock(new Date(c.runUntil!), true)} · in {run}</b></div>}
      {autoLine(c) && <div class="kv"><span>{autoLine(c)}</span></div>}
      {canControl && c.canConfigure && !edit && <div><button class="btn sm" onClick={() => setEdit({ on: c.onAboveC ?? 32, off: c.offAtOrBelowC ?? 30, hours: (c.minOnSec ?? 14400) / 3600, auto: !!c.autoEnabled })}><Icon name="settings" />Automatic settings</button></div>}
      {edit && (
        <form class="cooler-form" onSubmit={save}>
          <label class="check"><input type="checkbox" checked={edit.auto} onChange={e => setEdit({ ...edit, auto: (e.target as HTMLInputElement).checked })} />Turn on automatically when the rack is hot</label>
          <label class="field"><span>Turn on above (°C)</span><input class="input" type="number" step="0.5" min="10" max="60" required value={edit.on} onInput={num('on')} /></label>
          <label class="field"><span>Turn off at or below (°C)</span><input class="input" type="number" step="0.5" min="5" max={edit.on - 0.5} required value={edit.off} onInput={num('off')} /></label>
          <label class="field"><span>Run for at least (hours)</span><input class="input" type="number" step="0.5" min="0" max="24" required value={edit.hours} onInput={num('hours')} /></label>
          <div class="btns"><button class="btn primary" disabled={!!busy}>{busy === 'rule' ? 'Saving…' : 'Save'}</button><button type="button" class="btn" onClick={() => setEdit(null)}>Cancel</button></div>
        </form>
      )}
      {c.onSince && c.on && <div class="kv"><span>On since</span><b class="num">{clock(new Date(c.onSince), true)} · {duration((Date.now() - Date.parse(c.onSince)) / 1000)}</b></div>}
      {min && <div class="kv"><span>Stays on at least</span><b class="num">{min} more</b></div>}
      {paused && <div class="kv"><span>Automatic resumes in</span><b class="num">{paused}</b></div>}
      {c.temperatureC !== undefined && <div class="kv"><span>Rack air</span><b class="num">{t(c.temperatureC)}{c.temperatureOld ? <span class="muted"> · old reading{c.temperatureAt ? `, ${age(c.temperatureAt)}` : ''}</span> : null}</b></div>}
      {c.onAboveC !== undefined && <div class="kv"><span>Turns on above</span><b class="num">{c.onAboveC} °C</b></div>}
      {c.offAtOrBelowC !== undefined && <div class="kv"><span>Turns off at or below</span><b class="num">{c.offAtOrBelowC} °C</b></div>}
      {c.todayWh !== undefined && <div class="kv"><span>Used today</span><b class="num">{wh(c.todayWh)}</b></div>}
      {c.monthWh !== undefined && <div class="kv"><span>Used this month</span><b class="num">{wh(c.monthWh)}</b></div>}
    </section>
  );
}

export function Detail({ id, unit, onClose }: { id: string; unit: Unit; onClose: () => void }) {
  const [data, setData] = useState<DetailResp | null>(null);
  const [err, setErr] = useState('');
  const [showAll, setShowAll] = useState(false);
  const [hours, setHours] = useState(24);
  const body = useRef<HTMLDivElement>(null);
  const closeBtn = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    let alive = true;
    const load = () => api.get<DetailResp>(`/api/devices/${encodeURIComponent(id)}?hours=${hours}`).then(r => { if (alive) { setData(r); setErr(''); } }).catch(e => alive && setErr(String(e.message || e)));
    load();
    const t = setInterval(load, 10000);
    return () => { alive = false; clearInterval(t); };
  }, [id, hours]);

  useEffect(() => { closeBtn.current?.focus({ preventScroll: true }); }, []);

  // D-pad: up/down scroll; left/right are swallowed so the board underneath
  // does not move; OK toggles hidden sensors.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = body.current;
      if (!el) return;
      if (e.key === 'ArrowDown') { el.scrollBy({ top: el.clientHeight * 0.6, behavior: 'smooth' }); e.preventDefault(); e.stopPropagation(); }
      else if (e.key === 'ArrowUp') { el.scrollBy({ top: -el.clientHeight * 0.6, behavior: 'smooth' }); e.preventDefault(); e.stopPropagation(); }
      else if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') { e.preventDefault(); e.stopPropagation(); }
    };
    addEventListener('keydown', onKey, true);
    return () => removeEventListener('keydown', onKey, true);
  }, []);

  const d = data?.device;
  const hidden = d ? [...(d.temps ?? []), ...(d.fans ?? [])].filter(s => s.hidden).length : 0;
  const h = data?.history ?? [];
  const tempSeries = (data?.tempSeries ?? []).filter(s => showAll || !s.hidden);
  const retH = data?.retentionHours ?? 24;
  const nowSec = Math.floor(Date.now() / 1000);
  const winFrom = nowSec - (data?.hours ?? hours) * 3600;
  const hourOpts = [2, 6, 12, 24, 36, 48].filter(x => x <= Math.max(retH, 24));
  const links = [...(d?.links ?? []), ...(d?.link ? [{ label: 'Open source UI', url: d.link }] : []), ...(data?.link ? [{ label: 'History in Pulse', url: data.link }] : [])];
  const guests = (d?.guestList ?? []).filter(g => g.type === 'vm' || g.type === 'ct');
  const apps = (d?.guestList ?? []).filter(g => g.type !== 'vm' && g.type !== 'ct');
  return (
    <div class="overlay" role="dialog" aria-modal="true" aria-label={d ? `${d.name} details` : 'Device details'} onClick={e => { if (e.target === e.currentTarget) onClose(); }}>
      <div class={`detail s-${d?.status ?? 'unknown'}`}>
        <header class="detail-head">
          {d && <Icon name={kindIcon(d.kind, d.icon)} class="detail-icon" />}
          <div class="detail-title">
            <h2>{d?.name ?? 'Loading…'}</h2>
            {d && <div class="muted">{[d.subtitle, d.location, d.uptimeSec ? `up ${duration(d.uptimeSec)}` : '', `updated ${age(d.lastSeen)}`].filter(Boolean).join('  ·  ')}</div>}
          </div>
          {d && <Tag status={d.status} />}
          {d?.demo && <span class="demo-badge">DEMO</span>}
          {hidden > 0 && <button class="btn" onClick={() => setShowAll(!showAll)}>{showAll ? 'Hide extra sensors' : `All sensors (+${hidden})`}</button>}
          <button ref={closeBtn} class="btn btn-close" onClick={onClose} aria-label="Close details"><Icon name="close" /> Back</button>
        </header>
        <div class="detail-body" ref={body}>
          {err && <div class="msg err">{err}</div>}
          {d && (
            <div class="panels">
              {(d.reasons?.length ?? 0) > 0 && (
                <section class="panel attention"><h3>Needs attention</h3>
                  <ul class="reasons">{d.reasons!.map((r, i) => <li key={i} class={r.severity}><Icon name={r.severity === 'critical' ? 'critical' : r.severity === 'warning' ? 'warning' : 'unknown'} />{r.text}</li>)}</ul>
                </section>
              )}
              {d.cooler && <CoolerPanel id={d.id} c={d.cooler} unit={unit} canControl={!!data!.canControl} onChange={cooler => setData(x => x && x.device.id === d.id ? { ...x, device: { ...x.device, cooler } } : x)} />}
              {(d.temps?.length ?? 0) > 0 && <section class="panel"><h3><Icon name="thermometer" />Temperatures</h3><SensorList list={d.temps!} unit={unit} showAll={showAll} /></section>}
              {tempSeries.length > 0 && (
                <section class="panel wide">
                  <div class="detail-chart-head">
                    <h3><Icon name="thermometer" />Temperature graph (last {data?.hours ?? hours}h)</h3>
                    <div class="seg sm">
                      {hourOpts.map(x => <button key={x} class={hours === x ? 'on' : ''} onClick={() => setHours(x)}>{x}h</button>)}
                    </div>
                  </div>
                  <TempLineChart
                    series={tempSeries}
                    from={winFrom}
                    to={nowSec}
                    unit={unit}
                    clock24h
                    showThresholds
                    height={210}
                    showDeviceInLegend={false}
                  />
                </section>
              )}
              {h.length > 2 && (
                <section class="panel"><h3><Icon name="clock" />Last {Math.max(1, Math.round((h[h.length - 1].t - h[0].t) / 60))} minutes</h3>
                  <Trend pts={h.map(p => p.temp)} label="Main temperature" fmt={v => `${temp(v, unit)}${tempUnit(unit)}`} color="var(--warn)" />
                  <Trend pts={h.map(p => p.disk)} label="Hottest drive" fmt={v => `${temp(v, unit)}${tempUnit(unit)}`} color="var(--accent-2)" />
                  <Trend pts={h.map(p => p.ambient)} label="Air" fmt={v => `${temp(v, unit)}${tempUnit(unit)}`} color="var(--accent)" />
                  <Trend pts={h.map(p => p.cpu)} label="CPU" fmt={v => pct(v)} color="var(--accent)" />
                  <Trend pts={h.map(p => p.mem)} label="Memory" fmt={v => pct(v)} color="var(--accent-2)" />
                  <Trend pts={h.map(p => p.latencyMs)} label="Latency" fmt={v => ms(v)} color="var(--accent)" />
                  <Trend pts={h.map(p => p.netBps)} label="Traffic" fmt={v => bits(v)} color="var(--accent-2)" />
                  <Trend pts={h.map(p => p.load)} label="UPS load" fmt={v => pct(v)} color="var(--warn)" />
                  <Trend pts={h.map(p => p.powerW)} label="Power" fmt={v => `${Math.round(v)} W`} color="var(--warn)" />
                </section>
              )}
              {(d.cpu !== undefined || d.memory) && (
                <section class="panel"><h3><Icon name="cpu" />Utilisation</h3>
                  {d.cpu !== undefined && <Meter label={`CPU${d.cpuCount ? ` ×${d.cpuCount}` : ''}`} p={d.cpu} />}
                  {d.memory && <Meter label="RAM" p={d.memory.percent} warn={90} crit={97} value={`${bytes(d.memory.used)} / ${bytes(d.memory.total)}`} />}
                  {d.swap && d.swap.total > 0 && <Meter label="Swap" p={d.swap.percent} warn={80} crit={95} value={`${bytes(d.swap.used)} / ${bytes(d.swap.total)}`} />}
                </section>
              )}
              {(d.disks?.length ?? 0) > 0 && (
                <section class="panel wide"><h3><Icon name="disk" />Drives</h3>
                  <Bays disks={d.disks!} unit={unit} max={48} />
                  <div class="dtable">
                    {d.disks!.map(k => (
                      <div key={k.id} class={`drow ${k.status}`}>
                        <span class="num">{k.device}</span>
                        <span>{k.model}{k.serial ? <span class="muted"> · {k.serial}</span> : null}</span>
                        <span class="num muted">{k.sizeBytes ? bytes(k.sizeBytes) : ''}</span>
                        <span class="num">{k.temperature !== undefined ? <T v={k.temperature} role="disk" diskType={k.type} unit={unit} /> : <span class="muted">—</span>}</span>
                        <span class={`st-${k.status}`}>{k.health || ''}{k.notes?.length ? ` · ${k.notes.join('; ')}` : ''}</span>
                      </div>
                    ))}
                  </div>
                </section>
              )}
              {(d.volumes?.length ?? 0) > 0 && (
                <section class="panel"><h3><Icon name="storage" />Storage</h3>
                  {d.volumes!.map(v => (
                    <div key={v.id} class="vol">
                      <Meter label={v.name} p={v.usage?.percent} warn={85} crit={95} value={v.usage ? `${bytes(v.usage.used)} / ${bytes(v.usage.total)}` : '—'} />
                      <div class="note">{[v.kind.toUpperCase(), v.health, v.shared ? 'shared' : '', ...(v.notes ?? [])].filter(Boolean).join(' · ')}</div>
                    </div>
                  ))}
                </section>
              )}
              {apps.length > 0 && <section class="panel"><h3><Icon name="container" />Containers ({apps.filter(a => a.status === 'running').length}/{apps.length} running)</h3><GuestTable list={apps} /></section>}
              {guests.length > 0 && <section class="panel"><h3><Icon name="vm" />VMs & containers ({guests.filter(a => a.status === 'running').length}/{guests.length} running)</h3><GuestTable list={guests} /></section>}
              {(d.checks?.length ?? 0) > 0 && <section class="panel wide"><h3><Icon name="service" />Checks</h3><CheckTable list={d.checks!} /></section>}
              {(d.gpus?.length ?? 0) > 0 && (
                <section class="panel"><h3><Icon name="gpu" />GPUs</h3>
                  {d.gpus!.map(g => (
                    <div key={g.id} class="vol">
                      <div class="kv"><span>{g.name}</span><b><T v={g.temperature} role="gpu" unit={unit} />{g.hotspot !== undefined ? <> · hotspot <T v={g.hotspot} role="gpu" unit={unit} /></> : null}</b></div>
                      {g.utilization !== undefined && <Meter label="Load" p={g.utilization} />}
                      {g.memory && <Meter label="VRAM" p={g.memory.percent} value={`${bytes(g.memory.used)} / ${bytes(g.memory.total)}`} />}
                    </div>
                  ))}
                </section>
              )}
              {d.ups && (
                <section class="panel"><h3><Icon name="ups" />UPS</h3>
                  <div class="kv"><span>Status</span><b>{d.ups.statusText}</b></div>
                  <Meter label="Charge" p={d.ups.charge} warn={101} crit={101} />
                  {d.ups.loadPercent !== undefined && <Meter label="Load" p={d.ups.loadPercent} warn={80} crit={95} />}
                  <div class="kv"><span>Runtime</span><b class="num">{d.ups.runtimeSec !== undefined ? duration(d.ups.runtimeSec) : 'not reported'}</b></div>
                  <div class="kv"><span>Input / output</span><b class="num">{d.ups.inputV ?? '—'} V / {d.ups.outputV ?? '—'} V</b></div>
                </section>
              )}
              {d.network && (
                <section class="panel"><h3><Icon name="network" />Network</h3>
                  {d.network.wan && <div class="kv"><span>Internet</span><b class={d.network.wan === 'up' ? 'st-ok' : 'st-critical'}>{d.network.wan}{d.network.wanIp ? ` · ${d.network.wanIp}` : ''}</b></div>}
                  {d.network.isp && <div class="kv"><span>Provider</span><b>{d.network.isp}</b></div>}
                  {d.network.latencyMs !== undefined && <div class="kv"><span>Latency</span><b class="num">{ms(d.network.latencyMs)}</b></div>}
                  {d.network.clients !== undefined && <div class="kv"><span>Clients</span><b class="num">{d.network.clients}</b></div>}
                  <div class="kv"><span>Ports up</span><b class="num">{d.network.portsUp} / {d.network.portsTotal}</b></div>
                  {d.network.uplink && <div class="kv"><span>Uplink</span><b>{d.network.uplink}</b></div>}
                  <div class="kv"><span>In / out</span><b class="num">{bits(d.network.inBps)} / {bits(d.network.outBps)}</b></div>
                  {d.network.poeW !== undefined && <div class="kv"><span>PoE draw</span><b class="num">{Math.round(d.network.poeW)} W</b></div>}
                  {(d.network.ports?.length ?? 0) > 0 && <Ports ports={d.network.ports!} />}
                </section>
              )}
              {(d.fans?.length ?? 0) > 0 && <section class="panel"><h3><Icon name="fan" />Fans</h3><SensorList list={d.fans!} unit={unit} showAll={showAll} /></section>}
              {(d.power?.length ?? 0) > 0 && <section class="panel"><h3><Icon name="bolt" />Power</h3><SensorList list={d.power!} unit={unit} showAll /></section>}
              {(d.other?.length ?? 0) > 0 && <section class="panel"><h3>Other readings</h3><SensorList list={d.other!} unit={unit} showAll /></section>}
              {(d.facts?.length ?? 0) > 0 && (
                <section class="panel"><h3>Details</h3>
                  {d.facts!.map((f, i) => <div class="kv" key={i}><span>{f.label}</span><b style={{ whiteSpace: 'normal', overflowWrap: 'anywhere' }}>{f.value}</b></div>)}
                </section>
              )}
              <section class="panel"><h3>Data sources</h3>
                {data!.sources.map((s, i) => <div class="kv" key={i}><span>{s.integration || s.type} <span class="muted">{s.detail}</span></span><b class="num">{age(s.lastSeen)}</b></div>)}
                {links.length > 0 && <div class="links">{links.map(l => <a key={l.url} class="btn sm" href={l.url} target="_blank" rel="noreferrer"><Icon name="external" />{l.label}</a>)}</div>}
              </section>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
