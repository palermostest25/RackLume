// SPDX-License-Identifier: MIT
import { useMemo, useState } from 'preact/hooks';
import { api } from '../api';
import { StatusIcon, Icon, kindIcon } from '../icons';
import { age, statusLabel, temp } from '../format';
import type { Sensor } from '../types';
import { Drawer, Field, KINDS, Msg, checked, num, useAction, useAdminState, val, type AdminDevice, type Override, type SensorOverride } from './common';

export function Devices() {
  const { st, err, reload } = useAdminState(15000);
  const [q, setQ] = useState('');
  const [show, setShow] = useState<'all' | 'visible' | 'hidden' | 'merged'>('all');
  const [edit, setEdit] = useState<string | null>(null);
  const a = useAction();
  const devs = st?.devices ?? [];
  const list = useMemo(() => devs.filter(d => (show === 'all' || d.state === show) &&
    (!q || (d.device.name + ' ' + (d.device.subtitle ?? '') + ' ' + d.device.id).toLowerCase().includes(q.toLowerCase()))), [devs, q, show]);
  if (!st) return <p class="muted">{err || 'Loading…'}</p>;
  const editing = devs.find(d => d.device.id === edit);
  const merge = (from: string, into: string) => a.run(async () => {
    const cur = devs.find(d => d.device.id === from)?.override ?? {};
    await api.put(`/api/admin/devices/${encodeURIComponent(from)}/override`, { ...cur, mergeInto: into });
    await reload();
    return 'Merged. Undo from the device’s settings at any time.';
  });
  return (
    <>
      <h1>Devices</h1>
      <p class="lead">Rename, hide, merge and tune thresholds. Changes are stored by RackLume only and survive restarts of your data sources.</p>
      {(st.suggestions ?? []).length > 0 && (
        <div class="box">
          <div class="box-head"><h3>Possible duplicates</h3><span class="muted">RackLume never merges automatically. Confirm if these are the same physical machine.</span></div>
          {st.suggestions!.map(s => (
            <div key={s.from + s.into} class="btns" style={{ marginBottom: '.4rem' }}>
              <span><b>{s.fromName}</b> → <b>{s.intoName}</b> <span class="muted">({s.why})</span></span>
              <button class="btn sm" disabled={a.busy} onClick={() => merge(s.from, s.into)}>Merge into {s.intoName}</button>
            </div>
          ))}
          <Msg m={a.msg} />
        </div>
      )}
      <div class="btns" style={{ marginBottom: '.8rem' }}>
        <input class="input" style={{ maxWidth: '20rem' }} placeholder="Search devices" value={q} onInput={e => setQ(val(e))} aria-label="Search devices" />
        <select class="input" style={{ maxWidth: '12rem' }} value={show} onChange={e => setShow(val(e) as any)} aria-label="Filter">
          <option value="all">All ({devs.length})</option><option value="visible">Visible</option><option value="hidden">Hidden</option><option value="merged">Merged</option>
        </select>
      </div>
      <div class="box tbl-wrap">
        <table class="tbl"><thead><tr><th>Device</th><th>Kind</th><th>Status</th><th>Primary temp</th><th>Sources</th><th>Last data</th><th /></tr></thead><tbody>
          {list.map(d => {
            const p = d.device.temps?.find(t => t.id === d.device.primarySensor);
            return (
              <tr key={d.device.id} style={d.state !== 'visible' ? { opacity: .6 } : undefined}>
                <td><Icon name={kindIcon(d.device.kind, d.device.icon)} /> <b>{d.device.name}</b>{d.device.demo && <span class="demo-badge" style={{ marginLeft: '.4rem' }}>DEMO</span>}
                  {d.state !== 'visible' && <span class="tag" style={{ marginLeft: '.4rem' }}>{d.state}{d.state === 'merged' && d.override?.mergeInto ? ` → ${devs.find(x => x.device.id === d.override!.mergeInto)?.device.name ?? d.override.mergeInto}` : ''}</span>}
                  {d.device.subtitle && <div class="muted" style={{ fontSize: '12px' }}>{d.device.subtitle}</div>}</td>
                <td>{d.device.kind}</td>
                <td class={`st-${d.device.status}`}><StatusIcon status={d.device.status} /> {statusLabel[d.device.status]}</td>
                <td class="num">{p ? `${p.label} ${temp(p.value)}°C` : '—'}</td>
                <td>{d.device.sources.map(s => <span key={s.integration + s.detail} class="tag">{s.type}</span>)}</td>
                <td>{age(d.device.lastSeen)}</td>
                <td><button class="btn sm" onClick={() => setEdit(d.device.id)}>Configure</button></td>
              </tr>
            );
          })}
          {list.length === 0 && <tr><td colSpan={7} class="muted">No devices match.</td></tr>}
        </tbody></table>
      </div>
      {editing && <DeviceDrawer d={editing} all={devs} onClose={() => setEdit(null)} onSaved={() => { reload(); }} />}
    </>
  );
}

