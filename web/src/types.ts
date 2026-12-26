// SPDX-License-Identifier: MIT
// Mirrors internal/model and internal/web JSON shapes.

export type Status = 'ok' | 'warning' | 'critical' | 'stale' | 'offline' | 'unknown';
export type Kind = 'server' | 'storage' | 'network' | 'ups' | 'environment' | 'bmc' | 'service' | 'other';

export interface Reason { code: string; severity: 'info' | 'warning' | 'critical'; text: string }
export interface Sensor {
  id: string; label: string; role: string; value?: number; unit: string; source: string; valid: boolean;
  warn?: number; crit?: number; status?: Status; hidden?: boolean; group?: string;
}
export interface Usage { used: number; total: number; percent?: number }
export interface Volume { id: string; name: string; kind: string; usage?: Usage; health?: string; status: Status; notes?: string[]; shared?: boolean }
export interface Disk { id: string; device: string; model?: string; serial?: string; type?: string; sizeBytes?: number; temperature?: number; health?: string; status: Status; notes?: string[]; pool?: string }
export interface GPU { id: string; name: string; temperature?: number; hotspot?: number; utilization?: number; memory?: Usage; powerW?: number }
export interface UPS { onBattery: boolean; lowBattery: boolean; statusText: string; charge?: number; runtimeSec?: number; loadPercent?: number; inputV?: number; outputV?: number }
/** A rack cooler switched by RackPilot. `on` is null when its state isn't known right now. */
export interface Cooler {
  on: boolean | null; mode: 'on' | 'off' | 'auto' | string; reachable: boolean; canControl: boolean;
  powerW?: number; todayWh?: number; monthWh?: number;
  temperatureC?: number; temperatureAt?: string; temperatureOld?: boolean;
  onAboveC?: number; offAtOrBelowC?: number; minOnSec?: number;
  canTimer?: boolean; canConfigure?: boolean; autoEnabled?: boolean; autoBlocked?: boolean;
  onSince?: string; minOnUntil?: string; runUntil?: string; autoPausedUntil?: string; reason?: string;
}
export interface Port { n: number; name?: string; up: boolean; speedMbps?: number; poe?: boolean; uplink?: boolean; sfp?: boolean; disabled?: boolean; rateBps?: number }
export interface Network {
  portsUp: number; portsTotal: number; inBps?: number; outBps?: number; errors?: number; uplink?: string;
  wan?: string; wanIp?: string; isp?: string; latencyMs?: number; clients?: number; poeW?: number; ports?: Port[];
}
export interface Guest { id: string; name: string; type: 'vm' | 'ct' | 'app' | 'docker' | string; status: string; cpu?: number; mem?: number; memUsed?: number; detail?: string }
export interface Check { id: string; name: string; group?: string; status: Status; text?: string; latencyMs?: number; certDays?: number; url?: string; since?: string }
export interface Link { label: string; url: string }
export interface Fact { label: string; value: string }
export interface SourceRef { integration: string; type: string; detail?: string; lastSeen: string }
export interface Count { running: number; total: number }

export interface Device {
  id: string; aliases?: string[]; name: string; kind: Kind; subtitle?: string; icon?: string; location?: string; demo?: boolean;
  status: Status; reasons?: Reason[]; lastSeen: string; expectedIntervalSec: number;
  cpu?: number; cpuCount?: number; memory?: Usage; swap?: Usage; uptimeSec?: number;
  temps?: Sensor[]; fans?: Sensor[]; power?: Sensor[]; other?: Sensor[]; primarySensor?: string;
  gpus?: GPU[]; volumes?: Volume[]; disks?: Disk[]; ups?: UPS; network?: Network; cooler?: Cooler;
  guests?: Count; guestList?: Guest[]; apps?: Count; checks?: Check[]; links?: Link[];
  facts?: Fact[]; sources: SourceRef[]; link?: string;
}

