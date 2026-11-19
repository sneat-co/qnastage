import { describe, expect, it } from 'vitest';
import {
  accountText,
  demoOptionLabel,
  freeDemoAvailable,
  levelChoiceOf,
  levelOfChoice,
  liveLengthText,
  poolText,
  slotRows,
  type DemoSlots,
} from './demo-slots';

const open: DemoSlots = {
  free: { used: 9, limit: 12 },
  account: { eligible: true },
  slots: [],
};
const full: DemoSlots = {
  free: { used: 12, limit: 12, nextFreeAt: '2026-11-19T16:20:00Z' },
  account: { eligible: true },
  slots: [
    {
      at: '2026-11-19T10:00:00Z',
      liveSeconds: 600,
      participants: 1,
      rtmp: false,
    },
  ],
};
const used: DemoSlots = {
  ...open,
  account: { eligible: false, nextEligibleAt: '2026-12-18T10:00:00Z' },
};

describe('level choice', () => {
  it('maps a level to a choice and back', () => {
    expect(levelChoiceOf({ kind: 'text' })).toBe('text');
    expect(levelChoiceOf({ kind: 'video' })).toBe('video');
    expect(levelChoiceOf({ kind: 'video', demo: true })).toBe('demo');
    expect(levelChoiceOf(undefined)).toBe('text');
    expect(levelOfChoice('text')).toEqual({ kind: 'text' });
    expect(levelOfChoice('video')).toEqual({ kind: 'video' });
    expect(levelOfChoice('demo')).toEqual({ kind: 'video', demo: true });
  });
});

describe('the demo option', () => {
  it('is free while the pool has room and the account is eligible', () => {
    expect(freeDemoAvailable(open)).toBe(true);
    expect(demoOptionLabel(open)).toBe('Free demo — 10 min video');
  });
  it('reads "Demo — €5" when the pool is full', () => {
    expect(freeDemoAvailable(full)).toBe(false);
    expect(demoOptionLabel(full)).toBe('Demo — €5');
  });
  it('reads "Demo — €5" when the account is not eligible', () => {
    expect(freeDemoAvailable(used)).toBe(false);
    expect(demoOptionLabel(used)).toBe('Demo — €5');
  });
  it('does not name a price while the slots are unknown', () => {
    expect(demoOptionLabel(undefined)).toBe('Demo — 10 min video');
    expect(freeDemoAvailable(undefined)).toBe(false);
  });
});

describe('the slots words', () => {
  it('counts the pool and names when the next one frees only when it is full', () => {
    expect(poolText(open)).toBe(
      'Free demos: 9 of 12 used in the last 24 hours.',
    );
    expect(poolText(full)).toMatch(
      /^Free demos: 12 of 12 used in the last 24 hours\. The next one frees at .+\.$/,
    );
  });
  it('says whether this account can take a free demo', () => {
    expect(accountText(open)).toBe('You can take a free demo.');
    expect(accountText(used)).toContain('has used its free demo');
  });
  it('lists time, live length, participants and RTMP, never a name', () => {
    const [row] = slotRows(full);
    expect(row.length).toBe('10 min');
    expect(row.participants).toBe('1 person');
    expect(row.rtmp).toBe('RTMP: no');
    expect(Object.keys(row).sort()).toEqual([
      'length',
      'participants',
      'rtmp',
      'time',
    ]);
  });
  it('calls a running demo live now (the wire shape: liveSeconds 0, live true)', () => {
    expect(liveLengthText(undefined)).toBe('live now');
    const [row] = slotRows({
      ...open,
      slots: [
        {
          at: '2026-11-19T10:00:00Z',
          liveSeconds: 0,
          live: true,
          participants: 0,
          rtmp: false,
        },
      ],
    });
    expect(row.length).toBe('live now');
    expect(row.participants).toBe('in progress');
  });
  it('writes short lengths', () => {
    expect(liveLengthText(45)).toBe('45 s');
    expect(liveLengthText(95)).toBe('1 min 35 s');
  });
});
