// SPDX-License-Identifier: MIT
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'preact/hooks';
import type { CardDevice, ViewPayload } from '../types';
import { Icon } from '../icons';
import { age, clock, dateLine, type Unit } from '../format';
import { entryIndex, move, pack, unitGrid, type Dir, type Placed } from '../layout';
import { Tile, tileSize } from './Tiles';
import { ThermalStrip } from './Thermal';
import { TempsView } from './TempsView';
import { RackView } from './Rack';
import { Detail } from './Detail';
import { Tag } from './bits';
import { navigate } from '../api';
import { temp } from '../format';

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

/** Size of an element, kept current. */
function useBox<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [box, setBox] = useState({ w: 0, h: 0 });
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const f = () => setBox(b => (b.w === el.clientWidth && b.h === el.clientHeight ? b : { w: el.clientWidth, h: el.clientHeight }));
    f();
    const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(f) : null;
    ro?.observe(el);
    addEventListener('resize', f);
    return () => { ro?.disconnect(); removeEventListener('resize', f); };
  });
  return [ref, box] as const;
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
    const wake = () => {
      if (document.hidden) return;
      if (!es || es.readyState !== EventSource.OPEN || Date.now() - last.current > 15000) open();
    };
    addEventListener('online', wake);
    document.addEventListener('visibilitychange', wake);
    return () => { closed = true; es?.close(); clearInterval(wd); removeEventListener('online', wake); document.removeEventListener('visibilitychange', wake); };
  }, [board]);
  return { view, connected };
}

declare global { interface Window { racklumeBack?: () => boolean } }

