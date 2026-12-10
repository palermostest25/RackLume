// SPDX-License-Identifier: MIT
import { useEffect, useRef, useState } from 'preact/hooks';
import { api } from '../api';
import type { Device, Sensor } from '../types';
import { Icon, kindIcon } from '../icons';
import { age, bits, bytes, duration, pct, temp, tempUnit } from '../format';
import { Bar, Pill } from './Card';

interface DetailResp {
  device: Device;
  history: { t: number; temp?: number; cpu?: number; mem?: number }[];
  sources: { integration: string; type: string; detail?: string; lastSeen: string }[];
  link?: string;
}

function Spark({ pts, label, fmt }: { pts: (number | undefined)[]; label: string; fmt: (v: number) => string }) {
  const vals = pts.filter((v): v is number => v !== undefined);
  if (vals.length < 2) return <div class="note">{label}: collecting history…</div>;
  const min = Math.min(...vals), max = Math.max(...vals);
  const span = max - min || 1;
  const n = pts.length - 1;
  let d = '';
  pts.forEach((v, i) => {
    if (v === undefined) return;
    const x = (i / n) * 100, y = 38 - ((v - min) / span) * 34;
    d += `${d ? 'L' : 'M'}${x.toFixed(2)},${y.toFixed(2)}`;
  });
  return (
    <div>
      <div class="row"><span>{label}</span><span class="num">{fmt(vals[vals.length - 1])} <span class="muted">(min {fmt(min)}, max {fmt(max)})</span></span></div>
      <svg class="spark" viewBox="0 0 100 40" preserveAspectRatio="none" aria-label={`${label} history`}>
        <path class="area" d={`${d}L100,40L0,40Z`} />
        <path class="line" d={d} />
      </svg>
    </div>
  );
}

function SensorRows({ list, unit, showAll, unitLabel }: { list: Sensor[]; unit: 'C' | 'F'; showAll: boolean; unitLabel?: string }) {
  const rows = list.filter(s => showAll || !s.hidden);
  return (
    <div class="rows">
      {rows.map(s => (
        <div key={s.id} class={`row ${s.hidden ? 'dim' : ''}`}>
          <span>{s.label}{s.status && s.status !== 'ok' && s.status !== 'unknown' ? <span class={`st-${s.status}`}> · {s.status}</span> : null}</span>
          <span class="num">
            {!s.valid || s.value === undefined ? <span class="muted">unavailable</span>
              : s.unit === 'C' ? `${temp(s.value, unit)}${tempUnit(unit)}` : `${Math.round(s.value * 10) / 10} ${unitLabel ?? s.unit}`}
            {s.unit === 'C' && s.crit !== undefined && <span class="muted"> / {temp(s.crit, unit)}</span>}
          </span>
        </div>
      ))}
    </div>
  );
}

