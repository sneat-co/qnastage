// The demo slots of the last 24 hours (GET qnastage/demo_slots, signed in) and
// the plan screen's words for them. A demo is a 10-minute video show: free
// while the pool (12 per 24 hours) has room and the account has not had one
// recently, otherwise EUR 5 through the single-show checkout.
// Spec: backstage spec/features/qnastage-demo-show. The answer never carries
// user, Space or show IDs.

import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import type { ShowLevel } from './planning-api';

export interface DemoSlot {
  /** RFC 3339. */
  readonly at: string;
  /** 0 while the demo is still running. */
  readonly liveSeconds?: number;
  /** True while the demo is running: its length and people are not final. */
  readonly live?: boolean;
  readonly participants: number;
  readonly rtmp: boolean;
}

export interface DemoSlots {
  readonly free: {
    readonly used: number;
    readonly limit: number;
    /** RFC 3339; omitted while used < limit. */
    readonly nextFreeAt?: string;
  };
  readonly account: {
    readonly eligible: boolean;
    /** RFC 3339; omitted when eligible. */
    readonly nextEligibleAt?: string;
  };
  readonly slots: readonly DemoSlot[];
}

export interface DemoSlotsApi {
  demoSlots(): Promise<DemoSlots>;
}

@Injectable({ providedIn: 'root' })
export class SneatDemoSlotsApi implements DemoSlotsApi {
  private readonly api = inject(SneatApiService);
  demoSlots(): Promise<DemoSlots> {
    return firstValueFrom(this.api.get<DemoSlots>('qnastage/demo_slots'));
  }
}

export const QNASTAGE_DEMO_SLOTS_API = new InjectionToken<DemoSlotsApi>(
  'QNASTAGE_DEMO_SLOTS_API',
  { providedIn: 'root', factory: () => inject(SneatDemoSlotsApi) },
);

/** What the level control offers: the demo is a third choice beside Text and Video. */
export type LevelChoice = 'text' | 'video' | 'demo';

export const FREE_DEMO_LABEL = 'Free demo — 10 min video';
export const PAID_DEMO_LABEL = 'Demo — €5';
/** While the slots are unknown (loading or failed), say nothing about the price. */
export const UNKNOWN_DEMO_LABEL = 'Demo — 10 min video';

export function levelChoiceOf(level: ShowLevel | undefined): LevelChoice {
  if (level?.kind === 'video') return level.demo ? 'demo' : 'video';
  return 'text';
}

/** The `level` of the create and edit bodies for a choice. */
export function levelOfChoice(choice: LevelChoice): ShowLevel {
  return choice === 'demo' ? { kind: 'video', demo: true } : { kind: choice };
}

/** A free demo can be taken now: the pool has room and the account is eligible. */
export function freeDemoAvailable(slots: DemoSlots | undefined): boolean {
  return (
    !!slots && slots.free.used < slots.free.limit && slots.account.eligible
  );
}

export function demoOptionLabel(slots: DemoSlots | undefined): string {
  if (!slots) return UNKNOWN_DEMO_LABEL;
  return freeDemoAvailable(slots) ? FREE_DEMO_LABEL : PAID_DEMO_LABEL;
}

function clock(iso: string): string | undefined {
  const t = new Date(iso);
  return Number.isNaN(t.getTime())
    ? undefined
    : t.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });
}

function dayAndClock(iso: string): string | undefined {
  const t = new Date(iso);
  return Number.isNaN(t.getTime())
    ? undefined
    : t.toLocaleString(undefined, {
        day: 'numeric',
        month: 'short',
        hour: '2-digit',
        minute: '2-digit',
      });
}

/** "Free demos: 9 of 12 used in the last 24 hours. The next one frees at 16:20." */
export function poolText(slots: DemoSlots): string {
  const { used, limit, nextFreeAt } = slots.free;
  const base = `Free demos: ${used} of ${limit} used in the last 24 hours.`;
  const at = used >= limit && nextFreeAt ? clock(nextFreeAt) : undefined;
  return at ? `${base} The next one frees at ${at}.` : base;
}

export function accountText(slots: DemoSlots): string {
  if (slots.account.eligible) return 'You can take a free demo.';
  const at = slots.account.nextEligibleAt
    ? dayAndClock(slots.account.nextEligibleAt)
    : undefined;
  return at
    ? `Your account has used its free demo. It can have another on ${at}.`
    : 'Your account has used its free demo recently.';
}

export function liveLengthText(seconds: number | undefined): string {
  if (seconds === undefined) return 'live now';
  const s = Math.max(0, Math.round(seconds));
  const m = Math.floor(s / 60);
  return m >= 1 ? `${m} min${s % 60 ? ` ${s % 60} s` : ''}` : `${s} s`;
}

export interface DemoSlotRow {
  readonly time: string;
  readonly length: string;
  readonly participants: string;
  readonly rtmp: string;
}

/** One row per past demo: time, live length, participants, RTMP yes/no. No names. */
export function slotRows(slots: DemoSlots): readonly DemoSlotRow[] {
  return slots.slots.map((s) => ({
    time: clock(s.at) ?? '',
    length: s.live ? 'live now' : liveLengthText(s.liveSeconds),
    // A running demo's people are not final: say nothing rather than "0 people".
    participants: s.live
      ? 'in progress'
      : `${s.participants} ${s.participants === 1 ? 'person' : 'people'}`,
    rtmp: s.rtmp ? 'RTMP: yes' : 'RTMP: no',
  }));
}
