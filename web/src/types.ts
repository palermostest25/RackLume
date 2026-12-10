// SPDX-License-Identifier: MIT
// Mirrors internal/model and internal/web JSON shapes.

export type Status = 'ok' | 'warning' | 'critical' | 'stale' | 'offline' | 'unknown';
export type Kind = 'server' | 'storage' | 'network' | 'ups' | 'environment' | 'bmc' | 'other';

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
export interface Network { portsUp: number; portsTotal: number; inBps?: number; outBps?: number; errors?: number; uplink?: string }
export interface Fact { label: string; value: string }
export interface SourceRef { integration: string; type: string; detail?: string; lastSeen: string }

export interface Device {
  id: string; aliases?: string[]; name: string; kind: Kind; subtitle?: string; icon?: string; location?: string; demo?: boolean;
  status: Status; reasons?: Reason[]; lastSeen: string; expectedIntervalSec: number;
  cpu?: number; cpuCount?: number; memory?: Usage; swap?: Usage; uptimeSec?: number;
  temps?: Sensor[]; fans?: Sensor[]; power?: Sensor[]; other?: Sensor[]; primarySensor?: string;
  gpus?: GPU[]; volumes?: Volume[]; disks?: Disk[]; ups?: UPS; network?: Network;
  guests?: { running: number; total: number }; facts?: Fact[]; sources: SourceRef[];
}

export interface CardDevice {
  id: string; name: string; kind: Kind; subtitle?: string; icon?: string; location?: string; status: Status;
  reasons?: Reason[]; lastSeen: string; cpu?: number; cpuCount?: number; memory?: Usage; temps?: Sensor[]; primary?: string;
  gpus?: GPU[]; volumes?: Volume[]; moreVolumes?: number; disks?: { count: number; hottest?: number; problems: number };
  ups?: UPS; network?: Network; fans?: { count: number; min?: number; unit: string; bad: number }; powerW?: number; humidity?: number;
  guests?: { running: number; total: number }; uptimeSec?: number; demo?: boolean; wide?: boolean; metrics?: string[];
}

export interface Reading { label: string; value: number; unit: string; status: Status; deviceId?: string; stale?: boolean }
export interface Summary {
  total: number; online: number; warning: number; critical: number; stale: number; offline: number;
  ambient?: Reading; humidity?: Reading; hottest?: Reading;
  ups?: { name: string; text: string; charge?: number; runtimeSec?: number; status: Status; deviceId: string };
  problems?: { deviceId: string; name: string; status: Status; text: string }[];
}

export interface Board {
  id: string; name: string; mode: 'auto' | 'custom'; filter: { kinds?: string[]; problems?: boolean };
  devices?: string[]; columns: number; rows: number; compact: boolean; rotateSec: number; summary: string[];
  ambient?: string; ups?: string; cards?: Record<string, { wide?: boolean; metrics?: string[] }>; builtIn?: boolean;
}

export interface ViewPayload {
  version: number; at: string; site: string; demo: boolean;
  settings: { tempUnit: 'C' | 'F'; clock24h: boolean; theme: string };
  board: Board; boards: { id: string; name: string }[]; devices: CardDevice[]; summary: Summary;
  display?: { id: string; name: string; command?: string; commandAt?: string }; role: string;
  sources: { total: number; failed?: string[] };
}

export interface Session { setupRequired: boolean; siteName: string; theme: string; version: string; role?: string; displayId?: string }