export function Wallboard({ role, onUnauthorized }: { role: string; onUnauthorized: () => void }) {
  const params = new URLSearchParams(location.search);
  const preview = params.get('preview') === '1';
  const [board, setBoard] = useState<string | null>(params.get('board') || (role === 'display' ? null : lsGet('rl.board')));
  const { view, connected } = useFeed(board, onUnauthorized);
  const vp = useViewport();
  const [page, setPage] = useState(0);
  const [tempsPages, setTempsPages] = useState(1);
  const [focus, setFocus] = useState(0);
  const [kbd, setKbd] = useState(false);
  const [paused, setPaused] = useState(false);
  const [detail, setDetail] = useState<string | null>(null);
  const [identify, setIdentify] = useState<string | null>(null);
  const [now, setNow] = useState(new Date());
  const [tick, setTick] = useState(0);
  const lastKey = useRef(0);
  const tileEls = useRef<(HTMLElement | null)[]>([]);
  const [areaRef, area] = useBox<HTMLElement>();

  const isDisplay = role === 'display';
  const forced = params.get('mode');
  const wall = forced === 'tv' || isDisplay || preview || (forced !== 'list' && vp.w >= 1100 && vp.h >= 600 && vp.w / vp.h > 1.2);
  useEffect(() => { document.documentElement.classList.toggle('wall', wall); }, [wall]);
  useEffect(() => { const t = setInterval(() => { setNow(new Date()); setTick(x => x + 1); }, 5000); return () => clearInterval(t); }, []);
  useEffect(() => {
    if (!view) return;
    const t = view.settings.theme;
    document.documentElement.dataset.theme = isDisplay || wall ? 'dark' : t === 'light' ? 'light' : t === 'auto' ? 'auto' : 'dark';
  }, [view?.settings.theme, wall]);

  const unit: Unit = view?.settings.tempUnit ?? 'C';
  const devices = view?.devices ?? [];
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  const grid = useMemo(() => {
    const b = view?.board;
    const auto = unitGrid(area.w || vp.w, area.h || vp.h * 0.7, rem);
    // Legacy boards stored 3×2 style card grids; the unit grid replaces them.
    return { cols: b?.columns && b.columns > 6 ? b.columns : auto.cols, rows: b?.rows && b.rows > 3 ? b.rows : auto.rows };
  }, [view?.board, area.w, area.h, vp.w, vp.h, rem]);
  const isTempsLayout = view?.board.layout === 'temps';
  const pages = useMemo<Placed<CardDevice>[][]>(() => wall ? pack(devices, tileSize, grid.cols, grid.rows) : [devices.map((item, i) => ({ item, x: 0, y: i, w: 1, h: 1 }))], [devices, grid, wall]);
  const totalPages = isTempsLayout ? Math.max(1, tempsPages) : Math.max(1, pages.length);
  const pg = Math.min(page, totalPages - 1);
  const cells = isTempsLayout ? [] : (pages[Math.max(0, pg)] ?? []);

  useEffect(() => { if (page !== pg && page !== 9999) setPage(pg); }, [pg]);
  useEffect(() => { if (focus >= cells.length && focus !== 9999) setFocus(Math.max(0, cells.length - 1)); }, [cells.length]);

  const boards = view?.boards ?? [];
  const bIdx = Math.max(0, boards.findIndex(b => b.id === view?.board.id));
  const pickBoard = (id: string, fromEnd = false) => {
    setBoard(id);
    setPage(fromEnd ? 9999 : 0);
    setFocus(fromEnd ? 9999 : 0);
    if (!isDisplay && !preview) { lsSet('rl.board', id); history.replaceState(history.state, '', `/?board=${id}`); }
  };
  const switchBoard = (delta: number, fromEnd: boolean) => {
    if (boards.length < 2) return;
    pickBoard(boards[(bIdx + delta + boards.length) % boards.length].id, fromEnd);
  };
  const goPage = (delta: 1 | -1, y = 0) => {
    const np = pg + delta;
    if (np < 0 || np >= totalPages) { switchBoard(delta, delta < 0); return; }
    setPage(np);
    if (!isTempsLayout) setFocus(entryIndex(pages[np], delta < 0, y));
  };

  useEffect(() => {
    if (page === 9999 && totalPages) setPage(totalPages - 1);
    if (focus === 9999 && cells.length) setFocus(entryIndex(cells, true, 0));
  }, [totalPages, cells.length, page]);

  // Detail open/close is a history entry so the remote's Back closes it.
  const openDetail = (id: string) => { history.pushState({ rlDetail: id }, ''); setDetail(id); };
  const closeDetail = () => { if (history.state?.rlDetail) history.back(); else setDetail(null); };
  useEffect(() => {
    const pop = (e: PopStateEvent) => setDetail(e.state?.rlDetail ?? null);
    addEventListener('popstate', pop);
    return () => removeEventListener('popstate', pop);
  }, []);
  // The Android TV shell asks the page first when Back is pressed.
  useEffect(() => {
    window.racklumeBack = () => {
      if (detail) { closeDetail(); return true; }
      if (kbd) { setKbd(false); return true; }
      return false;
    };
    return () => { delete window.racklumeBack; };
  });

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
        if (!wall) return; // browsers scroll natively in list mode
        e.preventDefault();
        if (isTempsLayout) {
          if (e.key === 'ArrowRight') goPage(1);
          else if (e.key === 'ArrowLeft') goPage(-1);
          return;
        }
        if (!kbd) { setKbd(true); return; }
        const m = move(cells, focus, dirs[e.key]);
        const cur = cells[focus];
        if (m.kind === 'focus') setFocus(m.index);
        else if (m.kind === 'edge') goPage(m.dir === 'right' ? 1 : -1, cur ? cur.y + cur.h / 2 : 0);
        return;
      }
      if (OK_KEYS.has(e.key) && wall) {
        e.preventDefault();
        if (!kbd) { setKbd(true); return; }
        if (cells[focus]) openDetail(cells[focus].item.id);
        return;
      }
      if (BACK_KEYS.has(e.key) && kbd) { setKbd(false); return; }
      if (/^[1-9]$/.test(e.key) && boards[Number(e.key) - 1]) { pickBoard(boards[Number(e.key) - 1].id); return; }
      if (e.key === 'PageDown' || e.key === 'ChannelDown' || e.key === 'MediaTrackNext' || e.key === 'MediaFastForward') { goPage(1); return; }
      if (e.key === 'PageUp' || e.key === 'ChannelUp' || e.key === 'MediaTrackPrevious' || e.key === 'MediaRewind') { goPage(-1); return; }
      if (e.key === 'MediaPlayPause' || e.key === 'p') setPaused(p => !p);
    };
    addEventListener('keydown', onKey);
    return () => removeEventListener('keydown', onKey);
  });

  useEffect(() => { if (kbd && !detail) tileEls.current[focus]?.focus({ preventScroll: wall }); }, [focus, kbd, detail, pg]);
  // Drop the focus ring after a minute without key presses (TV left alone).
  useEffect(() => { if (kbd && Date.now() - lastKey.current > 60000 && !detail) setKbd(false); }, [tick]);

  // Auto-rotation: steps through pages on the current board, and on TV
  // displays cycles across the configured board list (including Temperatures).
  // Pauses on remote interaction, Play/Pause, or when a detail overlay is open.
  const thCfg = view?.settings.thermal;
  const tvCycleOn = thCfg?.tvCycleBoards !== false;
  const tvCycleIds = useMemo(() => {
    const valid = new Set(boards.map(b => b.id));
    const configured = (thCfg?.tvCycleList ?? ['rack', 'overview', 'temps']).filter(id => valid.has(id));
    return configured.length >= 2 ? configured : boards.map(b => b.id);
  }, [boards, thCfg?.tvCycleList]);
  const rotate = view?.board.rotateSec || (tvCycleOn ? (thCfg?.tvRotateSec || 25) : 0);
  useEffect(() => {
    if (!wall || !rotate) return;
    if (totalPages < 2 && (!tvCycleOn || tvCycleIds.length < 2)) return;
    const t = setInterval(() => {
      if (paused || detail || Date.now() - lastKey.current < 30000) return;
      if (pg + 1 < totalPages) {
        setPage(pg + 1);
        setFocus(0);
      } else if (tvCycleOn && tvCycleIds.length >= 2 && view) {
        const curIdx = tvCycleIds.indexOf(view.board.id);
        const nextId = tvCycleIds[(curIdx + 1 + tvCycleIds.length) % tvCycleIds.length];
        setBoard(nextId);
        setPage(0);
        setFocus(0);
      } else if (totalPages > 1) {
        setPage(0);
        setFocus(0);
      }
    }, rotate * 1000);
    return () => clearInterval(t);
  }, [wall, rotate, pg, totalPages, paused, detail, tvCycleOn, tvCycleIds, view?.board.id]);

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
      case 'next': goPage(1); break;
      case 'prev': goPage(-1); break;
      case 'pause': setPaused(true); break;
      case 'resume': setPaused(false); break;
      case 'board': setBoard(null); setPage(0); break;
      case 'identify': setIdentify(c.id); setTimeout(() => setIdentify(null), 10000); break;
    }
  }, [view?.display?.commandAt]);

  if (!view) {
    return <div class="center"><div class="pair"><Brand /><p class="muted">{connected ? 'Connecting…' : 'Waiting for RackLume server…'}</p></div></div>;
  }

  const s = view.summary;
  const problems = s.problems ?? [];
  const alerts = s.warning + s.critical;
  const byId = new Map(devices.map(d => [d.id, d] as const));
  const focusedId = kbd ? cells[focus]?.item.id : undefined;
  const flowCols = vp.w >= 1500 ? 12 : vp.w >= 1000 ? 8 : vp.w >= 720 ? 6 : 1;
  const rackLayout = !!view.rack && wall;

  const minSpan = flowCols === 6 ? 3 : flowCols === 1 ? 1 : 2;
  const tiles = cells.map((c, i) => {
    // List mode: a 12/8/6/1-column flow; each tile is told its real width in
    // wall units so it picks the matching layout (no two-column lists in a
    // narrow tile).
    const span = Math.min(flowCols, Math.max(minSpan, Math.ceil(tileSize(c.item).w * flowCols / 12)));
    const style: Record<string, string> = wall
      ? { gridColumn: `${c.x + 1} / span ${c.w}`, gridRow: `${c.y + 1} / span ${c.h}` }
      : { gridColumn: `span ${span}` };
    return (
      <Tile key={c.item.id} d={c.item} unit={unit} focused={kbd && i === focus} style={style}
        w={wall ? c.w : flowCols === 1 ? 4 : Math.floor(span * 12 / flowCols)} h={wall ? c.h : 9}
        tileRef={el => (tileEls.current[i] = el)} onOpen={() => { setFocus(i); openDetail(c.item.id); }} />
    );
  });

  return (
    <div class={`wb ${wall ? 'is-wall' : 'is-flow'}`}>
      <header class="wb-head">
        <Brand />
        <span class="wb-site">{view.site}</span>
        {view.demo && <span class="demo-badge">DEMO DATA</span>}
        <nav class="wb-tabs" aria-label="Boards">
          {boards.map((b, i) => (
            <button key={b.id} class={b.id === view.board.id ? 'on' : ''} onClick={() => pickBoard(b.id)} tabIndex={wall ? -1 : 0}>
              {wall && <span class="num">{i + 1}</span>}{b.name}
            </button>
          ))}
        </nav>
        {boards.some(b => b.id === 'temps') && (
          <button
            class={`wb-temp-btn ${view.board.id === 'temps' ? 'on' : ''}`}
            onClick={() => pickBoard(view.board.id === 'temps' ? (boards.find(b => b.id !== 'temps')?.id ?? 'overview') : 'temps')}
            tabIndex={wall ? -1 : 0}
            title="Temperature line graphs (24–48h)"
          >
            <Icon name="thermometer" />
            <span>Temps</span>
            {s.ambient && <b class="num">{temp(s.ambient.value, unit)}°</b>}
          </button>
        )}
        <div class="wb-counts num">
          <span class={s.offline ? 'st-critical' : 'st-ok'}><Icon name={s.offline ? 'offline' : 'ok'} />{s.online}/{s.total}</span>
          {alerts > 0 && <span class={s.critical ? 'st-critical' : 'st-warning'}><Icon name={s.critical ? 'critical' : 'warning'} />{alerts}</span>}
          {s.stale > 0 && <span class="st-stale"><Icon name="stale" />{s.stale}</span>}
        </div>
        {!wall && (view.links?.length ?? 0) > 0 && (
          <div class="wb-links">{view.links!.map(l => <a key={l.url} href={l.url} target="_blank" rel="noreferrer">{l.label}</a>)}</div>
        )}
        <span class="wb-time"><b class="num">{clock(now, view.settings.clock24h)}</b><small>{dateLine(now)}</small></span>
        {!isDisplay && !preview && (
          <>
            <a class="wb-icon" href={wall ? '/?mode=list' : '/?mode=tv'} title={wall ? 'List layout' : 'TV layout'} aria-label="Toggle layout"><Icon name={wall ? 'list' : 'tv'} /></a>
            {role === 'admin' && <a class="wb-icon" href="/admin" onClick={e => { e.preventDefault(); navigate('/admin'); }} title="Administration" aria-label="Administration"><Icon name="settings" /></a>}
          </>
        )}
      </header>

      <ThermalStrip s={s} unit={unit} onOpen={openDetail} onOpenTemps={boards.some(b => b.id === 'temps') ? () => pickBoard('temps') : undefined} tempsActive={view.board.id === 'temps'} />

      {!connected && (
        <div class="banner stale" role="status"><Icon name="stale" />Connection to RackLume lost — showing data from {clock(new Date(view.at), view.settings.clock24h)} ({age(view.at)}). Reconnecting…</div>
      )}
      {connected && (view.sources.failed?.length ?? 0) > 0 && (
        <div class="banner stale" role="status"><Icon name="stale" />Not responding: {view.sources.failed!.join(', ')} — affected devices show as stale.</div>
      )}

      {isTempsLayout ? (
        <div class="wb-main">
          <TempsView
            unit={unit}
            clock24h={view.settings.clock24h}
            wall={wall}
            role={role}
            thermal={view.settings.thermal}
            page={pg}
            onPages={setTempsPages}
            onOpenDevice={openDetail}
          />
        </div>
      ) : (
        <div class={`wb-main ${rackLayout ? 'with-rack' : ''}`}>
          {rackLayout && <RackView rack={view.rack!} devices={byId} unit={unit} highlight={focusedId} onOpen={openDetail} />}
          <main ref={areaRef} class={`board ${wall ? 'grid' : 'flow'}`} aria-label={view.board.name}
            style={wall ? { gridTemplateColumns: `repeat(${grid.cols}, minmax(0, 1fr))`, gridTemplateRows: `repeat(${grid.rows}, minmax(0, 1fr))`, opacity: connected ? 1 : .7 } : { gridTemplateColumns: `repeat(${flowCols}, minmax(0, 1fr))` }}>
            {cells.length === 0 && (
              <div class="empty" style={{ gridColumn: '1 / -1', gridRow: '1 / -1' }}>
                <Icon name={view.board.filter.problems ? 'ok' : 'grid'} />
                <b>{view.board.filter.problems ? 'Nothing needs attention' : 'No devices on this board'}</b>
                {role === 'admin' && !view.board.filter.problems && <span class="muted">Add integrations or edit this board in Administration.</span>}
              </div>
            )}
            {tiles}
          </main>
        </div>
      )}

      <footer class="wb-foot">
        <Ticker problems={problems} onOpen={openDetail} />
        {wall && (
          <span class="pager" aria-label={`${view.board.name}, page ${pg + 1} of ${totalPages}`}>
            {totalPages > 1 && Array.from({ length: totalPages }, (_, i) => <i key={i} class={i === pg ? 'on' : ''} />)}
            {paused && <span><Icon name="pause" />paused</span>}
          </span>
        )}
        {wall && <span class="wb-hint">{kbd ? 'OK details · ◀ ▶ pages · 1–9 boards' : ''}</span>}
      </footer>

      {detail && <Detail id={detail} unit={unit} onClose={closeDetail} />}
      {identify && view.display && <div class="identify">{view.display.name}<small>{view.board.name}</small></div>}
    </div>
  );
}

