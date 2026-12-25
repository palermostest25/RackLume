// SPDX-License-Identifier: MIT
// "Add a server", rack layout, tool links and the Google TV app.
import { useEffect, useMemo, useState } from 'preact/hooks';
import { api } from '../api';
import { Icon } from '../icons';
import { age } from '../format';
import type { CardDevice, Link, Rack, RackSlot } from '../types';
import { RackView } from '../wall/Rack';
import { Field, Msg, checked, num, useAction, useAdminState, val } from './common';

function Copy({ text }: { text: string }) {
  const [ok, setOk] = useState(false);
  const copy = async () => {
    try { await navigator.clipboard.writeText(text); }
    catch {
      const t = document.createElement('textarea'); t.value = text; document.body.appendChild(t); t.select();
      document.execCommand('copy'); t.remove();
    }
    setOk(true); setTimeout(() => setOk(false), 1500);
  };
  return <button class="btn" onClick={copy} type="button"><Icon name={ok ? 'ok' : 'copy'} />{ok ? 'Copied' : 'Copy'}</button>;
}

/* ---------------- Add a server ---------------- */

export function AddServer() {
  const { st, err, reload } = useAdminState(5000);
  const [name, setName] = useState('');
  const [kind, setKind] = useState('server');
  const [docker, setDocker] = useState(false);
  const [rackId, setRackId] = useState('');
  const [u, setU] = useState<number | undefined>(undefined);
  const [height, setHeight] = useState(1);
  const [result, setResult] = useState<{ command: string; code: string; expiresAt: string; hostname: string } | null>(null);
  const [pulseUrl, setPulseUrl] = useState<string | null>(null);
  const [token, setToken] = useState('');
  const a = useAction();
  const b = useAction();
  if (!st) return <p class="muted">{err || 'Loading…'}</p>;
  const agent = st.agent ?? { pulseUrl: '', tokenSet: false, ready: false };
  const racks = st.racks ?? [];
  const enr = st.enrollments ?? [];
  const create = () => a.run(async () => {
    const r = await api.post<{ command: string; code: string; expiresAt: string; hostname: string }>('/api/admin/enrollments',
      { name, kind, docker, rackId: rackId || racks[0]?.id || '', u: u ?? 0, height });
    setResult(r);
    await reload();
  });
  const saveAgent = () => b.run(async () => {
    await api.put('/api/admin/agent', { pulseUrl: pulseUrl ?? agent.pulseUrl, ...(token ? { token } : {}) });
    setToken(''); setPulseUrl(null);
    await reload();
    return 'Saved.';
  });
  return (
    <>
      <h1>Add a server</h1>
      <p class="lead">Name the machine, copy one command, paste it into a root shell on that machine. It installs the Pulse agent (read-only monitoring), reports temperatures, disks, VMs and Docker containers, and appears on the wallboard under the name you chose — usually within 30 seconds.</p>

      {!agent.ready && <div class="msg info">First, tell RackLume where agents should report (below). This is a one-time step.</div>}

      <div class="two">
        <div class="box">
          <div class="box-head"><h3>New server</h3></div>
          <Field label="Display name" help="Shown on the wallboard. The machine's hostname is set to match.">
            <input class="input" value={name} placeholder="e.g. Backup NAS" maxLength={60} onInput={e => setName(val(e))} />
          </Field>
          <Field label="What is it?">
            <select class="input" value={kind} onChange={e => { setKind(val(e)); if (val(e) === 'docker') setDocker(true); }}>
              <option value="server">Linux server</option>
              <option value="proxmox">Proxmox VE host</option>
              <option value="docker">Docker host</option>
              <option value="storage">NAS / storage server</option>
            </select>
          </Field>
          <label class="check"><input type="checkbox" checked={docker} onChange={e => setDocker(checked(e))} /> Monitor Docker containers (health, restarts, stopped containers)</label>
          {racks.length > 0 && (
            <div class="form-grid">
              <Field label="Rack (optional)">
                <select class="input" value={rackId} onChange={e => setRackId(val(e))}>
                  {racks.map(r => <option key={r.id} value={r.id}>{r.name}</option>)}
                </select>
              </Field>
              <Field label="Bottom U" help="Leave empty if it is not in a rack.">
                <input class="input" type="number" min={1} max={60} value={u ?? ''} onInput={e => setU(num(e))} />
              </Field>
              <Field label="Height (U)">
                <input class="input" type="number" min={1} max={10} value={height} onInput={e => setHeight(num(e) ?? 1)} />
              </Field>
            </div>
          )}
          <div class="btns"><button class="btn primary" disabled={a.busy || !name.trim() || !agent.ready} onClick={create}><Icon name="plus" />Create install command</button></div>
          <Msg m={a.msg} />
          {result && (
            <div style={{ marginTop: '1rem' }}>
              <ol class="steps">
                <li>On <b>{name || result.hostname}</b>, open a shell as root (or a user with sudo).</li>
                <li>Paste and run:
                  <div class="code" style={{ marginTop: '.5rem' }}><pre>{result.command}</pre><Copy text={result.command} /></div>
                </li>
                <li>Watch for it below — the status changes to <b>used</b> when the machine has enrolled.</li>
              </ol>
              <p class="muted" style={{ fontSize: '13px' }}>The command contains a one-time code (<span class="kbd">{result.code}</span>) valid until {new Date(result.expiresAt).toLocaleTimeString()}. It can only be used once and never contains a password or token.</p>
            </div>
          )}
        </div>

        <div class="box">
          <div class="box-head"><h3>Agent settings</h3>{agent.ready ? <span class="tag-st ok"><Icon name="ok" />ready</span> : <span class="tag-st warning">not set</span>}</div>
          <Field label="Pulse URL reachable from your servers" help="Where the agent sends data, e.g. http://192.168.1.50:7655. Must be reachable from the machines you add.">
            <input class="input" value={pulseUrl ?? agent.pulseUrl ?? ''} onInput={e => setPulseUrl(val(e))} placeholder="http://pulse-host:7655" />
          </Field>
          <Field label="Pulse agent token" help={<>In Pulse: Settings → Security → API tokens → new token with scopes <span class="kbd">agent:report</span>, <span class="kbd">agent:config:read</span> and <span class="kbd">docker:report</span>. Stored encrypted; handed to enrolling machines only.</>}>
            <input class="input" type="password" value={token} onInput={e => setToken(val(e))} placeholder={agent.tokenSet ? '•••••••• (saved — type to replace)' : 'paste token'} autocomplete="off" />
          </Field>
          <div class="btns"><button class="btn" disabled={b.busy} onClick={saveAgent}>Save agent settings</button></div>
          <Msg m={b.msg} />
        </div>
      </div>

      <h2>Recent enrollments</h2>
      {enr.length === 0 ? <p class="muted">None yet.</p> : (
        <div class="box tbl-wrap"><table class="tbl"><thead><tr><th>Name</th><th>Hostname</th><th>Type</th><th>Status</th><th>Created</th><th /></tr></thead><tbody>
          {enr.map(e => (
            <tr key={e.id}>
              <td><b>{e.name}</b></td><td class="num">{e.hostname}</td><td>{e.kind}</td>
              <td class={e.state === 'used' ? 'st-ok' : e.state === 'expired' ? 'muted' : 'st-warning'}>{e.state}{e.state === 'used' && e.usedFrom ? ` from ${e.usedFrom}` : ''}</td>
              <td>{age(e.createdAt)}</td>
              <td>{e.state !== 'used' && <button class="btn sm danger" onClick={() => api.del(`/api/admin/enrollments/${e.id}`).then(reload)}>Revoke</button>}</td>
            </tr>
          ))}
        </tbody></table></div>
      )}
      <h2>Other equipment</h2>
      <p class="muted">Switches, routers, UPSes, BMCs (iLO/iDRAC), TrueNAS, UniFi and web services are added under <b>Integrations</b> — they are read over their own APIs, nothing is installed on them.</p>
    </>
  );
}

