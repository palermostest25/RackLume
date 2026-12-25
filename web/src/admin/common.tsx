// SPDX-License-Identifier: MIT
import type { ComponentChildren } from 'preact';
import { useCallback, useEffect, useState } from 'preact/hooks';
import { api } from '../api';
import type { Board, Device, Link, Rack, ThermalConfig } from '../types';

export interface Field { key: string; label: string; kind: string; required?: boolean; secret?: boolean; placeholder?: string; help?: string; options?: string[]; default?: unknown }
export interface Spec { type: string; label: string; description: string; defaultIntervalSec: number; fields: Field[] }
export interface IntegrationStatus { lastAttempt: string; lastSuccess: string; lastError?: string; devices: number; durationMs: number }
export interface Integration { id: string; type: string; name: string; enabled: boolean; intervalSec: number; config: Record<string, unknown>; managed?: boolean; secretsSet: Record<string, boolean>; status?: IntegrationStatus }
export interface SensorOverride { label?: string; hidden?: boolean; warn?: number; crit?: number }
export interface Override { name?: string; icon?: string; kind?: string; location?: string; hidden?: boolean; primarySensor?: string; mergeInto?: string; sensors?: Record<string, SensorOverride>; maxVolumes?: number; hiddenVolumes?: string[] }
export interface AdminDevice { device: Device; state: 'visible' | 'hidden' | 'merged'; override?: Override }
export interface Display { id: string; name: string; board: string; createdAt: string; lastSeen: string; lastIp?: string; userAgent?: string; fullyUrl?: string; command?: string; commandAt?: string }
export interface Settings { siteName: string; theme: string; tempUnit: 'C' | 'F'; demoMode: string; publicView: boolean; defaultBoard: string; staleAfterSec: number; offlineAfterSec: number; clock24h: boolean; pulsePublicUrl?: string; thermal?: ThermalConfig }
export interface Notifications { enabled: boolean; ntfyUrl?: string; webhookUrl?: string; debounceSec: number; cooldownSec: number; recovery: boolean; scope: string; minSeverity: string }
export interface AdminState {
  settings: Settings; admin: { username: string }; integrations: Integration[] | null; specs: Spec[]; devices: AdminDevice[] | null;
  suggestions: { from: string; fromName: string; into: string; intoName: string; why: string }[] | null; boards: Board[];
  displays: { display: Display; fullyPasswordSet: boolean; online: boolean }[] | null;
  pendingPairs: { code: string; ip: string; userAgent: string; expires: string }[] | null;
  notifications: Notifications; notifySecrets: Record<string, boolean>; demo: boolean; version: string; pulseVersion: string;
  racks?: Rack[]; links?: Link[] | null;
  enrollments?: { id: string; name: string; hostname: string; kind: string; state: 'waiting' | 'used' | 'expired'; createdAt: string; expiresAt: string; usedAt?: string; usedFrom?: string }[];
  agent?: { pulseUrl: string; tokenSet: boolean; ready: boolean };
  tv?: { versionCode?: number; versionName?: string; sha256?: string; size?: number } | null;
  mobile?: { versionCode?: number; versionName?: string; sha256?: string; size?: number; ios?: { versionName?: string; sha256?: string; size?: number } | null } | null;
}

/** Loads admin state; optionally refreshes on an interval. */
export function useAdminState(pollMs = 0) {
  const [st, setSt] = useState<AdminState | null>(null);
  const [err, setErr] = useState('');
  const load = useCallback(() => api.get<AdminState>('/api/admin/state').then(s => { setSt(s); setErr(''); }).catch(e => setErr(e.message)), []);
  useEffect(() => {
    load();
    if (!pollMs) return;
    const t = setInterval(load, pollMs);
    return () => clearInterval(t);
  }, [pollMs]);
  return { st, err, reload: load };
}

export function Msg({ m }: { m: { kind: 'ok' | 'err' | 'info'; text: string } | null }) {
  return m ? <div class={`msg ${m.kind}`} role={m.kind === 'err' ? 'alert' : 'status'}>{m.text}</div> : null;
}

export type MsgState = { kind: 'ok' | 'err' | 'info'; text: string } | null;

/** Wraps an async action with a busy flag and a result message. */
export function useAction() {
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<MsgState>(null);
  const run = async (fn: () => Promise<string | void>) => {
    setBusy(true); setMsg(null);
    try { const t = await fn(); if (t) setMsg({ kind: 'ok', text: t }); }
    catch (e: any) { setMsg({ kind: 'err', text: e.message || String(e) }); }
    finally { setBusy(false); }
  };
  return { busy, msg, setMsg, run };
}

export function Field({ label, help, children }: { label: string; help?: ComponentChildren; children: ComponentChildren }) {
  return <label class="field"><span>{label}</span>{children}{help && <small>{help}</small>}</label>;
}

export const val = (e: Event) => (e.target as HTMLInputElement).value;
export const checked = (e: Event) => (e.target as HTMLInputElement).checked;
export const num = (e: Event) => { const v = (e.target as HTMLInputElement).value; return v === '' ? undefined : Number(v); };

export function Drawer({ title, onClose, children }: { title: string; onClose: () => void; children: ComponentChildren }) {
  useEffect(() => {
    const k = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    addEventListener('keydown', k);
    return () => removeEventListener('keydown', k);
  }, []);
  return (
    <div class="drawer-bg" onClick={e => { if (e.target === e.currentTarget) onClose(); }}>
      <div class="drawer" role="dialog" aria-modal="true" aria-label={title}>
        <div class="box-head"><h2 style={{ margin: 0, flex: 1 }}>{title}</h2><button class="btn sm" onClick={onClose}>Close</button></div>
        {children}
      </div>
    </div>
  );
}

export function downloadJSON(name: string, data: unknown) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }));
  const a = document.createElement('a');
  a.href = url; a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function pickJSON(): Promise<unknown> {
  return new Promise((res, rej) => {
    const i = document.createElement('input');
    i.type = 'file'; i.accept = 'application/json,.json';
    i.onchange = () => {
      const f = i.files?.[0];
      if (!f) return rej(new Error('no file chosen'));
      f.text().then(t => { try { res(JSON.parse(t)); } catch { rej(new Error('file is not valid JSON')); } });
    };
    i.click();
  });
}

export const KINDS = ['server', 'storage', 'network', 'ups', 'environment', 'bmc', 'service', 'other'];