/** Issues across the whole site, cycling so every one gets screen time. */
function Ticker({ problems, onOpen }: { problems: NonNullable<ViewPayload['summary']['problems']>; onOpen: (id: string) => void }) {
  const [start, setStart] = useState(0);
  const per = 3;
  useEffect(() => {
    if (problems.length <= per) { setStart(0); return; }
    const t = setInterval(() => setStart(s => (s + per) % problems.length), 8000);
    return () => clearInterval(t);
  }, [problems.length]);
  if (!problems.length) return <div class="ticker ok"><Icon name="ok" />All systems normal</div>;
  const shown = Array.from({ length: Math.min(per, problems.length) }, (_, i) => problems[(start + i) % problems.length]);
  return (
    <div class="ticker" role="status" aria-live="polite">
      <span class="ticker-n num">{problems.length} {problems.length === 1 ? 'issue' : 'issues'}</span>
      {shown.map(p => (
        <button key={p.deviceId} class={`tk ${p.status}`} onClick={() => onOpen(p.deviceId)} tabIndex={-1}>
          <Tag status={p.status} short /><b>{p.name}</b><span>{p.text}</span>
        </button>
      ))}
    </div>
  );
}

export function Brand() {
  return (
    <span class="brand">
      <svg class="brand-mark" viewBox="0 0 32 32" aria-hidden="true">
        <rect x="5" y="4" width="22" height="24" rx="2" fill="none" stroke="currentColor" stroke-width="2" />
        <rect x="9" y="8.5" width="14" height="3" rx="1" fill="var(--accent)" />
        <rect x="9" y="14.5" width="14" height="3" rx="1" fill="currentColor" opacity=".55" />
        <rect x="9" y="20.5" width="9" height="3" rx="1" fill="var(--warn)" />
      </svg>
      <span>RackLume</span>
    </span>
  );
}