/* ---------------- Rack editor ---------------- */

const STYLES = ['server', 'storage', 'switch', 'router', 'ups', 'pdu', 'patch', 'shelf', 'blank', 'other'];

export function RackEditor() {
  const { st, err, reload } = useAdminState(15000);
  const [racks, setRacks] = useState<Rack[] | null>(null);
  const [sel, setSel] = useState(0);
  const a = useAction();
  useEffect(() => { if (st && racks === null) setRacks(JSON.parse(JSON.stringify(st.racks ?? []))); }, [st]);
  const devs = useMemo(() => (st?.devices ?? []).filter(d => d.state === 'visible').map(d => d.device as CardDevice), [st]);
  const byId = useMemo(() => new Map(devs.map(d => [d.id, d] as const)), [devs]);
  if (!st || !racks) return <p class="muted">{err || 'Loading…'}</p>;
  const rk = racks[sel] ?? racks[0];
  const set = (fn: (r: Rack) => void) => { const n = JSON.parse(JSON.stringify(racks)) as Rack[]; fn(n[sel]); setRacks(n); };
  const slots = rk ? [...(rk.slots ?? [])].sort((x, y) => y.u - x.u) : [];
  const placed = new Set(slots.map(s => s.deviceId));
  const freeU = () => {
    const used = new Set<number>();
    for (const s of rk.slots ?? []) for (let i = 0; i < s.height; i++) used.add(s.u + i);
    for (let u2 = rk.units; u2 >= 1; u2--) if (!used.has(u2)) return u2;
    return 1;
  };
  const save = () => a.run(async () => { await api.put('/api/admin/racks', racks); await reload(); return 'Rack saved. The Rack board updates immediately.'; });
  const upd = (id: string, patch: Partial<RackSlot>) => set(r => { r.slots = (r.slots ?? []).map(s => s.id === id ? { ...s, ...patch } : s); });
  return (
    <>
      <h1>Rack</h1>
      <p class="lead">Lay out your rack once; the <b>Rack</b> board then draws it with live status lights, temperatures, drive-bay heat and switch port lights. Unmonitored items (patch panels, shelves) can be added by label.</p>
      {racks.length > 1 && <div class="btns" style={{ marginBottom: '.8rem' }}>{racks.map((r, i) => <button key={r.id} class={`btn sm ${i === sel ? 'primary' : ''}`} onClick={() => setSel(i)}>{r.name}</button>)}</div>}
      {rk && (
        <div class="rk-ed">
          <div style={{ height: `${Math.max(24, rk.units) * 1.9}rem` }}>
            <RackView rack={rk} devices={byId} unit={st.settings.tempUnit} onOpen={() => {}} />
          </div>
          <div>
            <div class="box">
              <div class="form-grid">
                <Field label="Rack name"><input class="input" value={rk.name} onInput={e => set(r => { r.name = val(e); })} /></Field>
                <Field label="Height (U)"><input class="input" type="number" min={1} max={60} value={rk.units} onInput={e => set(r => { r.units = num(e) ?? 24; })} /></Field>
              </div>
            </div>
            <div class="box tbl-wrap">
              <table class="tbl">
                <thead><tr><th>Item</th><th>Look</th><th>Bottom U</th><th>Height</th><th /></tr></thead>
                <tbody>
                  {slots.map(s => (
                    <tr key={s.id}>
                      <td>
                        <select class="input" value={s.deviceId ?? ''} onChange={e => upd(s.id, { deviceId: val(e) || undefined })}>
                          <option value="">— label only —</option>
                          {s.deviceId?.startsWith('host:') && <option value={s.deviceId}>{s.deviceId.slice(5)} (waiting to enroll)</option>}
                          {devs.filter(d => !placed.has(d.id) || d.id === s.deviceId).map(d => <option key={d.id} value={d.id}>{d.name}</option>)}
                        </select>
                        {!s.deviceId && <input class="input" style={{ marginTop: '.3rem' }} placeholder="Label (e.g. Patch panel)" value={s.label ?? ''} onInput={e => upd(s.id, { label: val(e) })} />}
                      </td>
                      <td><select class="input" value={s.style ?? ''} onChange={e => upd(s.id, { style: val(e) })}><option value="">auto</option>{STYLES.map(x => <option key={x} value={x}>{x}</option>)}</select></td>
                      <td><input class="input" style={{ width: '5rem' }} type="number" min={1} max={rk.units} value={s.u} onInput={e => upd(s.id, { u: num(e) ?? 1 })} /></td>
                      <td><input class="input" style={{ width: '4.5rem' }} type="number" min={1} max={10} value={s.height} onInput={e => upd(s.id, { height: num(e) ?? 1 })} /></td>
                      <td><button class="btn sm danger" onClick={() => set(r => { r.slots = (r.slots ?? []).filter(x => x.id !== s.id); })}>Remove</button></td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <div class="btns" style={{ marginTop: '.7rem' }}>
                <button class="btn" onClick={() => set(r => { r.slots = [...(r.slots ?? []), { id: `slot${Date.now().toString(36)}`, deviceId: devs.find(d => !placed.has(d.id) && d.kind !== 'service')?.id, u: freeU(), height: 1, style: '' }]; })}><Icon name="plus" />Add device</button>
                <button class="btn" onClick={() => set(r => { r.slots = [...(r.slots ?? []), { id: `slot${Date.now().toString(36)}`, label: 'Patch panel', u: freeU(), height: 1, style: 'patch' }]; })}><Icon name="plus" />Add label</button>
                <span style={{ flex: 1 }} />
                <button class="btn primary" disabled={a.busy} onClick={save}>Save rack</button>
              </div>
              <Msg m={a.msg} />
            </div>
          </div>
        </div>
      )}
    </>
  );
}

/* ---------------- Links ---------------- */

export function LinksEditor() {
  const { st, err, reload } = useAdminState();
  const [links, setLinks] = useState<Link[] | null>(null);
  const a = useAction();
  useEffect(() => { if (st && links === null) setLinks(st.links ?? []); }, [st]);
  if (!st || !links) return <p class="muted">{err || 'Loading…'}</p>;
  const save = () => a.run(async () => { await api.put('/api/admin/links', links.filter(l => l.label.trim() || l.url.trim())); await reload(); return 'Saved.'; });
  return (
    <>
      <h1>Links</h1>
      <p class="lead">Shortcuts to your tools (Pulse, Checkmk, Proxmox, TrueNAS…). They appear in the wallboard header for signed-in administrators on desktop and phone — never on TV displays.</p>
      <div class="box">
        {links.map((l, i) => (
          <div class="btns" key={i} style={{ marginBottom: '.4rem', flexWrap: 'nowrap' }}>
            <input class="input" style={{ maxWidth: '14rem' }} placeholder="Label" value={l.label} onInput={e => setLinks(links.map((x, j) => j === i ? { ...x, label: val(e) } : x))} />
            <input class="input" placeholder="https://…" value={l.url} onInput={e => setLinks(links.map((x, j) => j === i ? { ...x, url: val(e) } : x))} />
            <a class="btn sm" href={l.url} target="_blank" rel="noreferrer"><Icon name="external" /></a>
            <button class="btn sm danger" onClick={() => setLinks(links.filter((_, j) => j !== i))}>Remove</button>
          </div>
        ))}
        <div class="btns" style={{ marginTop: '.6rem' }}>
          <button class="btn" onClick={() => setLinks([...links, { label: '', url: '' }])}><Icon name="plus" />Add link</button>
          <span style={{ flex: 1 }} />
          <button class="btn primary" disabled={a.busy} onClick={save}>Save links</button>
        </div>
        <Msg m={a.msg} />
      </div>
    </>
  );
}

/* ---------------- Google TV app ---------------- */

export function TVApp() {
  const { st, err } = useAdminState();
  if (!st) return <p class="muted">{err || 'Loading…'}</p>;
  const base = location.origin;
  const tv = st.tv;
  return (
    <>
      <h1>Google TV app</h1>
      <p class="lead">A small native app for Google TV / Android TV: full-screen, keeps the screen on, starts by itself when the TV turns on, finds RackLume on your network, and is driven entirely with the remote (D-pad moves between tiles, OK opens details, Back closes, ◀ ▶ at the edges change pages and boards).</p>
      <div class="two">
        <div class="box">
          <div class="box-head"><h3>Install</h3>{tv ? <span class="tag-st ok"><Icon name="ok" />{tv.versionName || 'available'}</span> : <span class="tag-st warning">APK not published on this server</span>}</div>
          <ol class="steps">
            <li>On the TV, install <b>Downloader</b> (by AFTVnews) from the Play Store, and allow it to install unknown apps (Settings → Apps → Security & restrictions).</li>
            <li>In Downloader, open <span class="kbd">{base}/tv</span> and choose <b>Download</b>, then <b>Install</b>.</li>
            <li>Open <b>RackLume</b> from the Apps row. It finds this server automatically (or type <span class="kbd">{base.replace(/^https?:\/\//, '')}</span>).</li>
            <li>A six-character code appears. Approve it under <a href="/admin/displays">Displays</a>.</li>
            <li>When asked, allow <b>Display over other apps</b>. That lets the wall come back by itself when the TV wakes or restarts.</li>
          </ol>
          <p class="muted" style={{ fontSize: '12px' }}>No permission screen on your TV? Turn on network debugging and run <span class="kbd">adb shell appops set app.racklume.tv SYSTEM_ALERT_WINDOW allow</span> once. The TV sleeps on its own schedule; wake it with the remote and the wall comes back. To keep it on all the time, choose Keep the screen on in the app menu (Back on the wall).</p>
          {tv && <div class="btns"><a class="btn" href="/tv/racklume-tv.apk"><Icon name="arrowdown" />Download APK ({Math.round((tv.size ?? 0) / 1024)} KiB)</a><span class="muted num" style={{ fontSize: '12px' }}>SHA-256 {tv.sha256?.slice(0, 16)}…</span></div>}
        </div>
        <div class="box">
          <div class="box-head"><h3>Remote control</h3></div>
          <table class="tbl"><tbody>
            <tr><td><span class="kbd">◀ ▲ ▼ ▶</span></td><td>Move between tiles; at the left/right edge, previous/next page, then board</td></tr>
            <tr><td><span class="kbd">OK</span></td><td>Open the device: every sensor, drive, container, 30-minute history</td></tr>
            <tr><td><span class="kbd">Back</span></td><td>Close details; press again to hide the focus ring</td></tr>
            <tr><td><span class="kbd">1</span>–<span class="kbd">9</span></td><td>Jump to board 1–9</td></tr>
            <tr><td><span class="kbd">CH+ / CH−</span></td><td>Next / previous page</td></tr>
            <tr><td><span class="kbd">⏯</span></td><td>Pause / resume page rotation</td></tr>
            <tr><td><span class="kbd">Back</span> on the wall</td><td>App menu: reload, change server, come back on wake, keep the screen on, check for updates</td></tr>
          </tbody></table>
        </div>
      </div>
    </>
  );
}

/* ---------------- Mobile apps ---------------- */

export function MobileApp() {
  const { st, err } = useAdminState();
  if (!st) return <p class="muted">{err || 'Loading…'}</p>;
  const base = location.origin;
  const mob = st.mobile;
  return (
    <>
      <h1>Mobile apps</h1>
      <p class="lead">Native iOS (SwiftUI) and Android phone apps with live SSE updates, thermal strip, rack elevation, device details, sparklines, and LAN auto-discovery.</p>
      <div class="two">
        <div class="box">
          <div class="box-head"><h3>Android</h3>{mob && mob.size ? <span class="tag-st ok"><Icon name="ok" />{mob.versionName || 'available'}</span> : <span class="tag-st warning">APK not published on this server</span>}</div>
          <ol class="steps">
            <li>On your phone, open <span class="kbd">{base}/mobile</span> and tap <b>Download Android APK</b>.</li>
            <li>Install the APK (allow your browser to install unknown apps if prompted).</li>
            <li>Open <b>RackLume</b>: it scans Wi-Fi for your server automatically, or enter <span class="kbd">{base.replace(/^https?:\/\//, '')}</span>.</li>
            <li>Sign in as administrator, or tap <b>Pair as display</b> and approve the code under <a href="/admin/displays">Displays</a>.</li>
          </ol>
          {mob && mob.size ? (
            <div class="btns">
              <a class="btn" href="/mobile/racklume-mobile.apk"><Icon name="arrowdown" />Download APK ({Math.round(mob.size / 1024)} KiB)</a>
              {mob.sha256 && <span class="muted num" style={{ fontSize: '12px' }}>SHA-256 {mob.sha256.slice(0, 16)}…</span>}
            </div>
          ) : null}
        </div>
        <div class="box">
          <div class="box-head"><h3>iPhone / iPad (iOS)</h3>{mob?.ios?.size ? <span class="tag-st ok"><Icon name="ok" />{mob.ios.versionName || 'available'}</span> : <span class="tag-st info">Xcode / AltStore</span>}</div>
          <ol class="steps">
            <li>{mob?.ios?.size ? <>Download the unsigned <b>racklume-ios.ipa</b> below and sideload with <b>AltStore</b>, <b>SideStore</b>, or <b>Sideloadly</b>.</> : <>Open <span class="kbd">ios/RackLume.xcodeproj</span> in Xcode on macOS, pick your iPhone and Apple ID signing team, and press <b>Run</b>.</>}</li>
            <li>Allow <b>Local Network</b> access when asked so RackLume discovers your server on Wi-Fi.</li>
            <li>Sign in with your administrator password or pair as a display under <a href="/admin/displays">Displays</a>.</li>
          </ol>
          {mob?.ios?.size ? (
            <div class="btns">
              <a class="btn" href="/mobile/racklume-ios.ipa"><Icon name="arrowdown" />Download IPA ({Math.round(mob.ios.size / 1024)} KiB)</a>
              {mob.ios.sha256 && <span class="muted num" style={{ fontSize: '12px' }}>SHA-256 {mob.ios.sha256.slice(0, 16)}…</span>}
            </div>
          ) : null}
        </div>
      </div>
    </>
  );
}
