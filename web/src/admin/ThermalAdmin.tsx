// SPDX-License-Identifier: MIT
// Super-configurable temperature history, line graph defaults, per-sensor
// pinning/hiding, and TV board rotation settings.
import { useEffect, useState } from 'preact/hooks';
import { api } from '../api';
import { Icon } from '../icons';
import type { TempQueryResult, ThermalConfig } from '../types';
import { Field, Msg, checked, useAction, useAdminState, val } from './common';

const DEFAULT_THERMAL: ThermalConfig = {
  retentionHours: 24,
  sampleIntervalSec: 60,
  defaultWindowHours: 24,
  defaultMode: 'simple',
  groupBy: 'device',
  includeDrives: true,
  includeHidden: false,
  showThresholds: true,
  pinnedSensors: [],
  hiddenSensors: [],
  tvCycleBoards: true,
  tvCycleList: ['rack', 'overview', 'temps'],
  tvRotateSec: 25,
};

export function ThermalAdmin() {
  const { st, err, reload } = useAdminState();
  const [cfg, setCfg] = useState<ThermalConfig | null>(null);
  const [catalog, setCatalog] = useState<TempQueryResult | null>(null);
  const [filter, setFilter] = useState('');
  const a = useAction();

  useEffect(() => {
    if (st && !cfg) {
      setCfg({ ...DEFAULT_THERMAL, ...(st.settings.thermal ?? {}) });
    }
  }, [st]);

  useEffect(() => {
    api.get<TempQueryResult>('/api/temps?hours=24&mode=detail&includeHidden=1&all=1&maxPoints=4')
      .then(setCatalog)
      .catch(() => {});
  }, []);

  if (!st || !cfg) return <p class="muted">{err || 'Loading…'}</p>;

  const up = (patch: Partial<ThermalConfig>) => setCfg({ ...cfg, ...patch });
  const pinned = new Set(cfg.pinnedSensors ?? []);
  const hidden = new Set(cfg.hiddenSensors ?? []);
  const tvList = new Set(cfg.tvCycleList ?? ['rack', 'overview', 'temps']);

  const togglePin = (key: string) => {
    const nextPin = new Set(pinned);
    const nextHid = new Set(hidden);
    if (nextPin.has(key)) nextPin.delete(key);
    else { nextPin.add(key); nextHid.delete(key); }
    up({ pinnedSensors: [...nextPin], hiddenSensors: [...nextHid] });
  };

  const toggleHide = (key: string) => {
    const nextPin = new Set(pinned);
    const nextHid = new Set(hidden);
    if (nextHid.has(key)) nextHid.delete(key);
    else { nextHid.add(key); nextPin.delete(key); }
    up({ pinnedSensors: [...nextPin], hiddenSensors: [...nextHid] });
  };

  const toggleTvBoard = (id: string) => {
    const cur = [...(cfg.tvCycleList ?? [])];
    const idx = cur.indexOf(id);
    if (idx >= 0) cur.splice(idx, 1);
    else cur.push(id);
    up({ tvCycleList: cur });
  };

  const save = () => a.run(async () => {
    const clamped: ThermalConfig = {
      ...cfg,
      defaultWindowHours: Math.min(cfg.defaultWindowHours, cfg.retentionHours),
    };
    await api.put('/api/admin/thermal', clamped);
    setCfg(clamped);
    await reload();
    return 'Temperature logging & graph settings saved. TVs, WebUI, and mobile apps update automatically.';
  });

  const sensors = (catalog?.allSensors ?? []).filter(s => {
    if (!filter.trim()) return true;
    const q = filter.toLowerCase();
    return s.deviceName.toLowerCase().includes(q) || s.label.toLowerCase().includes(q) || s.role.toLowerCase().includes(q);
  });

  return (
    <>
      <h1>Temperatures &amp; Logging</h1>
      <p class="lead">Configure 24–48h+ temperature logging across every server, drive, BMC, switch, and environment sensor, control Simple vs Detail graph defaults, and pick which boards the TV cycles through.</p>

      <div class="box">
        <div class="box-head"><h3>History logging</h3><span class="muted num">{catalog ? `${catalog.allSensors.length} sensors discovered` : ''}</span></div>
        <div class="form-grid">
          <Field label="Retention window (hours)" help="Default 24h. Set 48h (or up to 168h / 7 days) — saved gzip-compressed on disk so restarts never wipe graphs.">
            <div class="btns" style={{ marginBottom: '.4rem' }}>
              {[12, 24, 36, 48, 72, 168].map(h => (
                <button key={h} type="button" class={`btn sm ${cfg.retentionHours === h ? 'primary' : ''}`}
                  onClick={() => up({ retentionHours: h, defaultWindowHours: Math.min(cfg.defaultWindowHours, h) })}>{h}h</button>
              ))}
            </div>
            <input class="input" type="number" min={1} max={168} value={cfg.retentionHours}
              onInput={e => { const h = Math.max(1, Math.min(168, Number(val(e)) || 24)); up({ retentionHours: h, defaultWindowHours: Math.min(cfg.defaultWindowHours, h) }); }} />
          </Field>

          <Field label="Sample interval (seconds)" help="Default 60s (1,440 points/day per sensor). Lower gives finer spikes; 60s for 48h stays under ~250 KB gzipped.">
            <select class="input" value={cfg.sampleIntervalSec} onChange={e => up({ sampleIntervalSec: Number(val(e)) || 60 })}>
              <option value={15}>Every 15 seconds</option>
              <option value={30}>Every 30 seconds</option>
              <option value={60}>Every 60 seconds (recommended)</option>
              <option value={120}>Every 2 minutes</option>
              <option value={300}>Every 5 minutes</option>
            </select>
          </Field>

          <Field label="Default graph window" help="What the Temperatures view and mobile apps open to by default (you can still switch live anytime).">
            <select class="input" value={cfg.defaultWindowHours} onChange={e => up({ defaultWindowHours: Number(val(e)) || 24 })}>
              {[1, 6, 12, 24, 36, 48, 72, 168].filter(h => h <= cfg.retentionHours).map(h => (
                <option key={h} value={h}>Last {h} hour{h === 1 ? '' : 's'}</option>
              ))}
            </select>
          </Field>

          <Field label="Default detail level">
            <select class="input" value={cfg.defaultMode} onChange={e => up({ defaultMode: val(e) as 'simple' | 'detail' })}>
              <option value="simple">Simple (Rack air + key CPU/drive per device)</option>
              <option value="detail">Detail (every temperature sensor &amp; drive)</option>
            </select>
          </Field>

          <Field label="Default chart layout">
            <select class="input" value={cfg.groupBy} onChange={e => up({ groupBy: val(e) as 'device' | 'role' | 'overlay' })}>
              <option value="device">Overview + By device</option>
              <option value="overlay">Single combined rack graph</option>
              <option value="role">Grouped by role (Air / CPU / Drives / Board)</option>
            </select>
          </Field>
        </div>

        <label class="check"><input type="checkbox" checked={cfg.includeDrives !== false} onChange={e => up({ includeDrives: checked(e) })} /> Log &amp; graph every individual physical drive temperature</label>
        <label class="check"><input type="checkbox" checked={!!cfg.includeHidden} onChange={e => up({ includeHidden: checked(e) })} /> Include hidden BMC / secondary sensors in Detail mode by default</label>
        <label class="check"><input type="checkbox" checked={cfg.showThresholds !== false} onChange={e => up({ showThresholds: checked(e) })} /> Draw dashed warning / critical threshold lines on temperature graphs</label>
      </div>

      <div class="box">
        <div class="box-head"><h3>TV dashboard rotation</h3></div>
        <label class="check"><input type="checkbox" checked={cfg.tvCycleBoards !== false} onChange={e => up({ tvCycleBoards: checked(e) })} /> Automatically scroll the TV across selected boards (including the Temperatures line-graph board). Press Play/Pause on the remote at any time to lock on the current page.</label>
        <div class="form-grid" style={{ marginTop: '.6rem' }}>
          <Field label="Seconds per TV page / board" help="Default 25s. Pauses for 30s after any remote button press.">
            <input class="input" type="number" min={5} max={600} value={cfg.tvRotateSec || 25} onInput={e => up({ tvRotateSec: Number(val(e)) || 25 })} />
          </Field>
          <Field label="Boards in TV cycle" help="Checked boards rotate in order on TV displays.">
            <div class="btns">
              {st.boards.map(b => (
                <label key={b.id} class="check" style={{ margin: 0 }}>
                  <input type="checkbox" checked={tvList.has(b.id)} onChange={() => toggleTvBoard(b.id)} />
                  {b.name}
                </label>
              ))}
            </div>
          </Field>
        </div>
      </div>

      <div class="box">
        <div class="box-head">
          <h3>Pin or hide specific sensors</h3>
          <input class="input sm" style={{ maxWidth: '15rem' }} placeholder="Filter by device, label, role…" value={filter} onInput={e => setFilter(val(e))} />
        </div>
        <p class="muted" style={{ marginTop: 0, fontSize: '13px' }}>
          <b>Pin</b> keeps a sensor visible in Simple mode and on the TV overview graph. <b>Hide</b> removes noisy sensors from temperature graphs (they stay logged if you re-enable them later).
        </p>
        {sensors.length === 0 ? <p class="muted">No temperature sensors logged yet — they appear automatically within a minute.</p> : (
          <div class="tbl-wrap" style={{ maxHeight: '22rem', overflowY: 'auto' }}>
            <table class="tbl">
              <thead><tr><th>Device</th><th>Sensor</th><th>Role</th><th>Pin in Simple</th><th>Hide</th></tr></thead>
              <tbody>
                {sensors.map(s => (
                  <tr key={s.key}>
                    <td>{s.deviceName}</td>
                    <td>{s.label}{s.primary ? ' ★' : ''}{s.hidden ? <span class="muted"> (hidden)</span> : null}</td>
                    <td class="muted">{s.role}</td>
                    <td><input type="checkbox" checked={pinned.has(s.key)} onChange={() => togglePin(s.key)} /></td>
                    <td><input type="checkbox" checked={hidden.has(s.key)} onChange={() => toggleHide(s.key)} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div class="btns">
        <button class="btn primary" onClick={save} disabled={a.busy}>Save temperature settings</button>
        <a class="btn" href={`/api/temps/export?hours=${cfg.retentionHours}&format=csv`}><Icon name="arrowdown" />Export {cfg.retentionHours}h CSV</a>
        <a class="btn" href={`/api/temps/export?hours=${cfg.retentionHours}&format=json`}><Icon name="arrowdown" />Export JSON</a>
      </div>
      <Msg m={a.msg} />
    </>
  );
}
