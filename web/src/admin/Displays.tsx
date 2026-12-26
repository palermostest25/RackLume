// SPDX-License-Identifier: MIT
import { useState } from 'preact/hooks';
import { api } from '../api';
import { age } from '../format';
import { Drawer, Field, Msg, useAction, useAdminState, val, type Display } from './common';

export function Displays() {
  const { st, err, reload } = useAdminState(5000);
  const [code, setCode] = useState('');
  const [name, setName] = useState('');
  const [board, setBoard] = useState('');
  const [edit, setEdit] = useState<string | null>(null);
  const a = useAction();
  if (!st) return <p class="muted">{err || 'Loading…'}</p>;
  const displays = st.displays ?? [];
  const pair = (c = code) => a.run(async () => {
    await api.post('/api/admin/displays/pair', { code: c, name, board });
    setCode(''); setName(''); await reload();
    return 'Paired. It connects within a few seconds.';
  });
  const cmd = (id: string, command: string) => a.run(async () => {
    const r = await api.post<{ ok: boolean; note?: string; error?: string; info?: { screenOn?: boolean; currentPage?: string } }>(`/api/admin/displays/${id}/command`, { command });
    if (!r.ok) throw new Error(r.error || 'command failed');
    return r.note ?? `Done. Fully reports screen ${r.info?.screenOn === undefined ? 'unknown' : r.info.screenOn ? 'on' : 'off'}.`;
  });
  const editing = displays.find(d => d.display.id === edit);
  return (
    <>
      <h1>Displays</h1>
      <p class="lead">TVs and kiosks. Open RackLume on the TV’s browser; it shows a pairing code. Enter it here — nothing to type on the TV, and no tokens in URLs. Home Assistant is paired here too, with the code from its setup form.</p>
      <div class="box">
        <div class="box-head"><h3>Pair a display</h3></div>
        {(st.pendingPairs ?? []).length > 0 && (
          <div style={{ marginBottom: '.8rem' }}>
            {st.pendingPairs!.map(p => (
              <div class="btns" key={p.code} style={{ marginBottom: '.3rem' }}>
                <span class="kbd" style={{ fontSize: '15px' }}>{p.code}</span><span class="muted">{p.ip} · {shortUA(p.userAgent)}</span>
                <button class="btn sm primary" onClick={() => pair(p.code)} disabled={a.busy}>Approve</button>
              </div>
            ))}
            <p class="muted" style={{ fontSize: '13px' }}>Only approve codes you can see on your own screen.</p>
          </div>
        )}
        <div class="form-grid">
          <Field label="Code shown on the TV"><input class="input" style={{ textTransform: 'uppercase', letterSpacing: '.2em' }} maxLength={7} value={code} onInput={e => setCode(val(e))} autocomplete="off" /></Field>
          <Field label="Name"><input class="input" placeholder="Living room TV" value={name} onInput={e => setName(val(e))} /></Field>
          <Field label="Board"><select class="input" value={board} onChange={e => setBoard(val(e))}><option value="">Default</option>{st.boards.map(b => <option key={b.id} value={b.id}>{b.name}</option>)}</select></Field>
        </div>
        <button class="btn primary" disabled={code.replace(/\s/g, '').length < 6 || a.busy} onClick={() => pair()}>Pair</button>
      </div>
      <Msg m={a.msg} />
      <div class="box tbl-wrap">
        {displays.length === 0 ? <p class="muted">No displays paired yet.</p> : (
          <table class="tbl"><thead><tr><th>Name</th><th>Board</th><th>Connection</th><th>Device</th><th>Controls</th></tr></thead><tbody>
            {displays.map(({ display: d, online }) => (
              <tr key={d.id}>
                <td><b>{d.name}</b></td>
                <td>{st.boards.find(b => b.id === d.board)?.name ?? 'Default'}</td>
                <td class={online ? 'st-ok' : 'st-stale'}>{online ? 'Connected' : d.lastSeen.startsWith('0001') ? 'Never connected' : `Last seen ${age(d.lastSeen)}`}</td>
                <td class="muted" style={{ fontSize: '12px' }}>{d.lastIp} · {shortUA(d.userAgent)}</td>
                <td><div class="btns">
                  {shortUA(d.userAgent) !== 'Home Assistant' && <>
                    <button class="btn sm" onClick={() => cmd(d.id, 'identify')}>Identify</button>
                    <button class="btn sm" onClick={() => cmd(d.id, 'prev')}>◀</button>
                    <button class="btn sm" onClick={() => cmd(d.id, 'next')}>▶</button>
                    <button class="btn sm" onClick={() => cmd(d.id, 'reload')}>Reload</button>
                  </>}
                  <button class="btn sm" onClick={() => setEdit(d.id)}>Settings</button>
                </div></td>
              </tr>
            ))}
          </tbody></table>
        )}
      </div>
      {editing && <DisplayDrawer d={editing.display} pwSet={editing.fullyPasswordSet} boards={st.boards.map(b => ({ id: b.id, name: b.name }))} onClose={() => setEdit(null)} onSaved={reload} onCmd={cmd} />}
    </>
  );
}

