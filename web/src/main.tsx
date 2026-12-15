// SPDX-License-Identifier: MIT
import { render } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import '@fontsource/ibm-plex-sans/latin-400.css';
import '@fontsource/ibm-plex-sans/latin-500.css';
import '@fontsource/ibm-plex-sans/latin-600.css';
import '@fontsource/ibm-plex-sans-condensed/latin-500.css';
import '@fontsource/ibm-plex-sans-condensed/latin-600.css';
import '@fontsource/ibm-plex-sans-condensed/latin-700.css';
import '@fontsource/ibm-plex-mono/latin-400.css';
import '@fontsource/ibm-plex-mono/latin-500.css';
import './styles.css';
import './wall/wall.css';
import { api, navigate } from './api';
import type { Session } from './types';
import { Wallboard } from './wall/Wallboard';
import { Pair } from './wall/Pair';
import { Login, Setup } from './auth';
import { Admin } from './admin/Admin';

function usePath() {
  const [p, setP] = useState(location.pathname);
  useEffect(() => {
    const f = () => setP(location.pathname);
    addEventListener('popstate', f);
    return () => removeEventListener('popstate', f);
  }, []);
  return p;
}

function App() {
  const path = usePath();
  const [session, setSession] = useState<Session | null>(null);
  const [err, setErr] = useState('');
  const refresh = () => api.get<Session>('/api/session').then(s => { setSession(s); setErr(''); }).catch(() => { setErr('Cannot reach RackLume — retrying…'); setTimeout(refresh, 5000); });
  useEffect(() => { refresh(); }, []);

  if (!session) return <div class="center"><p class="muted">{err || 'Loading…'}</p></div>;
  if (session.setupRequired) return <Setup onDone={() => { navigate('/admin'); refresh(); }} />;
  if (path === '/login') return <Login onDone={() => { navigate(new URLSearchParams(location.search).get('next') || '/admin'); refresh(); }} />;
  if (path.startsWith('/admin')) {
    if (session.role !== 'admin') { navigate('/login?next=' + encodeURIComponent(path)); return null; }
    return <Admin session={session} onLogout={() => { navigate('/login'); refresh(); }} />;
  }
  if (!session.role) return <Pair onPaired={() => { refresh(); }} />;
  return <Wallboard role={session.role} onUnauthorized={() => { setSession({ ...session, role: undefined }); refresh(); }} />;
}

render(<App />, document.getElementById('app')!);
