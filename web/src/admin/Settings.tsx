// SPDX-License-Identifier: MIT
import { useEffect, useState } from 'preact/hooks';
import { api } from '../api';
import { Field, Msg, checked, downloadJSON, pickJSON, useAction, useAdminState, val, type Notifications, type Settings } from './common';

export function SettingsPage() {
  const { st, err, reload } = useAdminState();
  const [s, setS] = useState<Settings | null>(null);
  const a = useAction();
  const pwA = useAction();
  const io = useAction();
  const [pw, setPw] = useState({ current: '', new: '', confirm: '' });
  useEffect(() => { if (st) setS({ ...st.settings }); }, [st]);
  if (!st || !s) return <p class="muted">{err || 'Loading…'}</p>;
  const up = (p: Partial<Settings>) => setS({ ...s, ...p });
  const save = () => a.run(async () => { await api.put('/api/admin/settings', s); await reload(); return 'Settings saved.'; });
  const changePw = () => pwA.run(async () => {
    if (pw.new !== pw.confirm) throw new Error('New passwords do not match');
    await api.post('/api/admin/password', { current: pw.current, new: pw.new });
    setPw({ current: '', new: '', confirm: '' });
    return 'Password changed. Other admin sessions were signed out.';
  });
  return (
    <>
      <h1>Settings</h1>
      <div class="box">
        <div class="form-grid">
          <Field label="Site name"><input class="input" value={s.siteName} onInput={e => up({ siteName: val(e) })} /></Field>
          <Field label="Theme" help="Wallboards on paired TVs always use the dark theme."><select class="input" value={s.theme} onChange={e => up({ theme: val(e) })}>
            <option value="dark">Dark</option><option value="light">Light</option><option value="auto">Follow system</option></select></Field>
          <Field label="Temperature unit"><select class="input" value={s.tempUnit} onChange={e => up({ tempUnit: val(e) as 'C' | 'F' })}><option value="C">°C</option><option value="F">°F</option></select></Field>
          <Field label="Default board"><select class="input" value={s.defaultBoard} onChange={e => up({ defaultBoard: val(e) })}>{st.boards.map(b => <option key={b.id} value={b.id}>{b.name}</option>)}</select></Field>
          <Field label="Demo data" help="Automatic shows labelled DEMO devices only while no integration has data. Never mixed with real devices.">
            <select class="input" value={s.demoMode} onChange={e => up({ demoMode: val(e) })}><option value="auto">Automatic</option><option value="on">Always (demo only)</option><option value="off">Never</option></select></Field>
          <Field label="Mark stale after (seconds)" help="0 = 3× each source’s poll interval (minimum 60 s)."><input class="input" type="number" min={0} value={s.staleAfterSec} onInput={e => up({ staleAfterSec: Number(val(e)) || 0 })} /></Field>
          <Field label="Mark offline after (seconds)" help="Default 600."><input class="input" type="number" min={0} value={s.offlineAfterSec} onInput={e => up({ offlineAfterSec: Number(val(e)) || 0 })} /></Field>
          <Field label="Pulse link for “Open in Pulse”" help="Browser-reachable Pulse URL, optional."><input class="input" placeholder="http://pulse.lan:7655" value={s.pulsePublicUrl ?? ''} onInput={e => up({ pulsePublicUrl: val(e) })} /></Field>
        </div>
        <label class="check"><input type="checkbox" checked={s.clock24h} onChange={e => up({ clock24h: checked(e) })} /> 24-hour clock</label>
        <label class="check"><input type="checkbox" checked={s.publicView} onChange={e => up({ publicView: checked(e) })} /> Public read-only view: anyone who can reach RackLume can see the wallboard without pairing. Leave off unless RackLume is only reachable on a trusted LAN.</label>
        <button class="btn primary" onClick={save} disabled={a.busy}>Save settings</button>
        <Msg m={a.msg} />
      </div>

      <h2>Administrator password</h2>
      <div class="box">
        <p class="muted" style={{ marginTop: 0 }}>Signed in as <b>{st.admin.username}</b>.</p>
        <div class="form-grid">
          <Field label="Current password"><input class="input" type="password" autocomplete="current-password" value={pw.current} onInput={e => setPw({ ...pw, current: val(e) })} /></Field>
          <Field label="New password (10+ characters)"><input class="input" type="password" autocomplete="new-password" value={pw.new} onInput={e => setPw({ ...pw, new: val(e) })} /></Field>
          <Field label="Confirm new password"><input class="input" type="password" autocomplete="new-password" value={pw.confirm} onInput={e => setPw({ ...pw, confirm: val(e) })} /></Field>
        </div>
        <button class="btn" onClick={changePw} disabled={pwA.busy || !pw.new}>Change password</button>
        <Msg m={pwA.msg} />
      </div>

      <h2>Backup</h2>
      <div class="box">
        <p class="muted" style={{ marginTop: 0 }}>Exports settings, integrations (without passwords or tokens), boards, device customisations and notification settings. For a full backup including secrets, back up the RackLume data volume.</p>
        <div class="btns">
          <button class="btn" onClick={() => io.run(async () => { downloadJSON(`racklume-config-${new Date().toISOString().slice(0, 10)}.json`, await api.get('/api/admin/export')); })}>Export configuration</button>
          <button class="btn" onClick={() => io.run(async () => {
            const data = await pickJSON();
            if (!confirm('Importing replaces the sections contained in the file. Continue?')) return;
            const r = await api.post<{ note?: string }>('/api/admin/import', data); await reload(); return 'Imported. ' + (r.note ?? '');
          })}>Import configuration</button>
        </div>
        <Msg m={io.msg} />
      </div>
    </>
  );
}

