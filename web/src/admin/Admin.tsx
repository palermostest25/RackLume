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
import { AddServer, LinksEditor, MobileApp, RackEditor, TVApp } from './Setup';
import { ThermalAdmin } from './ThermalAdmin';

const PAGES = [
  { path: '/admin', label: 'Overview', icon: 'home', sect: '' },
  { path: '/admin/add', label: 'Add a server', icon: 'plus', sect: 'Monitor' },
  { path: '/admin/integrations', label: 'Integrations', icon: 'plug', sect: '' },
  { path: '/admin/devices', label: 'Devices', icon: 'server', sect: '' },
  { path: '/admin/rack', label: 'Rack', icon: 'rack', sect: 'Show' },
  { path: '/admin/thermal', label: 'Temperatures', icon: 'thermometer', sect: '' },
  { path: '/admin/boards', label: 'Boards', icon: 'grid', sect: '' },
  { path: '/admin/displays', label: 'Displays', icon: 'tv', sect: '' },
  { path: '/admin/tv', label: 'Google TV app', icon: 'tv', sect: '' },
  { path: '/admin/mobile', label: 'Mobile apps', icon: 'phone', sect: '' },
  { path: '/admin/links', label: 'Links', icon: 'link', sect: 'System' },
  { path: '/admin/notifications', label: 'Notifications', icon: 'bell', sect: '' },
  { path: '/admin/settings', label: 'Settings', icon: 'settings', sect: '' },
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
        {PAGES.map(p => [p.sect && <span class="sect" key={p.sect}>{p.sect}</span>, <a key={p.path} href={p.path} class={p === page ? 'on' : ''} onClick={go(p.path)}><Icon name={p.icon} />{p.label}</a>])}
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
        {page.path === '/admin/add' && <AddServer />}
        {page.path === '/admin/rack' && <RackEditor />}
        {page.path === '/admin/thermal' && <ThermalAdmin />}
        {page.path === '/admin/links' && <LinksEditor />}
        {page.path === '/admin/tv' && <TVApp />}
        {page.path === '/admin/mobile' && <MobileApp />}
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
        <div class="box"><div class="muted">Devices</div><div class="stat">{devs.length}</div><div class="muted">{problems.length} need attention</div></div>
        <div class="box"><div class="muted">Integrations</div><div class="stat">{ints.filter(i => i.enabled).length}</div><div class="muted">{failing.length} failing</div></div>
        <div class="box"><div class="muted">Displays</div><div class="stat">{displays.length}</div><div class="muted">{displays.filter(d => d.online).length} connected</div></div>
      </div>
      <h2>Needs attention</h2>
      {problems.length === 0 ? <div class="msg ok">All devices healthy.</div> : (
        <div class="box tbl-wrap"><table class="tbl"><thead><tr><th>Device</th><th>Status</th><th>Why</th><th>Last data</th></tr></thead><tbody>
          {problems.map(d => <tr key={d.device.id}><td>{d.device.name}</td><td class={`st-${d.device.status}`}><StatusIcon status={d.device.status} /> {statusLabel[d.device.status]}</td>
            <td>{(d.device.reasons ?? []).map(r => r.text).join('; ')}</td><td>{age(d.device.lastSeen)}</td></tr>)}
        </tbody></table></div>
      )}
      {(st.links?.length ?? 0) > 0 && (<>
        <h2>Tools</h2>
        <div class="btns">{st.links!.map(l => <a key={l.url} class="btn" href={l.url} target="_blank" rel="noreferrer"><Icon name="external" />{l.label}</a>)}</div>
      </>)}
      <h2>Getting started</h2>
      <ol class="steps">
        <li><a href="/admin/add" onClick={go('/admin/add')}>Add a server</a>: one command per machine installs the Pulse agent (temperatures, disks, VMs, Docker).</li>
        <li>Under <a href="/admin/integrations" onClick={go('/admin/integrations')}>Integrations</a>, connect the rest: UPS (NUT), BMC (Redfish/iLO), TrueNAS, UniFi, Checkmk, web service checks.</li>
        <li>Draw your <a href="/admin/rack" onClick={go('/admin/rack')}>rack</a>, and merge duplicates (e.g. a BMC into its server) under <a href="/admin/devices" onClick={go('/admin/devices')}>Devices</a>.</li>
        <li>Install the <a href="/admin/tv" onClick={go('/admin/tv')}>Google TV app</a> and approve its pairing code under <a href="/admin/displays" onClick={go('/admin/displays')}>Displays</a>.</li>
      </ol>
    </>
  );
}
