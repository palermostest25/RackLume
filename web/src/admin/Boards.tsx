// SPDX-License-Identifier: MIT
import { useEffect, useRef, useState } from 'preact/hooks';
import { api } from '../api';
import type { Board } from '../types';
import { Field, KINDS, Msg, checked, downloadJSON, pickJSON, useAction, useAdminState, val } from './common';

const SUMMARY_TILES = ['ambient', 'humidity', 'hottest', 'ups', 'alerts'];
const METRICS = ['cpu', 'memory', 'storage', 'gpu', 'disks', 'ups', 'network', 'fans', 'power'];

export function Boards() {
  const { st, err, reload } = useAdminState();
  const [boards, setBoards] = useState<Board[] | null>(null);
  const [sel, setSel] = useState(0);
  const [dirty, setDirty] = useState(false);
  const [res, setRes] = useState<'720' | '1080'>('1080');
  const [previewKey, setPreviewKey] = useState(0);
  const a = useAction();
  useEffect(() => { if (st && !dirty) setBoards(JSON.parse(JSON.stringify(st.boards))); }, [st]);
  if (!st || !boards) return <p class="muted">{err || 'Loading…'}</p>;
  const b = boards[Math.min(sel, boards.length - 1)];
  const upd = (patch: Partial<Board>) => { setBoards(boards.map((x, i) => i === sel ? { ...x, ...patch } : x)); setDirty(true); };
  const devs = (st.devices ?? []).filter(d => d.state === 'visible');
  const name = (id: string) => devs.find(d => d.device.id === id)?.device.name ?? id;

  const save = () => a.run(async () => { await api.put('/api/admin/boards', boards); setDirty(false); await reload(); setPreviewKey(k => k + 1); return 'Boards saved. Displays update within seconds.'; });
  const add = () => {
    const id = 'board-' + Math.random().toString(36).slice(2, 7);
    setBoards([...boards, { id, name: 'New board', mode: 'custom', filter: {}, devices: [], columns: 0, rows: 0, compact: false, rotateSec: 0, summary: ['ambient', 'ups'] }]);
    setSel(boards.length); setDirty(true);
  };
  const remove = () => { if (confirm(`Delete board "${b.name}"?`)) { setBoards(boards.filter((_, i) => i !== sel)); setSel(0); setDirty(true); } };
  const reset = () => a.run(async () => { await api.post(`/api/admin/boards/${b.id}/reset`); setDirty(false); await reload(); setPreviewKey(k => k + 1); return 'Board reset.'; });
  const moveBoard = (d: -1 | 1) => { const j = sel + d; if (j < 0 || j >= boards.length) return; const n = [...boards];[n[sel], n[j]] = [n[j], n[sel]]; setBoards(n); setSel(j); setDirty(true); };
  const exp = () => a.run(async () => { downloadJSON('racklume-boards.json', await api.get('/api/admin/export?boards=only')); });
  const imp = () => a.run(async () => { const data = await pickJSON(); await api.post('/api/admin/import', data); setDirty(false); await reload(); return 'Imported.'; });

  // Order list: custom boards list devices explicitly; auto boards use it as preferred order.
  const order = b.devices ?? [];
  const candidates = devs.filter(d => !order.includes(d.device.id) && (b.mode === 'custom' || !b.filter.kinds?.length || b.filter.kinds.includes(d.device.kind)));

  return (
    <>
      <h1>Boards</h1>
      <p class="lead">A board is a set of devices and a layout. Displays show one board and page through it; the remote’s left/right at the edge moves to the next board.</p>
      <div class="btns" style={{ marginBottom: '1rem' }}>
        {boards.map((x, i) => <button key={x.id} class={`btn sm ${i === sel ? 'primary' : ''}`} onClick={() => setSel(i)}>{x.name}</button>)}
        <button class="btn sm" onClick={add}>+ New board</button>
        <span style={{ flex: 1 }} />
        <button class="btn sm" onClick={exp}>Export</button>
        <button class="btn sm" onClick={imp}>Import</button>
      </div>
      <div class="two">
        <div>
          <div class="box">
            <div class="form-grid">
              <Field label="Name"><input class="input" value={b.name} onInput={e => upd({ name: val(e) })} /></Field>
              <Field label="Devices"><select class="input" value={b.mode} onChange={e => upd({ mode: val(e) as Board['mode'] })}>
                <option value="auto">Automatic (by kind / problems)</option><option value="custom">Hand-picked list</option></select></Field>
            </div>
            {b.mode === 'auto' && (
              <>
                <Field label="Include kinds" help="None ticked = every kind.">
                  <div class="btns">{KINDS.map(k => <label key={k} class="check" style={{ margin: 0 }}><input type="checkbox" checked={b.filter.kinds?.includes(k) ?? false}
                    onChange={e => { const s = new Set(b.filter.kinds ?? []); if (checked(e)) s.add(k); else s.delete(k); upd({ filter: { ...b.filter, kinds: [...s] } }); }} />{k}</label>)}</div>
                </Field>
                <label class="check"><input type="checkbox" checked={!!b.filter.problems} onChange={e => upd({ filter: { ...b.filter, problems: checked(e) } })} /> Only devices with problems (warning, critical, stale, offline)</label>
              </>
            )}
            <div class="form-grid">
              <Field label="Columns" help="0 = fit to screen"><input class="input" type="number" min={0} max={8} value={b.columns} onInput={e => upd({ columns: Number(val(e)) || 0 })} /></Field>
              <Field label="Rows" help="0 = fit to screen"><input class="input" type="number" min={0} max={6} value={b.rows} onInput={e => upd({ rows: Number(val(e)) || 0 })} /></Field>
              <Field label="Auto-rotate pages (seconds)" help="0 = off. Pauses after remote input."><input class="input" type="number" min={0} max={600} value={b.rotateSec} onInput={e => upd({ rotateSec: Number(val(e)) || 0 })} /></Field>
            </div>
            <label class="check"><input type="checkbox" checked={b.compact} onChange={e => upd({ compact: checked(e) })} /> Compact cards (more per page)</label>
            <Field label="Summary strip">
              <div class="btns">{SUMMARY_TILES.map(t => <label key={t} class="check" style={{ margin: 0 }}><input type="checkbox" checked={b.summary?.includes(t) ?? false}
                onChange={e => { const s = (b.summary ?? []).filter(x => x !== t); if (checked(e)) s.push(t); upd({ summary: SUMMARY_TILES.filter(x => s.includes(x)) }); }} />{t}</label>)}</div>
            </Field>
            <div class="form-grid">
              <Field label="Rack temperature from" help="Automatic uses the first ambient/inlet sensor.">
                <select class="input" value={b.ambient ?? ''} onChange={e => upd({ ambient: val(e) || undefined })}><option value="">Automatic</option>
                  {devs.flatMap(d => (d.device.temps ?? []).filter(t => ['ambient', 'inlet', 'exhaust'].includes(t.role)).map(t => <option key={d.device.id + '/' + t.id} value={`${d.device.id}/${t.id}`}>{d.device.name} — {t.label}</option>))}</select></Field>
              <Field label="UPS tile from"><select class="input" value={b.ups ?? ''} onChange={e => upd({ ups: val(e) || undefined })}><option value="">Automatic</option>
                {devs.filter(d => d.device.ups).map(d => <option key={d.device.id} value={d.device.id}>{d.device.name}</option>)}</select></Field>
            </div>
          </div>

          <div class="box">
            <div class="box-head"><h3>{b.mode === 'custom' ? 'Devices on this board' : 'Preferred order'}</h3><span class="muted">{b.mode === 'custom' ? 'Drag or use arrows to order.' : 'Listed devices come first; others follow by status.'}</span></div>
            <OrderList ids={order} name={name} cards={b.cards ?? {}} onChange={(ids, cards) => upd({ devices: ids, cards })} />
            {candidates.length > 0 && (
              <div class="btns" style={{ marginTop: '.6rem' }}>
                <select class="input" id="addDev" style={{ maxWidth: '20rem' }} aria-label="Add device">{candidates.map(d => <option key={d.device.id} value={d.device.id}>{d.device.name}</option>)}</select>
                <button class="btn sm" onClick={() => { const v = (document.getElementById('addDev') as HTMLSelectElement).value; upd({ devices: [...order, v] }); }}>Add</button>
                {b.mode === 'custom' && <button class="btn sm" onClick={() => upd({ devices: [...order, ...candidates.map(d => d.device.id)] })}>Add all</button>}
              </div>
            )}
          </div>

          <div class="btns">
            <button class="btn primary" disabled={!dirty || a.busy} onClick={save}>Save boards</button>
            <button class="btn" disabled={!dirty} onClick={() => { setBoards(JSON.parse(JSON.stringify(st.boards))); setDirty(false); }}>Discard changes</button>
            <button class="btn sm" onClick={() => moveBoard(-1)} aria-label="Move board left">◀</button>
            <button class="btn sm" onClick={() => moveBoard(1)} aria-label="Move board right">▶</button>
            {b.builtIn ? <button class="btn danger" onClick={reset}>Reset to default</button> : <button class="btn danger" onClick={remove}>Delete board</button>}
          </div>
          <Msg m={a.msg} />
        </div>

        <div>
          <div class="box-head"><h3>Preview</h3>
            <div class="btns">{(['720', '1080'] as const).map(r => <button key={r} class={`btn sm ${res === r ? 'primary' : ''}`} onClick={() => setRes(r)}>{r}p</button>)}</div>
            <span class="muted">{dirty ? 'Save to update the preview.' : 'Live.'}</span></div>
          <Preview board={b.id} res={res} k={previewKey} />
        </div>
      </div>
    </>
  );
}