function DeviceDrawer({ d, all, onClose, onSaved }: { d: AdminDevice; all: AdminDevice[]; onClose: () => void; onSaved: () => void }) {
  const [o, setO] = useState<Override>(() => JSON.parse(JSON.stringify(d.override ?? {})));
  const a = useAction();
  const dev = d.device;
  const sensors: Sensor[] = [...(dev.temps ?? []), ...(dev.fans ?? []), ...(dev.power ?? []), ...(dev.other ?? [])];
  const temps = dev.temps ?? [];
  const so = (id: string): SensorOverride => o.sensors?.[id] ?? {};
  const setSo = (id: string, patch: SensorOverride) => {
    const next = { ...so(id), ...patch };
    const sensorsNext = { ...(o.sensors ?? {}), [id]: next };
    if (!next.label && !next.hidden && next.warn === undefined && next.crit === undefined) delete sensorsNext[id];
    setO({ ...o, sensors: sensorsNext });
  };
  const save = () => a.run(async () => { await api.put(`/api/admin/devices/${encodeURIComponent(dev.id)}/override`, o); onSaved(); return 'Saved.'; });
  const reset = () => { if (confirm('Remove all customisations for this device?')) a.run(async () => { await api.put(`/api/admin/devices/${encodeURIComponent(dev.id)}/override`, null); setO({}); onSaved(); return 'Reset to defaults.'; }); };
  const targets = all.filter(x => x.device.id !== dev.id && x.state !== 'merged' && !x.override?.mergeInto);
  return (
    <Drawer title={dev.name} onClose={onClose}>
      <p class="muted" style={{ marginTop: 0 }}>ID <span class="kbd">{dev.id}</span> · {dev.sources.map(s => `${s.type}${s.detail ? ` (${s.detail})` : ''}`).join(', ')}</p>
      <div class="form-grid">
        <Field label="Display name"><input class="input" placeholder={dev.name} value={o.name ?? ''} onInput={e => setO({ ...o, name: val(e) || undefined })} /></Field>
        <Field label="Location" help="e.g. Rack U12, shelf"><input class="input" value={o.location ?? ''} onInput={e => setO({ ...o, location: val(e) || undefined })} /></Field>
        <Field label="Kind"><select class="input" value={o.kind ?? ''} onChange={e => setO({ ...o, kind: val(e) || undefined })}><option value="">Automatic ({dev.kind})</option>{KINDS.map(k => <option key={k} value={k}>{k}</option>)}</select></Field>
        <Field label="Icon"><select class="input" value={o.icon ?? ''} onChange={e => setO({ ...o, icon: val(e) || undefined })}><option value="">Automatic</option>{['server', 'storage', 'backup', 'network', 'ups', 'environment', 'cooler', 'bmc', 'gpu', 'tv', 'other'].map(k => <option key={k} value={k}>{k}</option>)}</select></Field>
      </div>
      <label class="check"><input type="checkbox" checked={!!o.hidden} onChange={e => setO({ ...o, hidden: checked(e) || undefined })} /> Hide from all boards (still monitored)</label>

      <h3>Primary temperature</h3>
      <Field label="Shown as the big number on the card" help="Automatic picks the hottest CPU package, then GPU, then ambient/inlet.">
        <select class="input" value={o.primarySensor ?? ''} onChange={e => setO({ ...o, primarySensor: val(e) || undefined })}>
          <option value="">Automatic{dev.primarySensor ? ` (${temps.find(t => t.id === dev.primarySensor)?.label ?? dev.primarySensor})` : ''}</option>
          {temps.map(t => <option key={t.id} value={t.id}>{t.label} — {temp(t.value)}°C{t.hidden ? ' (hidden)' : ''}</option>)}
        </select>
      </Field>

      {sensors.length > 0 && (
        <>
          <h3>Sensors</h3>
          <p class="muted" style={{ fontSize: '13px' }}>Leave thresholds blank to use the device’s own or RackLume’s defaults (shown as placeholders). Temperatures are °C.</p>
          <div class="tbl-wrap"><table class="tbl"><thead><tr><th>Sensor</th><th>Now</th><th>Label</th><th>Warn</th><th>Crit</th><th>Hide</th></tr></thead><tbody>
            {sensors.map(s => (
              <tr key={s.id}>
                <td title={s.id}>{s.label}<div class="muted" style={{ fontSize: '11px' }}>{s.role} · {s.source}</div></td>
                <td class="num">{s.value !== undefined ? `${Math.round(s.value * 10) / 10} ${s.unit}` : '—'}</td>
                <td><input class="input" style={{ minWidth: '8rem' }} placeholder={s.label} value={so(s.id).label ?? ''} onInput={e => setSo(s.id, { label: val(e) || undefined })} /></td>
                <td><input class="input" type="number" style={{ width: '5.5rem' }} placeholder={s.warn !== undefined ? String(s.warn) : ''} value={so(s.id).warn ?? ''} onInput={e => setSo(s.id, { warn: num(e) })} /></td>
                <td><input class="input" type="number" style={{ width: '5.5rem' }} placeholder={s.crit !== undefined ? String(s.crit) : ''} value={so(s.id).crit ?? ''} onInput={e => setSo(s.id, { crit: num(e) })} /></td>
                <td><input type="checkbox" aria-label={`Hide ${s.label}`} checked={so(s.id).hidden ?? false} onChange={e => setSo(s.id, { hidden: checked(e) || undefined })} /></td>
              </tr>
            ))}
          </tbody></table></div>
        </>
      )}

      {(dev.volumes ?? []).length > 0 && (
        <>
          <h3>Storage on card</h3>
          <Field label="Maximum volumes shown on the card" help="0 = automatic. The detail view always shows everything."><input class="input" type="number" min={0} max={12} style={{ maxWidth: '8rem' }} value={o.maxVolumes ?? ''} onInput={e => setO({ ...o, maxVolumes: num(e) || undefined })} /></Field>
          {dev.volumes!.map(v => (
            <label class="check" key={v.id}><input type="checkbox" checked={!(o.hiddenVolumes ?? []).includes(v.id)} onChange={e => {
              const h = new Set(o.hiddenVolumes ?? []);
              if (checked(e)) h.delete(v.id); else h.add(v.id);
              setO({ ...o, hiddenVolumes: h.size ? [...h] : undefined });
            }} /> {v.name} <span class="muted">({v.kind})</span></label>
          ))}
        </>
      )}

      <h3>Merge</h3>
      <Field label="This device is the same physical machine as…" help="Merging combines sources into one tile (e.g. a BMC or SNMP view of a Pulse host). Statuses still come from each source.">
        <select class="input" value={o.mergeInto ?? ''} onChange={e => setO({ ...o, mergeInto: val(e) || undefined })}>
          <option value="">Not merged</option>
          {targets.map(t => <option key={t.device.id} value={t.device.id}>{t.device.name} ({t.device.kind})</option>)}
        </select>
      </Field>

      <div class="btns">
        <button class="btn primary" onClick={save} disabled={a.busy}>Save</button>
        <button class="btn danger" onClick={reset} disabled={a.busy}>Reset to defaults</button>
      </div>
      <Msg m={a.msg} />
    </Drawer>
  );
}