export function NotificationsPage() {
  const { st, err, reload } = useAdminState();
  const [n, setN] = useState<Notifications | null>(null);
  const [tok, setTok] = useState<{ ntfyToken?: string; webhookAuth?: string }>({});
  const a = useAction();
  useEffect(() => { if (st) setN({ ...st.notifications }); }, [st]);
  if (!st || !n) return <p class="muted">{err || 'Loading…'}</p>;
  const up = (p: Partial<Notifications>) => setN({ ...n, ...p });
  const save = () => a.run(async () => { await api.put('/api/admin/notifications', { ...n, ...tok }); setTok({}); await reload(); return 'Saved.'; });
  const test = () => a.run(async () => { const r = await api.post<{ ok: boolean; error?: string }>('/api/admin/notifications/test'); if (!r.ok) throw new Error(r.error); return 'Test notification sent.'; });
  return (
    <>
      <h1>Notifications</h1>
      <p class="lead">Pulse already alerts on the hosts it monitors. By default RackLume only notifies for devices from its own adapters (UPS, switches, BMCs, sensors), so you don’t get duplicates.</p>
      <div class="box">
        <label class="check"><input type="checkbox" checked={n.enabled} onChange={e => up({ enabled: checked(e) })} /> Send notifications</label>
        <div class="form-grid">
          <Field label="ntfy topic URL" help="e.g. https://ntfy.sh/your-private-topic or your own ntfy server."><input class="input" placeholder="https://ntfy.example/racklume" value={n.ntfyUrl ?? ''} onInput={e => up({ ntfyUrl: val(e) })} /></Field>
          <Field label="ntfy access token (optional)" help={st.notifySecrets.ntfyToken ? 'Stored encrypted. Leave blank to keep.' : undefined}>
            <input class="input" type="password" autocomplete="new-password" placeholder={st.notifySecrets.ntfyToken ? '•••••••• (unchanged)' : ''} value={tok.ntfyToken ?? ''} onInput={e => setTok({ ...tok, ntfyToken: val(e) })} /></Field>
          <Field label="Webhook URL" help="Receives JSON: event, device, severity, text, at."><input class="input" placeholder="https://hooks.example/racklume" value={n.webhookUrl ?? ''} onInput={e => up({ webhookUrl: val(e) })} /></Field>
          <Field label="Webhook Authorization header (optional)" help={st.notifySecrets.webhookAuth ? 'Stored encrypted. Leave blank to keep.' : undefined}>
            <input class="input" type="password" autocomplete="new-password" placeholder={st.notifySecrets.webhookAuth ? '•••••••• (unchanged)' : 'Bearer …'} value={tok.webhookAuth ?? ''} onInput={e => setTok({ ...tok, webhookAuth: val(e) })} /></Field>
          <Field label="Which devices"><select class="input" value={n.scope} onChange={e => up({ scope: val(e) })}><option value="adapters">RackLume adapters only (recommended)</option><option value="all">All devices, including Pulse hosts</option></select></Field>
          <Field label="Minimum severity"><select class="input" value={n.minSeverity} onChange={e => up({ minSeverity: val(e) })}><option value="warning">Warning and critical</option><option value="critical">Critical only</option></select></Field>
          <Field label="Wait before alerting (seconds)" help="Problem must persist this long."><input class="input" type="number" min={0} value={n.debounceSec} onInput={e => up({ debounceSec: Number(val(e)) || 0 })} /></Field>
          <Field label="Repeat at most every (seconds)"><input class="input" type="number" min={0} value={n.cooldownSec} onInput={e => up({ cooldownSec: Number(val(e)) || 0 })} /></Field>
        </div>
        <label class="check"><input type="checkbox" checked={n.recovery} onChange={e => up({ recovery: checked(e) })} /> Notify when a device recovers</label>
        <div class="btns"><button class="btn primary" onClick={save} disabled={a.busy}>Save</button><button class="btn" onClick={test} disabled={a.busy}>Send test</button></div>
        <Msg m={a.msg} />
      </div>
    </>
  );
}
