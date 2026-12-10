// SPDX-License-Identifier: MIT
import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import type { CardDevice, Summary, ViewPayload } from '../types';
import { Icon } from '../icons';
import { age, clock, pct, temp, tempUnit, duration } from '../format';
import { autoGrid, entryIndex, move, paginate, type Dir } from '../layout';
import { Card } from './Card';
import { Detail } from './Detail';
import { navigate } from '../api';

const BACK_KEYS = new Set(['Escape', 'Backspace', 'GoBack', 'BrowserBack']);
const OK_KEYS = new Set(['Enter', 'NumpadEnter', 'Select', ' ']);

function lsGet(k: string): string | null { try { return localStorage.getItem(k); } catch { return null; } }
function lsSet(k: string, v: string) { try { localStorage.setItem(k, v); } catch { /* private mode */ } }

function useViewport() {
  const [vp, setVp] = useState({ w: innerWidth, h: innerHeight });
  useEffect(() => {
    const f = () => setVp({ w: innerWidth, h: innerHeight });
    addEventListener('resize', f);
    return () => removeEventListener('resize', f);
  }, []);
  return vp;
}

/** Live board feed over SSE with a watchdog. Never presents cached data as
 *  current: `connected` drops to false after 45 s without any message. */
function useFeed(board: string | null, onUnauthorized: () => void) {
  const [view, setView] = useState<ViewPayload | null>(null);
  const [connected, setConnected] = useState(true);
  const last = useRef(Date.now());
  useEffect(() => {
    let es: EventSource | null = null;
    let closed = false;
    const open = () => {
      es?.close();
      const q = board ? `?board=${encodeURIComponent(board)}` : '';
      es = new EventSource(`/api/stream${q}`);
      es.addEventListener('view', (e: MessageEvent) => {
        last.current = Date.now();
        setConnected(true);
        try { setView(JSON.parse(e.data)); } catch { /* ignore */ }
      });
      es.addEventListener('ping', () => { last.current = Date.now(); setConnected(true); });
      es.addEventListener('unauthorized', () => { closed = true; es?.close(); onUnauthorized(); });
      es.onerror = () => {
        if (es && es.readyState === EventSource.CLOSED && !closed) {
          // Permanent failure (e.g. 401 or server restart): check auth, retry.
          fetch('/api/session', { credentials: 'same-origin' }).then(r => r.json()).then(s => {
            if (!s.role) { closed = true; onUnauthorized(); } else setTimeout(open, 3000);
          }).catch(() => setTimeout(open, 5000));
        }
      };
    };
    open();
    const wd = setInterval(() => {
      if (Date.now() - last.current > 45000) {
        setConnected(false);
        if (Date.now() - last.current > 60000) { last.current = Date.now() - 45000; open(); }
      }
    }, 5000);
    // Reconnect promptly when the TV wakes or the network returns.
    const wake = () => { if (Date.now() - last.current > 30000) open(); };
    addEventListener('online', wake);
    document.addEventListener('visibilitychange', wake);
    return () => { closed = true; es?.close(); clearInterval(wd); removeEventListener('online', wake); document.removeEventListener('visibilitychange', wake); };
  }, [board]);
  return { view, connected, lastAt: last.current };
}

