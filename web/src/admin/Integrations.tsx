// SPDX-License-Identifier: MIT
import { useState } from 'preact/hooks';
import { api } from '../api';
import { age } from '../format';
import { temp } from '../format';
import { Drawer, Field, Msg, checked, useAction, useAdminState, val, type Integration, type Spec } from './common';

interface TestResult { ok: boolean; error?: string; ms?: number; devices?: { name: string; kind: string; temps?: { label: string; value?: number }[]; summary: string }[] }

export function Integrations() {
  const { st, err, reload } = useAdminState(10000);
  const [edit, setEdit] = useState<{ spec: Spec; it?: Integration } | null>(null);
  if (!st) return <p class="muted">{err || 'Loading…'}</p>;
  const ints = st.integrations ?? [];
  const specOf = (t: string) => st.specs.find(s => s.type === t)!;
  return (
    <>
      <h1>Integrations</h1>
      <p class="lead">Data sources RackLume reads from. RackLume only reads: it never changes settings on your devices. The one thing it can switch is the rack cooler, through RackPilot, when an administrator asks.</p>
      <div class="box tbl-wrap">
        {ints.length === 0 ? <p class="muted">No integrations yet. The wallboard shows DEMO data until one produces devices.</p> : (
          <table class="tbl"><thead><tr><th>Name</th><th>Type</th><th>Status</th><th>Devices</th><th>Last success</th><th /></tr></thead><tbody>
            {ints.map(i => {
              const s = i.status;
              const state = !i.enabled ? <span class="muted">Disabled</span> : s?.lastError ? <span class="st-critical" title={s.lastError}>Error: {s.lastError}</span>
                : s?.lastSuccess && !s.lastSuccess.startsWith('0001') ? <span class="st-ok">OK ({s.durationMs} ms)</span> : <span class="muted">Waiting…</span>;
              return (
                <tr key={i.id}>
                  <td><b>{i.name}</b>{i.managed && <span class="tag" style={{ marginLeft: '.4rem' }}>env</span>}</td>
                  <td>{specOf(i.type)?.label ?? i.type}</td>
                  <td style={{ maxWidth: '28rem' }}>{state}</td>
                  <td class="num">{s?.devices ?? 0}</td>
                  <td>{s?.lastSuccess && !s.lastSuccess.startsWith('0001') ? age(s.lastSuccess) : '—'}</td>
                  <td>{i.managed ? <span class="muted" title="Configured by environment variables in compose">managed</span> : <button class="btn sm" onClick={() => setEdit({ spec: specOf(i.type), it: i })}>Edit</button>}</td>
                </tr>
              );
            })}
          </tbody></table>
        )}
      </div>
      <h2>Add an integration</h2>
      <div class="form-grid" style={{ gap: '1rem' }}>
        {st.specs.map(s => (
          <div class="box" key={s.type} style={{ display: 'flex', flexDirection: 'column', gap: '.5rem' }}>
            <h3 style={{ margin: 0, fontSize: '1rem' }}>{s.label}</h3>
            <p class="muted" style={{ margin: 0, flex: 1, fontSize: '14px' }}>{s.description}</p>
            <div><button class="btn sm primary" onClick={() => setEdit({ spec: s })}>Add</button></div>
          </div>
        ))}
      </div>
      {edit && <IntegrationForm spec={edit.spec} it={edit.it} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); reload(); }} />}
    </>
  );
}

