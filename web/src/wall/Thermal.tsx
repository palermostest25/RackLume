// SPDX-License-Identifier: MIT
// The always-visible strip under the header: every temperature that matters
// in the rack at a glance, plus the Internet connection and the UPS.
import type { Summary, ThermalRow, TempPoint } from '../types';
import { Icon } from '../icons';
import { bits, duration, heat, heatColor, pct, temp, tempDefaults, type Unit, coolerMode, onOff } from '../format';

function Reading({ p, role, unit, label }: { p?: TempPoint; role: string; unit: Unit; label: string }) {
  if (!p) return null;
  const [dw, dc] = tempDefaults(role);
  const col = heatColor(heat(p.value, p.warn ?? dw, p.crit ?? dc));
  return (
    <span class="th-r" title={`${label}: ${p.label}`}>
      <span class="th-k">{label}</span>
      <span class="th-v num" style={{ color: col }}>{temp(p.value, unit)}°</span>
    </span>
  );
}

function Cell({ r, unit, onOpen }: { r: ThermalRow; unit: Unit; onOpen?: (id: string) => void }) {
  const worst = [r.cpu, r.disk, r.air].some(p => p?.status === 'critical') ? 'critical' : [r.cpu, r.disk, r.air].some(p => p?.status === 'warning') ? 'warning' : '';
  return (
    <div class={`th-cell ${r.stale ? 'stale' : ''} ${worst}`} onClick={onOpen ? () => onOpen(r.deviceId) : undefined}>
      <span class="th-name">{r.name}</span>
      <span class="th-vals">
        <Reading p={r.cpu} role="cpu" unit={unit} label="CPU" />
        <Reading p={r.disk} role="disk" unit={unit} label={r.disks && r.disks > 1 ? `Disk×${r.disks}` : 'Disk'} />
        <Reading p={r.air} role={r.kind === 'environment' ? 'ambient' : 'board'} unit={unit} label={airLabel(r)} />
      </span>
    </div>
  );
}

function airLabel(r: ThermalRow) {
  const l = r.air?.label ?? '';
  if (/inlet|ambient/i.test(l) || r.kind === 'environment') return 'Air';
  if (r.kind === 'ups') return 'Batt';
  if (r.kind === 'network') return 'Temp';
  return l.length <= 6 ? l : 'Board';
}

export function ThermalStrip({ s, unit, onOpen, onOpenTemps, tempsActive }: { s: Summary; unit: Unit; onOpen?: (id: string) => void; onOpenTemps?: () => void; tempsActive?: boolean }) {
  const rows = s.thermal ?? [];
  const amb = s.ambient;
  const wan = s.wan;
  const ups = s.ups;
  const cooler = s.cooler;
  if (!rows.length && !wan && !ups && !cooler) return null;
  return (
    <section class="thermal" aria-label="Temperatures">
      {amb && (
        <div class={`th-amb ${amb.stale ? 'stale' : ''}`} onClick={onOpen && amb.deviceId ? () => onOpen(amb.deviceId!) : undefined}>
          <span class="th-k">Rack air</span>
          <b class="num" style={{ color: heatColor(heat(amb.value, ...tempDefaults('ambient'))) }}>{temp(amb.value, unit)}°</b>
          <span class="th-sub">{amb.label}</span>
        </div>
      )}
      <div class="th-cells">
        {rows.map(r => <Cell key={r.deviceId} r={r} unit={unit} onOpen={onOpen} />)}
      </div>
      {onOpenTemps && !tempsActive && (
        <button class="th-graphs-btn" onClick={onOpenTemps} title="Open 24–48h temperature line graphs">
          <Icon name="thermometer" />
          <span>Graphs</span>
        </button>
      )}
      {wan && (
        <div class={`th-wan ${wan.status}`} onClick={onOpen ? () => onOpen(wan.deviceId) : undefined}>
          <span class="th-k"><Icon name="globe" />Internet</span>
          <b class="num">{wan.state !== 'up' ? 'DOWN' : wan.latencyMs !== undefined ? <>{Math.round(wan.latencyMs)}<small>ms</small></> : 'up'}</b>
          <span class="th-sub num">{wan.state === 'up' ? `↓ ${bits(wan.inBps)}  ↑ ${bits(wan.outBps)}` : wan.isp ?? ''}</span>
        </div>
      )}
      {cooler && (
        <div class={`th-ups th-cooler ${cooler.status} ${cooler.on === true ? 'on' : ''}`} onClick={onOpen ? () => onOpen(cooler.deviceId) : undefined}>
          <span class="th-k"><Icon name="cooler" />Cooler</span>
          <b class="num">{onOff(cooler.on)}</b>
          <span class="th-sub">{[coolerMode(cooler.mode), cooler.powerW !== undefined ? `${Math.round(cooler.powerW)} W` : ''].filter(Boolean).join(' · ')}</span>
        </div>
      )}
      {ups && (
        <div class={`th-ups ${ups.status}`} onClick={onOpen ? () => onOpen(ups.deviceId) : undefined}>
          <span class="th-k"><Icon name="ups" />UPS</span>
          <b class="num">{ups.charge !== undefined ? <>{Math.round(ups.charge)}<small>%</small></> : ups.text}</b>
          <span class="th-sub">{/online|on line|OL/i.test(ups.text) ? 'mains' : ups.text}{ups.runtimeSec !== undefined ? ` · ${duration(ups.runtimeSec)}` : ''}</span>
        </div>
      )}
    </section>
  );
}

export { pct };