function shortUA(ua?: string) {
  if (!ua) return 'unknown browser';
  if (/^HomeAssistant/.test(ua)) return 'Home Assistant';
  if (/Fully/i.test(ua)) return 'Fully Kiosk';
  if (/Tizen/i.test(ua)) return 'Samsung Tizen';
  if (/Web0S|webOS/i.test(ua)) return 'LG webOS';
  if (/Android/i.test(ua)) return 'Android';
  if (/CrKey/i.test(ua)) return 'Chromecast';
  if (/iPhone|iPad/i.test(ua)) return 'iOS';
  if (/Firefox/i.test(ua)) return 'Firefox';
  if (/Chrome/i.test(ua)) return 'Chrome';
  if (/Safari/i.test(ua)) return 'Safari';
  return ua.slice(0, 30);
}

function DisplayDrawer({ d, pwSet, boards, onClose, onSaved, onCmd }: { d: Display; pwSet: boolean; boards: { id: string; name: string }[]; onClose: () => void; onSaved: () => void; onCmd: (id: string, c: string) => void }) {
  const [name, setName] = useState(d.name);
  const [board, setBoard] = useState(d.board);
  const [fully, setFully] = useState(d.fullyUrl ?? '');
  const [pw, setPw] = useState<string | null>(null);
  const [shot, setShot] = useState<string | null>(null);
  const a = useAction();
  const save = () => a.run(async () => { await api.put(`/api/admin/displays/${d.id}`, { name, board, fullyUrl: fully, fullyPassword: pw ?? undefined }); setPw(null); onSaved(); return 'Saved.'; });
  const del = () => { if (confirm(`Unpair "${d.name}"? It will return to the pairing screen.`)) a.run(async () => { await api.del(`/api/admin/displays/${d.id}`); onSaved(); onClose(); }); };
  const screenshot = () => a.run(async () => {
    const r = await fetch(`/api/admin/displays/${d.id}/screenshot`, { credentials: 'same-origin' });
    if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
    setShot(URL.createObjectURL(await r.blob()));
  });
  return (
    <Drawer title={d.name} onClose={onClose}>
      <Field label="Name"><input class="input" value={name} onInput={e => setName(val(e))} /></Field>
      <Field label="Board"><select class="input" value={board} onChange={e => setBoard(val(e))}><option value="">Default</option>{boards.map(b => <option key={b.id} value={b.id}>{b.name}</option>)}</select></Field>
      <h3>Fully Kiosk remote admin (optional)</h3>
      <p class="muted" style={{ fontSize: '13px' }}>Enables screen on/off, bring-to-front and screenshots. In Fully: Settings → Remote Administration → enable, set a password. Use the tablet’s LAN address, e.g. <span class="kbd">http://192.0.2.50:2323</span>.</p>
      <Field label="Fully URL"><input class="input" placeholder="http://tv.lan:2323" value={fully} onInput={e => setFully(val(e))} /></Field>
      <Field label="Fully remote admin password" help={pwSet ? 'Stored encrypted. Leave blank to keep.' : undefined}><input class="input" type="password" autocomplete="new-password" placeholder={pwSet ? '•••••••• (unchanged)' : ''} value={pw ?? ''} onInput={e => setPw(val(e))} /></Field>
      <div class="btns">
        <button class="btn primary" onClick={save} disabled={a.busy}>Save</button>
        <button class="btn danger" onClick={del} disabled={a.busy}>Unpair</button>
      </div>
      {d.fullyUrl && (
        <>
          <h3>Fully commands</h3>
          <div class="btns">
            <button class="btn sm" onClick={() => onCmd(d.id, 'info')}>Status</button>
            <button class="btn sm" onClick={() => onCmd(d.id, 'screenOn')}>Screen on</button>
            <button class="btn sm" onClick={() => onCmd(d.id, 'screenOff')}>Screen off</button>
            <button class="btn sm" onClick={() => onCmd(d.id, 'foreground')}>Bring to front</button>
            <button class="btn sm" onClick={() => onCmd(d.id, 'loadStart')}>Load start URL</button>
            <button class="btn sm" onClick={screenshot}>Screenshot</button>
          </div>
        </>
      )}
      <Msg m={a.msg} />
      {shot && <img src={shot} alt={`Screenshot of ${d.name}`} style={{ width: '100%', marginTop: '1rem', borderRadius: '.5rem' }} />}
    </Drawer>
  );
}