function IntegrationForm({ spec, it, onClose, onSaved }: { spec: Spec; it?: Integration; onClose: () => void; onSaved: () => void }) {
  const init: Record<string, unknown> = {};
  for (const f of spec.fields) if (!f.secret) init[f.key] = it?.config?.[f.key] ?? f.default ?? (f.kind === 'bool' ? false : '');
  const [cfg, setCfg] = useState(init);
  const [secrets, setSecrets] = useState<Record<string, string>>({});
  const [name, setName] = useState(it?.name ?? spec.label);
  const [enabled, setEnabled] = useState(it?.enabled ?? true);
  const [interval, setInterval_] = useState(it?.intervalSec || spec.defaultIntervalSec);
  const [test, setTest] = useState<TestResult | null>(null);
  const a = useAction();

  const body = () => {
    const c: Record<string, unknown> = {};
    for (const f of spec.fields) {
      if (f.secret) continue;
      let v = cfg[f.key];
      if (f.kind === 'number') v = v === '' || v === undefined ? undefined : Number(v);
      if (v !== '' && v !== undefined) c[f.key] = v;
    }
    return { id: it?.id ?? '', type: spec.type, name, enabled, intervalSec: Number(interval) || 0, config: c, secrets };
  };
  const doTest = () => a.run(async () => { setTest(null); const r = await api.post<TestResult>('/api/admin/integrations-test', body()); setTest(r); });
  const save = () => a.run(async () => {
    if (it) await api.put(`/api/admin/integrations/${it.id}`, body()); else await api.post('/api/admin/integrations', body());
    onSaved();
  });
  const del = () => { if (it && confirm(`Delete integration "${it.name}"? Its devices will disappear from boards.`)) a.run(async () => { await api.del(`/api/admin/integrations/${it.id}`); onSaved(); }); };

  return (
    <Drawer title={it ? `Edit ${it.name}` : `Add ${spec.label}`} onClose={onClose}>
      <p class="muted">{spec.description}</p>
      <Field label="Name"><input class="input" value={name} onInput={e => setName(val(e))} /></Field>
      <div class="form-grid">
        <Field label="Poll interval (seconds)" help={`Default ${spec.defaultIntervalSec}s. Devices are marked stale after 3 missed polls.`}>
          <input class="input" type="number" min={5} max={3600} value={interval} onInput={e => setInterval_(Number(val(e)))} /></Field>
        <label class="check" style={{ marginTop: '1.6rem' }}><input type="checkbox" checked={enabled} onChange={e => setEnabled(checked(e))} /> Enabled</label>
      </div>
      {spec.fields.map(f => {
        if (f.secret) {
          const set = it?.secretsSet?.[f.key];
          return (
            <Field key={f.key} label={f.label + (f.required ? ' *' : '')} help={<>{f.help}{set ? ' Stored encrypted. Leave blank to keep the current value.' : ''}</>}>
              <input class="input" type="password" autocomplete="new-password" placeholder={set ? '•••••••• (unchanged)' : f.placeholder}
                value={secrets[f.key] ?? ''} onInput={e => setSecrets({ ...secrets, [f.key]: val(e) })} />
            </Field>
          );
        }
        const v = cfg[f.key];
        const upd = (x: unknown) => setCfg({ ...cfg, [f.key]: x });
        if (f.kind === 'bool') return <label key={f.key} class="check"><input type="checkbox" checked={!!v} onChange={e => upd(checked(e))} /> {f.label}{f.help && <small class="muted"> — {f.help}</small>}</label>;
        return (
          <Field key={f.key} label={f.label + (f.required ? ' *' : '')} help={f.help}>
            {f.kind === 'select' ? <select class="input" value={String(v ?? '')} onChange={e => upd(val(e))}>{(f.options ?? []).map(o => <option key={o} value={o}>{o}</option>)}</select>
              : f.kind === 'textarea' ? <textarea class="input" placeholder={f.placeholder} value={String(v ?? '')} onInput={e => upd(val(e))} />
                : <input class="input" type={f.kind === 'number' ? 'number' : f.kind === 'url' ? 'url' : 'text'} placeholder={f.placeholder} value={String(v ?? '')} onInput={e => upd(val(e))} />}
          </Field>
        );
      })}
      <div class="btns">
        <button class="btn" onClick={doTest} disabled={a.busy}>Test connection</button>
        <button class="btn primary" onClick={save} disabled={a.busy}>Save</button>
        {it && <button class="btn danger" onClick={del} disabled={a.busy}>Delete</button>}
        {a.busy && <span class="muted">Working…</span>}
      </div>
      <Msg m={a.msg} />
      {test && (test.ok ? (
        <div class="msg ok">
          Connected in {test.ms} ms — found {test.devices?.length ?? 0} device(s):
          <ul style={{ margin: '.4rem 0 0', paddingLeft: '1.2rem' }}>
            {(test.devices ?? []).slice(0, 20).map((d, i) => <li key={i}><b>{d.name}</b> ({d.kind}){d.summary && ` — ${d.summary}`}{(d.temps ?? []).length > 0 && ` — ${d.temps!.slice(0, 4).map(t => `${t.label} ${temp(t.value)}°`).join(', ')}`}</li>)}
          </ul>
        </div>
      ) : <div class="msg err">Test failed{test.ms !== undefined ? ` after ${test.ms} ms` : ''}: {test.error}</div>)}
    </Drawer>
  );
}
