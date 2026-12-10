// SPDX-License-Identifier: MIT
import { useEffect, useState } from 'preact/hooks';
import { api, navigate } from '../api';
import { Icon, StatusIcon } from '../icons';
import { age, statusLabel } from '../format';
import type { Session } from '../types';
import { Brand } from '../wall/Wallboard';
import { useAdminState } from './common';
import { Integrations } from './Integrations';
import { Devices } from './Devices';
import { Boards } from './Boards';
import { Displays } from './Displays';
import { SettingsPage, NotificationsPage } from './Settings';

const PAGES = [
  { path: '/admin', label: 'Overview', icon: 'home' },
  { path: '/admin/integrations', label: 'Integrations', icon: 'plug' },
  { path: '/admin/devices', label: 'Devices', icon: 'server' },
  { path: '/admin/boards', label: 'Boards', icon: 'grid' },
  { path: '/admin/displays', label: 'Displays', icon: 'tv' },
  { path: '/admin/notifications', label: 'Notifications', icon: 'bell' },
  { path: '/admin/settings', label: 'Settings', icon: 'settings' },
];

export function Admin({ session, onLogout }: { session: Session; onLogout: () => void }) {
  const [path, setPath] = useState(location.pathname);
  useEffect(() => {
    document.documentElement.classList.remove('wall');
    const t = session.theme;
    document.documentElement.dataset.theme = t === 'light' ? 'light' : t === 'auto' ? 'auto' : 'dark';
    const f = () => setPath(location.pathname);
    addEventListener('popstate', f);
    return () => removeEventListener('popstate', f);
  }, []);
  const go = (p: string) => (e: Event) => { e.preventDefault(); navigate(p); };
  const logout = async () => { await api.post('/api/logout').catch(() => {}); onLogout(); };
  const page = PAGES.find(p => p.path === path) ?? PAGES[0];
  return (
    <div class="adm">
      <nav class="adm-side" aria-label="Administration">
        <Brand />
        {PAGES.map(p => <a key={p.path} href={p.path} class={p === page ? 'on' : ''} onClick={go(p.path)}><Icon name={p.icon} />{p.label}</a>)}
        <span class="spacer" />
        <a href="/" onClick={go('/')}><Icon name="tv" />Open wallboard</a>
        <a href="#" onClick={e => { e.preventDefault(); logout(); }}><Icon name="left" />Sign out</a>
        <span class="muted" style={{ fontSize: '12px', padding: '.5rem .7rem' }}>RackLume {session.version}</span>
      </nav>
      <main class="adm-main">
        {page.path === '/admin' && <Overview />}
        {page.path === '/admin/integrations' && <Integrations />}
        {page.path === '/admin/devices' && <Devices />}
        {page.path === '/admin/boards' && <Boards />}
        {page.path === '/admin/displays' && <Displays />}
        {page.path === '/admin/notifications' && <NotificationsPage />}
        {page.path === '/admin/settings' && <SettingsPage />}
      </main>
    </div>
  );
}

function Overview() {
  const { st, err } = useAdminState(10000);
  if (!st) return <p class="muted">{err || 'Loading…'}</p>;
  const ints = st.integrations ?? [];
  const devs = (st.devices ?? []).filter(d => d.state === 'visible');
  const problems = devs.filter(d => d.device.status !== 'ok');
  const failing = ints.filter(i => i.enabled && i.status?.lastError);
  const displays = st.displays ?? [];
  const go = (p: string) => (e: Event) => { e.preventDefault(); navigate(p); };
  return (
    <>
      <h1>{st.settings.siteName || 'RackLume'}</h1>
      <p class="lead">RackLume {st.version} · Pulse {st.pulseVersion || 'not configured'}</p>
      {st.demo && <div class="msg info">DEMO mode: the wallboard is showing simulated devices because no integration is producing data. <a href="/admin/integrations" onClick={go('/admin/integrations')}>Add an integration</a> — demo devices disappear automatically.</div>}
      {(st.pendingPairs?.length ?? 0) > 0 && <div class="msg info">{st.pendingPairs!.length} display(s) waiting to be paired. <a href="/admin/displays" onClick={go('/admin/displays')}>Review</a></div>}
      {failing.map(i => <div class="msg err" key={i.id}>{i.name}: {i.status!.lastError}</div>)}
      <div class="form-grid" style={{ gap: '1rem' }}>
        <div class="box"><div class="muted">Devices</div><div style={{ fontSize: '2rem', fontWeight: 700 }} class="num">{devs.length}</div><div class="muted">{problems.length} need attention</div></div>
        <div class="box"><div class="muted">Integrations</div><div style={{ fontSize: '2rem', fontWeight: 700 }} class="num">{ints.filter(i => i.enabled).length}</div><div class="muted">{failing.length} failing</div></div>
        <div class="box"><div class="muted">Displays</div><div style={{ fontSize: '2rem', fontWeight: 700 }} class="num">{displays.length}</div><div class="muted">{displays.filter(d => d.online).length} connected</div></div>
      </div>
      <h2>Needs attention</h2>
      {problems.length === 0 ? <div class="msg ok">All devices healthy.</div> : (
        <div class="box tbl-wrap"><table class="tbl"><thead><tr><th>Device</th><th>Status</th><th>Why</th><th>Last data</th></tr></thead><tbody>
          {problems.map(d => <tr key={d.device.id}><td>{d.device.name}</td><td class={`st-${d.device.status}`}><StatusIcon status={d.device.status} /> {statusLabel[d.device.status]}</td>
            <td>{(d.device.reasons ?? []).map(r => r.text).join('; ')}</td><td>{age(d.device.lastSeen)}</td></tr>)}
        </tbody></table></div>
      )}
      <h2>Getting started</h2>
      <ol class="muted" style={{ lineHeight: 1.8 }}>
        <li>Connect Pulse (set <span class="kbd">RACKLUME_PULSE_URL</span>/token in compose, or add it under <a href="/admin/integrations" onClick={go('/admin/integrations')}>Integrations</a>), then install Pulse agents on your hosts.</li>
        <li>Add NUT, SNMP, Redfish or HTTP sensors for UPSes, switches, BMCs and rack temperature.</li>
        <li>Tidy up names, hidden sensors and merges under <a href="/admin/devices" onClick={go('/admin/devices')}>Devices</a>.</li>
        <li>Open RackLume on the TV and approve its pairing code under <a href="/admin/displays" onClick={go('/admin/displays')}>Displays</a>.</li>
      </ol>
    </>
  );
}