/** Wallboard card: the device plus server-side summaries. */
export interface CardDevice extends Device {
  moreVolumes?: number; moreGuests?: number;
  diskSummary?: { count: number; hottest?: number; problems: number };
  fanSummary?: { count: number; min?: number; unit: string; bad: number };
  powerW?: number; humidity?: number; wide?: boolean; metrics?: string[];
  spark?: Record<string, number[]>; guestDots?: string; appDots?: string;
}

export interface Reading { label: string; value: number; unit: string; status: Status; deviceId?: string; stale?: boolean }
export interface TempPoint { label: string; value: number; warn?: number; crit?: number; status: Status }
export interface ThermalRow { deviceId: string; name: string; kind: Kind; status: Status; stale?: boolean; cpu?: TempPoint; disk?: TempPoint; disks?: number; air?: TempPoint }
export interface WAN { deviceId: string; name: string; state: string; ip?: string; isp?: string; latencyMs?: number; inBps?: number; outBps?: number; clients?: number; status: Status }
export interface Summary {
  total: number; online: number; warning: number; critical: number; stale: number; offline: number;
  ambient?: Reading; humidity?: Reading; hottest?: Reading;
  ups?: { name: string; text: string; charge?: number; runtimeSec?: number; status: Status; deviceId: string };
  problems?: { deviceId: string; name: string; status: Status; text: string }[];
  thermal?: ThermalRow[]; wan?: WAN;
  cooler?: { deviceId: string; name: string; on: boolean | null; mode: string; powerW?: number; status: Status };
}

export interface Board {
  id: string; name: string; mode: 'auto' | 'custom'; filter: { kinds?: string[]; problems?: boolean };
  devices?: string[]; columns: number; rows: number; compact: boolean; rotateSec: number; summary: string[];
  ambient?: string; ups?: string; cards?: Record<string, { wide?: boolean; metrics?: string[] }>; builtIn?: boolean;
  layout?: 'grid' | 'rack' | 'temps'; rackId?: string;
}

export interface ThermalConfig {
  retentionHours: number;
  sampleIntervalSec: number;
  defaultWindowHours: number;
  defaultMode: 'simple' | 'detail';
  groupBy: 'device' | 'role' | 'overlay';
  includeDrives?: boolean;
  includeHidden?: boolean;
  showThresholds?: boolean;
  pinnedSensors?: string[];
  hiddenSensors?: string[];
  tvCycleBoards?: boolean;
  tvCycleList?: string[];
  tvRotateSec?: number;
}

export interface TempSample { t: number; v: number }

export interface TempSeriesMeta {
  key: string; deviceId: string; deviceName: string; deviceKind: Kind;
  sensorId: string; label: string; role: string; primary?: boolean; hidden?: boolean;
  diskType?: string; warn?: number; crit?: number; status: Status;
}

export interface TempSeriesOut extends TempSeriesMeta {
  pinned?: boolean;
  current?: number; min?: number; max?: number; avg?: number; delta?: number;
  points: TempSample[];
}

export interface TempQueryResult {
  from: number; to: number; hours: number; retentionHours: number; sampleIntervalSec: number;
  mode: 'simple' | 'detail';
  series: TempSeriesOut[];
  allSensors: TempSeriesMeta[];
  config?: ThermalConfig;
}

export interface RackSlot { id: string; deviceId?: string; label?: string; style?: string; u: number; height: number }
export interface Rack { id: string; name: string; units: number; slots: RackSlot[] | null }

export interface ViewPayload {
  version: number; at: string; site: string; demo: boolean;
  settings: { tempUnit: 'C' | 'F'; clock24h: boolean; theme: string; thermal?: ThermalConfig };
  board: Board; boards: { id: string; name: string }[]; devices: CardDevice[]; summary: Summary;
  display?: { id: string; name: string; command?: string; commandAt?: string }; role: string;
  sources: { total: number; failed?: string[] };
  rack?: Rack; links?: Link[];
}

export interface Session { setupRequired: boolean; siteName: string; theme: string; version: string; role?: string; displayId?: string }