function Preview({ board, res, k }: { board: string; res: '720' | '1080'; k: number }) {
  const wrap = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(600);
  useEffect(() => {
    const f = () => wrap.current && setW(wrap.current.clientWidth);
    f(); addEventListener('resize', f);
    return () => removeEventListener('resize', f);
  }, []);
  const [vw, vh] = res === '720' ? [1280, 720] : [1920, 1080];
  const scale = w / vw;
  return (
    <div class="preview-wrap" ref={wrap} style={{ height: vh * scale }}>
      <iframe key={`${board}-${res}-${k}`} title="Board preview" src={`/?board=${encodeURIComponent(board)}&preview=1`} width={vw} height={vh} style={{ transform: `scale(${scale})` }} />
    </div>
  );
}

function OrderList({ ids, name, cards, onChange }: { ids: string[]; name: (id: string) => string; cards: NonNullable<Board['cards']>; onChange: (ids: string[], cards: NonNullable<Board['cards']>) => void }) {
  const [drag, setDrag] = useState<number | null>(null);
  const mv = (i: number, j: number) => { if (j < 0 || j >= ids.length) return; const n = [...ids]; const [x] = n.splice(i, 1); n.splice(j, 0, x); onChange(n, cards); };
  if (!ids.length) return <p class="muted">No devices listed.</p>;
  return (
    <ul class="order-list">
      {ids.map((id, i) => {
        const c = cards[id] ?? {};
        const setCard = (patch: { wide?: boolean; metrics?: string[] }) => {
          const nc = { ...c, ...patch };
          const next = { ...cards, [id]: nc };
          if (!nc.wide && !nc.metrics?.length) delete next[id];
          onChange(ids, next);
        };
        return (
          <li key={id} draggable class={drag === i ? 'drag' : ''} onDragStart={() => setDrag(i)} onDragEnd={() => setDrag(null)}
            onDragOver={e => e.preventDefault()} onDrop={e => { e.preventDefault(); if (drag !== null) mv(drag, i); setDrag(null); }}>
            <span class="grip" aria-hidden="true">⠿</span>
            <span class="name">{name(id)}</span>
            <label class="check" style={{ margin: 0, fontSize: '12px' }} title="Card spans two columns"><input type="checkbox" checked={!!c.wide} onChange={e => setCard({ wide: checked(e) || undefined })} />wide</label>
            <select class="input" style={{ width: '8.5rem', padding: '.2rem' }} aria-label="Card metrics" title="Metrics shown on the card (automatic = all available)"
              value="" onChange={e => { const m = val(e); if (!m) return; if (m === '*') { setCard({ metrics: undefined }); return; } const s = new Set(c.metrics ?? []); if (s.has(m)) s.delete(m); else s.add(m); setCard({ metrics: METRICS.filter(x => s.has(x)) }); }}>
              <option value="">{c.metrics?.length ? c.metrics.join(',') : 'all metrics'}</option>
              <option value="*">all metrics</option>
              {METRICS.map(m => <option key={m} value={m}>{c.metrics?.includes(m) ? '✓ ' : ''}{m}</option>)}
            </select>
            <button class="btn sm" onClick={() => mv(i, i - 1)} aria-label={`Move ${name(id)} up`}>▲</button>
            <button class="btn sm" onClick={() => mv(i, i + 1)} aria-label={`Move ${name(id)} down`}>▼</button>
            <button class="btn sm danger" onClick={() => onChange(ids.filter(x => x !== id), cards)} aria-label={`Remove ${name(id)}`}>✕</button>
          </li>
        );
      })}
    </ul>
  );
}
