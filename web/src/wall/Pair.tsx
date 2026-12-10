// SPDX-License-Identifier: MIT
import { useEffect, useState } from 'preact/hooks';
import { api, navigate } from '../api';
import { Brand } from './Wallboard';

/** Shown on an unpaired TV/kiosk. No typing on the TV: the owner approves the
 *  code from the admin UI on a phone or laptop. */
export function Pair({ onPaired }: { onPaired: () => void }) {
  const [code, setCode] = useState('');
  const [err, setErr] = useState('');
  useEffect(() => {
    document.documentElement.classList.add('wall');
    let alive = true;
    const start = () => api.post<{ code: string }>('/api/pair/start').then(r => alive && setCode(r.code)).catch(e => alive && setErr(e.message));
    start();
    const t = setInterval(async () => {
      try {
        const r = await api.get<{ paired: boolean; expired?: boolean }>('/api/pair/poll');
        if (r.paired) { alive = false; onPaired(); }
        else if (r.expired) start();
        setErr('');
      } catch { setErr('Cannot reach RackLume — retrying…'); }
    }, 3000);
    return () => { alive = false; clearInterval(t); };
  }, []);
  return (
    <div class="center">
      <div class="pair">
        <Brand />
        <h1>Pair this display</h1>
        <div class="pair-code num" aria-label={`Pairing code ${code.split('').join(' ')}`}>{code || '······'}</div>
        <p>On your phone or computer, open RackLume → <b>Administration → Displays</b> and enter this code. This screen will start showing the dashboard automatically.</p>
        {err && <p class="st-warning">{err}</p>}
        <p class="muted" style={{ fontSize: '1rem' }}>Administrator? <a href="/login" onClick={e => { e.preventDefault(); navigate('/login'); }}>Sign in</a></p>
      </div>
    </div>
  );
}
