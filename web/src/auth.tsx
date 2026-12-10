// SPDX-License-Identifier: MIT
import { useState } from 'preact/hooks';
import { api } from './api';
import { Brand } from './wall/Wallboard';

export function Login({ onDone }: { onDone: () => void }) {
  const [u, setU] = useState('admin');
  const [p, setP] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const submit = async (e: Event) => {
    e.preventDefault();
    setBusy(true);
    try { await api.post('/api/login', { username: u, password: p }); onDone(); } catch (x: any) { setErr(x.message); } finally { setBusy(false); }
  };
  document.documentElement.classList.remove('wall');
  return (
    <div class="center">
      <form class="authbox" onSubmit={submit}>
        <h1><Brand /></h1>
        <label class="field"><span>Username</span><input class="input" autocomplete="username" value={u} onInput={e => setU((e.target as HTMLInputElement).value)} /></label>
        <label class="field"><span>Password</span><input class="input" type="password" autocomplete="current-password" value={p} onInput={e => setP((e.target as HTMLInputElement).value)} autofocus /></label>
        {err && <div class="msg err">{err}</div>}
        <button class="btn primary" disabled={busy}>Sign in</button>
        <p class="muted" style={{ fontSize: '13px', margin: 0 }}>Forgot the password? On the server run <span class="kbd">docker exec -it racklume racklume reset-admin</span>.</p>
      </form>
    </div>
  );
}

export function Setup({ onDone }: { onDone: () => void }) {
  const [f, setF] = useState({ setupCode: '', username: 'admin', password: '', confirm: '', siteName: 'Home Rack' });
  const [err, setErr] = useState('');
  const set = (k: keyof typeof f) => (e: Event) => setF({ ...f, [k]: (e.target as HTMLInputElement).value });
  const submit = async (e: Event) => {
    e.preventDefault();
    if (f.password !== f.confirm) { setErr('Passwords do not match'); return; }
    try { await api.post('/api/setup', f); onDone(); } catch (x: any) { setErr(x.message); }
  };
  document.documentElement.classList.remove('wall');
  return (
    <div class="center">
      <form class="authbox" onSubmit={submit}>
        <h1><Brand /></h1>
        <p class="muted" style={{ margin: 0 }}>Welcome. Create the local administrator. The setup code is printed in the server log (<span class="kbd">docker logs racklume</span>) and saved in <span class="kbd">data/setup-code.txt</span>.</p>
        <label class="field"><span>Setup code</span><input class="input" value={f.setupCode} onInput={set('setupCode')} autofocus autocomplete="off" /></label>
        <label class="field"><span>Rack / site name</span><input class="input" value={f.siteName} onInput={set('siteName')} /></label>
        <label class="field"><span>Username</span><input class="input" value={f.username} onInput={set('username')} autocomplete="username" /></label>
        <label class="field"><span>Password (10+ characters)</span><input class="input" type="password" value={f.password} onInput={set('password')} autocomplete="new-password" /></label>
        <label class="field"><span>Confirm password</span><input class="input" type="password" value={f.confirm} onInput={set('confirm')} autocomplete="new-password" /></label>
        {err && <div class="msg err">{err}</div>}
        <button class="btn primary">Create administrator</button>
      </form>
    </div>
  );
}
