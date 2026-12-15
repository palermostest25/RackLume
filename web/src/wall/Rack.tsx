// SPDX-License-Identifier: MIT
// Rack elevation: a front view of the rack where every monitored unit shows
// its status LED, its key temperature, and a faceplate drawn from live data
// (drive bays tinted by temperature, switch port LEDs).
import type { CardDevice, Rack, RackSlot } from '../types';
import { heat, heatColor, temp, tempDefaults, type Unit } from '../format';

function primaryTemp(d?: CardDevice): { v: number; role: string; warn?: number; crit?: number } | undefined {
  if (!d) return undefined;
  const t = d.temps?.find(s => s.id === d.primarySensor && s.valid && s.value !== undefined)
    ?? d.temps?.find(s => s.valid && s.value !== undefined);
  if (t) return { v: t.value!, role: t.role, warn: t.warn, crit: t.crit };
  const disk = d.disks?.reduce<number | undefined>((m, x) => x.temperature !== undefined && (m === undefined || x.temperature > m) ? x.temperature : m, undefined);
  return disk !== undefined ? { v: disk, role: 'disk' } : undefined;
}

function Face({ slot, d, unit }: { slot: RackSlot; d?: CardDevice; unit: Unit }) {
  const style = slot.style || guessStyle(d);
  if (d?.network?.ports?.length) {
    return <span class="rf-ports">{d.network.ports.slice(0, 28).map(p => <i key={p.n} class={p.up ? 'up' : ''} />)}</span>;
  }
  const disks = d?.disks?.filter(x => x.temperature !== undefined) ?? [];
  if (disks.length && slot.height >= 1) {
    return (
      <span class="rf-bays">
        {disks.slice(0, 16).map(x => {
          const [w, c] = tempDefaults('disk', x.type);
          return <i key={x.id} class={x.status !== 'ok' ? 'bad' : ''} style={{ background: heatColor(heat(x.temperature, w, c)) }} />;
        })}
      </span>
    );
  }
  if (style === 'patch') return <span class="rf-patch">{Array.from({ length: 24 }, (_, i) => <i key={i} />)}</span>;
  if (style === 'ups' && d?.ups?.charge !== undefined) return <span class="rf-batt"><i style={{ width: `${d.ups.charge}%` }} /></span>;
  return <span class="rf-vent" />;
}

function guessStyle(d?: CardDevice): string {
  if (!d) return 'blank';
  if (d.ups) return 'ups';
  if (d.network?.wan) return 'router';
  if (d.kind === 'network') return 'switch';
  if (d.kind === 'storage') return 'storage';
  return 'server';
}

export function RackView({ rack, devices, unit, highlight, onOpen }: { rack: Rack; devices: Map<string, CardDevice>; unit: Unit; highlight?: string; onOpen: (id: string) => void }) {
  const units = Math.max(1, rack.units || 24);
  const slots = rack.slots ?? [];
  return (
    <section class="rack" aria-label={rack.name} style={{ '--units': units } as any}>
      <div class="rack-title">{rack.name}<span class="num">{units}U</span></div>
      <div class="rack-body">
        <div class="rack-rail" aria-hidden="true">
          {Array.from({ length: units }, (_, i) => <span key={i} class="num">{units - i}</span>)}
        </div>
        <div class="rack-bay">
          {Array.from({ length: units }, (_, i) => <i key={i} class="rack-u" style={{ gridRow: `${i + 1}` }} />)}
          {slots.map(sl => {
            const d = sl.deviceId ? devices.get(sl.deviceId) : undefined;
            const top = units - (sl.u + Math.max(1, sl.height) - 1) + 1;
            if (top < 1 || sl.u < 1) return null;
            const t = primaryTemp(d);
            const [dw, dc] = t ? tempDefaults(t.role) : [0, 0];
            const name = sl.label || d?.name || (sl.deviceId?.startsWith('host:') ? sl.deviceId.slice(5) : sl.deviceId) || '';
            const pending = sl.deviceId && !d;
            return (
              <div key={sl.id} class={`ru st-${sl.style || guessStyle(d)} ${d ? 's-' + d.status : pending ? 'pending' : 'passive'} ${highlight && highlight === d?.id ? 'hl' : ''} h${Math.min(sl.height, 4)}`}
                style={{ gridRow: `${top} / span ${Math.max(1, sl.height)}` }}
                onClick={d ? () => onOpen(d.id) : undefined} title={pending ? `${name}: waiting for data` : name}>
                {d && <i class="ru-led" />}
                <span class="ru-name">{name}</span>
                <Face slot={sl} d={d} unit={unit} />
                {t && <span class="ru-t num" style={{ color: heatColor(heat(t.v, t.warn ?? dw, t.crit ?? dc)) }}>{temp(t.v, unit)}°</span>}
                {pending && <span class="ru-t muted">waiting</span>}
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