export function Detail({ id, unit, onClose }: { id: string; unit: 'C' | 'F'; onClose: () => void }) {
  const [data, setData] = useState<DetailResp | null>(null);
  const [err, setErr] = useState('');
  const [showAll, setShowAll] = useState(false);
  const body = useRef<HTMLDivElement>(null);
  const closeBtn = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    let alive = true;
    const load = () => api.get<DetailResp>(`/api/devices/${encodeURIComponent(id)}`).then(r => { if (alive) { setData(r); setErr(''); } }).catch(e => alive && setErr(String(e.message || e)));
    load();
    const t = setInterval(load, 10000);
    return () => { alive = false; clearInterval(t); };
  }, [id]);

  useEffect(() => { closeBtn.current?.focus(); }, []);

  // D-pad: up/down scroll the panel; OK toggles all sensors; Back closes (handled by parent via history).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = body.current;
      if (!el) return;
      if (e.key === 'ArrowDown') { el.scrollBy({ top: el.clientHeight * 0.6 }); e.preventDefault(); e.stopPropagation(); }
      else if (e.key === 'ArrowUp') { el.scrollBy({ top: -el.clientHeight * 0.6 }); e.preventDefault(); e.stopPropagation(); }
      else if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') { e.preventDefault(); e.stopPropagation(); }
    };
    addEventListener('keydown', onKey, true);
    return () => removeEventListener('keydown', onKey, true);
  }, []);

  const d = data?.device;
  const hidden = d ? [...(d.temps ?? []), ...(d.fans ?? [])].filter(s => s.hidden).length : 0;
  return (
    <div class="overlay" role="dialog" aria-modal="true" aria-label={d ? `${d.name} details` : 'Device details'} onClick={e => { if (e.target === e.currentTarget) onClose(); }}>
      <div class="detail">
        <div class="detail-head">
          {d && <Icon name={kindIcon(d.kind, d.icon)} size="2rem" />}
          <div>
            <h2>{d?.name ?? 'Loading…'}</h2>
            {d && <div class="muted">{[d.subtitle, d.location, `updated ${age(d.lastSeen)}`].filter(Boolean).join(' · ')}</div>}
          </div>
          {d && <Pill status={d.status} />}
          {d?.demo && <span class="demo-badge">DEMO</span>}
          {hidden > 0 && <button class="btn" onClick={() => setShowAll(!showAll)}>{showAll ? 'Hide extra sensors' : `Show all sensors (+${hidden})`}</button>}
          <button ref={closeBtn} class="btn btn-close" onClick={onClose} aria-label="Close details"><Icon name="close" /> Back</button>
        </div>
        <div class="detail-body" ref={body}>
          {err && <div class="msg err">{err}</div>}
          {d && (
            <>
              {(d.reasons?.length ?? 0) > 0 && (
                <div class="panel"><h3>Attention</h3>
                  <ul class="reasons">{d.reasons!.map((r, i) => <li key={i}><Icon name={r.severity === 'critical' ? 'critical' : r.severity === 'warning' ? 'warning' : 'unknown'} class={`st-${r.severity === 'info' ? 'unknown' : r.severity}`} />{r.text}</li>)}</ul>
                </div>
              )}
              {(d.cpu !== undefined || d.memory) && (
                <div class="panel"><h3>Utilisation</h3>
                  <div class="metrics">
                    {d.cpu !== undefined && <Bar label={`CPU${d.cpuCount ? ` (${d.cpuCount})` : ''}`} p={d.cpu} />}
                    {d.memory && <Bar label="RAM" p={d.memory.percent} warn={90} crit={97} value={`${bytes(d.memory.used)} / ${bytes(d.memory.total)}`} />}
                    {d.swap && <Bar label="Swap" p={d.swap.percent} warn={101} crit={101} />}
                  </div>
                  {d.guests && <div class="note" style={{ marginTop: '.5rem' }}>{d.guests.running} of {d.guests.total} VMs/containers running</div>}
                </div>
              )}
              {data!.history.length > 1 && (
                <div class="panel"><h3>Last 2 hours</h3>
                  <Spark pts={data!.history.map(p => p.temp)} label="Primary temperature" fmt={v => `${temp(v, unit)}${tempUnit(unit)}`} />
                  <Spark pts={data!.history.map(p => p.cpu)} label="CPU" fmt={v => pct(v)} />
                  <Spark pts={data!.history.map(p => p.mem)} label="Memory" fmt={v => pct(v)} />
                </div>
              )}
              {(d.temps?.length ?? 0) > 0 && <div class="panel"><h3>Temperatures</h3><SensorRows list={d.temps!} unit={unit} showAll={showAll} /></div>}
              {(d.gpus?.length ?? 0) > 0 && (
                <div class="panel"><h3><Icon name="gpu" />GPUs</h3>
                  {d.gpus!.map(g => (
                    <div key={g.id} class="rows" style={{ marginBottom: '.6rem' }}>
                      <div class="row"><span><b>{g.name}</b></span><span class="num">{g.temperature !== undefined ? `${temp(g.temperature, unit)}${tempUnit(unit)}` : 'temp n/a'}</span></div>
                      {g.hotspot !== undefined && <div class="row"><span>Hotspot</span><span class="num">{temp(g.hotspot, unit)}{tempUnit(unit)}</span></div>}
                      {g.utilization !== undefined && <Bar label="Load" p={g.utilization} />}
                      {g.memory && <Bar label="VRAM" p={g.memory.percent} value={`${bytes(g.memory.used)} / ${bytes(g.memory.total)}`} />}
                      {g.powerW !== undefined && <div class="row"><span>Power</span><span class="num">{Math.round(g.powerW)} W</span></div>}
                    </div>
                  ))}
                </div>
              )}
              {(d.volumes?.length ?? 0) > 0 && (
                <div class="panel"><h3><Icon name="storage" />Storage</h3>
                  <div class="metrics">
                    {d.volumes!.map(v => (
                      <div key={v.id}>
                        <Bar label={v.name} p={v.usage?.percent} warn={90} crit={97} value={v.usage ? `${bytes(v.usage.used)} / ${bytes(v.usage.total)}` : '—'} />
                        <div class="note">{[v.kind.toUpperCase(), v.health, v.shared ? 'shared' : '', ...(v.notes ?? [])].filter(Boolean).join(' · ')}</div>
                      </div>
                    ))}
                  </div>
                </div>
              )}
              {(d.disks?.length ?? 0) > 0 && (
                <div class="panel"><h3>Drives</h3>
                  <div class="rows">
                    {d.disks!.map(k => (
                      <div key={k.id}>
                        <div class="row"><span><b>{k.device}</b> {k.model} {k.sizeBytes ? <span class="muted">· {bytes(k.sizeBytes)}</span> : null}</span>
                          <span class={`num st-${k.status}`}>{k.temperature !== undefined ? `${temp(k.temperature, unit)}${tempUnit(unit)}` : 'temp n/a'} · {k.health || 'health n/a'}</span></div>
                        {(k.notes?.length ?? 0) > 0 && <div class="note">{k.notes!.join(' · ')}</div>}
                      </div>
                    ))}
                  </div>
                </div>
              )}
              {d.ups && (
                <div class="panel"><h3><Icon name="ups" />UPS</h3>
                  <div class="rows">
                    <div class="row"><span>Status</span><span>{d.ups.statusText}</span></div>
                    <div class="row"><span>Charge</span><span class="num">{pct(d.ups.charge)}</span></div>
                    <div class="row"><span>Runtime</span><span class="num">{d.ups.runtimeSec !== undefined ? duration(d.ups.runtimeSec) : 'not reported'}</span></div>
                    <div class="row"><span>Load</span><span class="num">{pct(d.ups.loadPercent)}</span></div>
                    <div class="row"><span>Input / output</span><span class="num">{d.ups.inputV ?? '—'} V / {d.ups.outputV ?? '—'} V</span></div>
                  </div>
                </div>
              )}
              {d.network && (
                <div class="panel"><h3><Icon name="network" />Network</h3>
                  <div class="rows">
                    <div class="row"><span>Ports up</span><span class="num">{d.network.portsUp} / {d.network.portsTotal}</span></div>
                    {d.network.uplink && <div class="row"><span>Uplink</span><span>{d.network.uplink}</span></div>}
                    <div class="row"><span>In / out</span><span class="num">{bits(d.network.inBps)} / {bits(d.network.outBps)}</span></div>
                    {d.network.errors !== undefined && <div class="row"><span>Errors (last poll)</span><span class="num">{d.network.errors}</span></div>}
                  </div>
                </div>
              )}
              {(d.fans?.length ?? 0) > 0 && <div class="panel"><h3><Icon name="fan" />Fans</h3><SensorRows list={d.fans!} unit={unit} showAll={showAll} /></div>}
              {(d.power?.length ?? 0) > 0 && <div class="panel"><h3><Icon name="bolt" />Power</h3><SensorRows list={d.power!} unit={unit} showAll /></div>}
              {(d.other?.length ?? 0) > 0 && <div class="panel"><h3>Other readings</h3><SensorRows list={d.other!} unit={unit} showAll /></div>}
              <div class="panel"><h3>Sources</h3>
                <div class="rows">
                  {data!.sources.map((s, i) => <div class="row" key={i}><span>{s.integration || s.type} <span class="muted">{s.detail}</span></span><span class="num">{age(s.lastSeen)}</span></div>)}
                </div>
                {data!.link && <div class="note" style={{ marginTop: '.5rem' }}>History and alerts: <a href={data!.link} target="_blank" rel="noreferrer">open Pulse</a></div>}
              </div>
              {(d.facts?.length ?? 0) > 0 && (
                <div class="panel"><h3>Details</h3>
                  <div class="rows">{d.facts!.map((f, i) => <div class="row" key={i}><span>{f.label}</span><span style={{ whiteSpace: 'normal', overflowWrap: 'anywhere' }}>{f.value}</span></div>)}</div>
                  {d.uptimeSec ? <div class="row"><span>Uptime</span><span>{duration(d.uptimeSec)}</span></div> : null}
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}