export function Wallboard({ role, onUnauthorized }: { role: string; onUnauthorized: () => void }) {
  const params = new URLSearchParams(location.search);
  const preview = params.get('preview') === '1';
  const [board, setBoard] = useState<string | null>(params.get('board'));
  const { view, connected } = useFeed(board, onUnauthorized);
  const vp = useViewport();
  const [page, setPage] = useState(0);
  const [focus, setFocus] = useState(0);
  const [kbd, setKbd] = useState(false);
  const [paused, setPaused] = useState(false);
  const [detail, setDetail] = useState<string | null>(null);
  const [identify, setIdentify] = useState<string | null>(null);
  const [now, setNow] = useState(new Date());
  const [listMode, setListMode] = useState(() => lsGet('rl.listMode') === '1');
  const lastKey = useRef(0);
  const cardEls = useRef<(HTMLElement | null)[]>([]);

  const isDisplay = role === 'display';
  const wall = !listMode && (isDisplay || preview || params.get('mode') === 'tv' || (vp.w >= 1000 && vp.h >= 560));
  useEffect(() => { document.documentElement.classList.toggle('wall', wall); }, [wall]);
  useEffect(() => { const t = setInterval(() => setNow(new Date()), 5000); return () => clearInterval(t); }, []);
  useEffect(() => {
    if (view) document.documentElement.dataset.theme = view.settings.theme === 'light' && !isDisplay ? 'light' : view.settings.theme === 'auto' && !isDisplay ? 'auto' : 'dark';
  }, [view?.settings.theme]);

  const unit = view?.settings.tempUnit ?? 'C';
  const devices = view?.devices ?? [];
  const grid = useMemo(() => {
    const b = view?.board;
    const auto = autoGrid(vp.w, vp.h, devices.length, !!b?.compact);
    return { cols: b?.columns || auto.cols, rows: b?.rows || auto.rows };
  }, [view?.board, vp.w, vp.h, devices.length]);
  const pages = useMemo(() => wall ? paginate(devices, grid.cols, grid.rows) : [{ cells: devices.map((item, i) => ({ item, row: i, col: 0, span: 1 })) }], [devices, grid, wall]);
  const pg = Math.min(page, pages.length - 1);
  const cells = pages[pg].cells;

  useEffect(() => { if (page !== pg) setPage(pg); }, [pg]);
  useEffect(() => { if (focus >= cells.length) setFocus(Math.max(0, cells.length - 1)); }, [cells.length]);

  const boards = view?.boards ?? [];
  const bIdx = Math.max(0, boards.findIndex(b => b.id === view?.board.id));
  const switchBoard = (delta: number, fromEnd: boolean, row = 0) => {
    if (boards.length < 2) return;
    const next = boards[(bIdx + delta + boards.length) % boards.length];
    setBoard(next.id);
    setPage(fromEnd ? 9999 : 0);
    setFocus(fromEnd ? 9999 : 0);
    void row;
    if (!isDisplay && !preview) history.replaceState(history.state, '', `/?board=${next.id}`);
  };
  const goPage = (delta: 1 | -1, row: number, fromEnd: boolean) => {
    const np = pg + delta;
    if (np < 0 || np >= pages.length) { switchBoard(delta, fromEnd, row); return; }
    setPage(np);
    setFocus(entryIndex(pages[np].cells, row, fromEnd));
  };

  // Clamp focus when arriving "from the end" of another board.
  useEffect(() => {
    if (page === 9999 && pages.length) setPage(pages.length - 1);
    if (focus === 9999 && cells.length) setFocus(cells.length - 1);
  }, [pages.length, cells.length]);

  // Detail open/close is a history entry so the remote's Back closes it.
  const openDetail = (id: string) => { history.pushState({ rlDetail: id }, ''); setDetail(id); };
  const closeDetail = () => { if (history.state?.rlDetail) history.back(); else setDetail(null); };
  useEffect(() => {
    const pop = (e: PopStateEvent) => setDetail(e.state?.rlDetail ?? null);
    addEventListener('popstate', pop);
    return () => removeEventListener('popstate', pop);
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      lastKey.current = Date.now();
      if (detail) {
        if (BACK_KEYS.has(e.key)) { e.preventDefault(); closeDetail(); }
        return;
      }
      const dirs: Record<string, Dir> = { ArrowLeft: 'left', ArrowRight: 'right', ArrowUp: 'up', ArrowDown: 'down' };
      if (dirs[e.key]) {
        e.preventDefault();
        if (!kbd) { setKbd(true); return; }
        const m = move(cells, focus, dirs[e.key]);
        if (m.kind === 'focus') setFocus(m.index);
        else if (m.kind === 'page' && wall) goPage(m.delta, m.row, m.fromEnd);
        return;
      }
      if (OK_KEYS.has(e.key) && cells[focus]) { e.preventDefault(); setKbd(true); openDetail(cells[focus].item.id); return; }
      if (e.key === 'PageDown' || e.key === 'ChannelDown' || e.key === 'MediaTrackNext') { goPage(1, 0, false); return; }
      if (e.key === 'PageUp' || e.key === 'ChannelUp' || e.key === 'MediaTrackPrevious') { goPage(-1, 0, false); return; }
      if (e.key === 'MediaPlayPause' || e.key === 'p') { setPaused(p => !p); }
    };
    addEventListener('keydown', onKey);
    return () => removeEventListener('keydown', onKey);
  });

  useEffect(() => { if (kbd && !detail) cardEls.current[focus]?.focus({ preventScroll: !wall ? false : true }); }, [focus, kbd, detail, pg]);

  // Auto-rotation within the board; pauses on interaction and in details.
  const rotate = view?.board.rotateSec ?? 0;
  useEffect(() => {
    if (!wall || !rotate || pages.length < 2) return;
    const t = setInterval(() => {
      if (paused || detail || Date.now() - lastKey.current < 30000) return;
      setPage(p => (p + 1) % pages.length);
      setFocus(0);
    }, rotate * 1000);
    return () => clearInterval(t);
  }, [wall, rotate, pages.length, paused, detail]);

  // Remote commands for paired displays.
  useEffect(() => {
    const c = view?.display;
    if (!c?.commandAt || !c.command) return;
    const key = `rl.cmd.${c.id}`;
    const seen = lsGet(key);
    lsSet(key, c.commandAt);
    if (!seen || seen >= c.commandAt) return;
    switch (c.command) {
      case 'reload': location.reload(); break;
      case 'next': goPage(1, 0, false); break;
      case 'prev': goPage(-1, 0, false); break;
      case 'pause': setPaused(true); break;
      case 'resume': setPaused(false); break;
      case 'board': setBoard(null); setPage(0); break;
      case 'identify': setIdentify(c.id); setTimeout(() => setIdentify(null), 10000); break;
    }
  }, [view?.display?.commandAt]);

  if (!view) {
    return <div class="center"><div class="pair"><Brand /><p>{connected ? 'Connecting…' : 'Waiting for RackLume server…'}</p></div></div>;
  }

  const s = view.summary;
  const onPage = new Set(cells.map(c => c.item.id));
  const elsewhere = (s.problems ?? []).filter(p => !onPage.has(p.deviceId) || !wall);
  const worst = elsewhere.some(p => p.status === 'critical' || p.status === 'offline') ? 'critical' : 'warning';
  const alerts = s.warning + s.critical;

  return (
    <div class="wb">
      <header class="wb-head">
        <Brand />
        <span class="wb-site">{view.site}</span>
        {!wall && <span class="wb-board">{view.board.name}</span>}
        {view.demo && <span class="demo-badge">DEMO</span>}
        <div class="wb-counts num">
          <span class={s.offline ? 'st-critical' : 'st-ok'}><Icon name={s.offline ? 'offline' : 'ok'} />{s.online}/{s.total} online</span>
          {alerts > 0 && <span class={s.critical ? 'st-critical' : 'st-warning'}><Icon name={s.critical ? 'critical' : 'warning'} />{alerts} {alerts === 1 ? 'warning' : 'warnings'}</span>}
          {s.stale > 0 && <span class="st-stale"><Icon name="stale" />{s.stale} stale</span>}
        </div>
        <span class="wb-clock num">{clock(now, view.settings.clock24h)}</span>
        {!isDisplay && !preview && (
          <>
            <button class="wb-link" style={{ border: 0, background: 'none', cursor: 'pointer' }} onClick={() => { const v = !listMode; setListMode(v); lsSet('rl.listMode', v ? '1' : '0'); }}
              title={listMode ? 'Wallboard layout' : 'Scrolling list layout'} aria-label="Toggle layout"><Icon name={listMode ? 'tv' : 'list'} /></button>
            {role === 'admin' && <a class="wb-link" href="/admin" onClick={e => { e.preventDefault(); navigate('/admin'); }} title="Administration" aria-label="Administration"><Icon name="settings" /></a>}
          </>
        )}
      </header>

      <SummaryStrip s={s} tiles={view.board.summary ?? []} unit={unit} />

      {!connected && (
        <div class="banner stale" role="status"><Icon name="stale" />Connection to RackLume lost — showing data from {clock(new Date(view.at), view.settings.clock24h)} ({age(view.at)}). Reconnecting…</div>
      )}
      {connected && (view.sources.failed?.length ?? 0) > 0 && (
        <div class="banner stale" role="status"><Icon name="stale" />Data source unavailable: {view.sources.failed!.join(', ')} — affected devices will show as stale.</div>
      )}
      {elsewhere.length > 0 && (
        <div class={`banner ${worst}`} role="alert">
          <Icon name={worst === 'critical' ? 'critical' : 'warning'} />
          <span>{wall ? `${elsewhere.length} ${elsewhere.length === 1 ? 'issue' : 'issues'}${onPage.size && pages.length > 1 ? ' on other pages' : ''}:` : 'Attention:'}</span>
          <span class="items">{elsewhere.slice(0, 4).map(p => `${p.name} — ${p.text}`).join('   ·   ')}</span>
        </div>
      )}
      {view.demo && !wall && <div class="msg info">Showing simulated DEMO devices. {role === 'admin' ? 'Add an integration in Administration to monitor your rack.' : ''}</div>}

      {!wall && boards.length > 1 && (
        <nav class="boards-tabs" aria-label="Boards">
          {boards.map(b => <button key={b.id} class={b.id === view.board.id ? 'on' : ''} onClick={() => { setBoard(b.id); history.replaceState(null, '', `/?board=${b.id}`); }}>{b.name}</button>)}
        </nav>
      )}

      <main class="grid" style={wall ? { gridTemplateColumns: `repeat(${grid.cols}, minmax(0, 1fr))`, gridTemplateRows: `repeat(${grid.rows}, minmax(0, 1fr))`, opacity: connected ? 1 : .7 } : undefined}>
        {cells.length === 0 && (
          <div class="empty" style={{ gridColumn: '1 / -1', gridRow: '1 / -1' }}>
            <Icon name={view.board.filter.problems ? 'ok' : 'grid'} size="3rem" />
            {view.board.filter.problems ? 'No problems right now.' : 'No devices on this board yet.'}
            {role === 'admin' && !view.board.filter.problems && <span class="muted">Add integrations or edit this board in Administration.</span>}
          </div>
        )}
        {cells.map((c, i) => (
          <Card key={c.item.id} d={c.item as CardDevice} unit={unit} focused={kbd && i === focus}
            cardRef={el => (cardEls.current[i] = el)} onOpen={() => { setFocus(i); openDetail(c.item.id); }} />
        ))}
      </main>

      {wall && (
        <footer class="wb-foot">
          <button class="nav" onClick={() => goPage(-1, 0, false)} aria-label="Previous page"><Icon name="left" />{pg === 0 && boards.length > 1 ? boards[(bIdx - 1 + boards.length) % boards.length].name : 'Previous'}</button>
          <span class="dots" aria-label={`${view.board.name}, page ${pg + 1} of ${pages.length}`}>
            <b style={{ marginRight: '.5rem', color: 'var(--text-2)' }}>{view.board.name}</b>
            {pages.map((_, i) => <i key={i} class={i === pg ? 'on' : ''} />)}
            {paused && <span style={{ marginLeft: '.6rem' }}><Icon name="pause" /> Paused</span>}
          </span>
          <span class="wb-hint">{kbd ? 'OK: details' : ''}</span>
          <button class="nav" onClick={() => goPage(1, 0, false)} aria-label="Next page">{pg === pages.length - 1 && boards.length > 1 ? boards[(bIdx + 1) % boards.length].name : 'Next'}<Icon name="right" /></button>
        </footer>
      )}

      {detail && <Detail id={detail} unit={unit} onClose={closeDetail} />}
      {identify && view.display && <div class="identify">{view.display.name}<br /><span style={{ fontSize: '.4em', color: 'var(--muted)' }}>{view.board.name}</span></div>}
    </div>
  );
}

export function Brand() {
  return (
    <span class="brand">
      <svg class="brand-mark" viewBox="0 0 32 32" aria-hidden="true"><rect x="4" y="5" width="24" height="5.5" rx="2" fill="var(--accent)" /><rect x="4" y="13.25" width="24" height="5.5" rx="2" fill="var(--accent)" opacity=".65" /><rect x="4" y="21.5" width="24" height="5.5" rx="2" fill="var(--warn)" /></svg>
      RACKLUME
    </span>
  );
}

function SummaryStrip({ s, tiles, unit }: { s: Summary; tiles: string[]; unit: 'C' | 'F' }) {
  const out = [];
  for (const t of tiles) {
    if (t === 'ambient' && s.ambient) out.push(
      <div class="sum" key={t}><div class="sum-label"><Icon name="thermometer" />Rack temp</div>
        <div class={`sum-value num ${s.ambient.stale ? 'st-stale' : s.ambient.status !== 'ok' ? 'st-' + s.ambient.status : ''}`}>{temp(s.ambient.value, unit)}<small>{tempUnit(unit)}</small></div>
        <div class="sum-sub">{s.ambient.stale ? 'stale reading' : s.ambient.label}</div></div>);
    if (t === 'humidity' && s.humidity) out.push(
      <div class="sum" key={t}><div class="sum-label"><Icon name="drop" />Humidity</div>
        <div class={`sum-value num ${s.humidity.stale ? 'st-stale' : ''}`}>{Math.round(s.humidity.value)}<small>%</small></div><div class="sum-sub">{s.humidity.stale ? 'stale reading' : s.humidity.label}</div></div>);
    if (t === 'hottest' && s.hottest) out.push(
      <div class="sum" key={t}><div class="sum-label"><Icon name="environment" />Hottest device</div>
        <div class={`sum-value num ${s.hottest.status !== 'ok' ? 'st-' + s.hottest.status : ''}`}>{temp(s.hottest.value, unit)}<small>{tempUnit(unit)}</small></div><div class="sum-sub">{s.hottest.label}</div></div>);
    if (t === 'ups' && s.ups) out.push(
      <div class="sum" key={t}><div class="sum-label"><Icon name="ups" />UPS</div>
        <div class={`sum-value ${s.ups.status !== 'ok' ? 'st-' + s.ups.status : ''}`}>{s.ups.text.split(',')[0]}{s.ups.charge !== undefined && <small class="num">{pct(s.ups.charge)}</small>}</div>
        <div class="sum-sub">{s.ups.name}{s.ups.runtimeSec !== undefined ? ` · ${duration(s.ups.runtimeSec)} runtime` : ''}</div></div>);
    if (t === 'alerts' && !tiles.includes('online')) out.push(
      <div class="sum" key={t}><div class="sum-label"><Icon name="warning" />Alerts</div><div class="sum-value num">{s.warning + s.critical}</div><div class="sum-sub">{s.critical} critical</div></div>);
  }
  if (!out.length) return null;
  return <section class="summary" aria-label="Rack summary">{out.slice(0, 5)}</section>;
}
