// @vitest-environment node
import { describe, expect, it } from 'vitest';
import type { LiveAnswer } from '../board/board-answers';
import {
  buildIcs,
  countdown,
  countdownText,
  icsDataURL,
  initials,
  publicSubscriberCount,
  startText,
  TabDraftStore,
} from './preshow';
import { preShowOf } from './preshow-source';

describe('subscriber count (owner 06:18Z)', () => {
  it('is public only at 10 or more, and never when the host hides it', () => {
    expect(publicSubscriberCount(undefined, false)).toBeUndefined();
    expect(publicSubscriberCount(9, false)).toBeUndefined();
    expect(publicSubscriberCount(10, false)).toBe(10);
    expect(publicSubscriberCount(250, true)).toBeUndefined();
  });
});

describe('countdown and start time', () => {
  it('counts down to the start and stops at it', () => {
    const c = countdown(
      Date.UTC(2026, 10, 18, 19),
      Date.UTC(2026, 10, 16, 17, 58, 30),
    );
    expect(c).toEqual({ days: 2, hours: 1, minutes: 1, seconds: 30 });
    expect(countdownText(c as NonNullable<typeof c>)).toBe('2 days 01:01:30');
    expect(countdownText({ days: 1, hours: 0, minutes: 0, seconds: 5 })).toBe(
      '1 day 00:00:05',
    );
    expect(countdownText({ days: 0, hours: 0, minutes: 9, seconds: 5 })).toBe(
      '00:09:05',
    );
    expect(countdown(1000, 1000)).toBeUndefined();
    expect(countdown(1000, 5000)).toBeUndefined();
  });

  it("shows the start in the visitor's own time zone", () => {
    const at = Date.UTC(2026, 10, 18, 19, 0);
    expect(startText(at, 'en-GB', 'Europe/Dublin')).toContain('19:00');
    expect(startText(at, 'en-GB', 'Asia/Tokyo')).toContain('04:00');
    expect(startText(at, 'en-GB', 'Asia/Tokyo')).toContain('Thu');
  });
});

describe('calendar file (works without sign-in)', () => {
  it('builds a valid VEVENT with escaped, folded text', () => {
    const ics = buildIcs(
      {
        code: 'k7f2xm',
        title: 'Budget cooking; ask me, anything',
        startMs: Date.UTC(2026, 10, 18, 19),
        description: 'Line one\nLine two '.repeat(6),
        url: 'https://askstage.tv/k7f2xm',
      },
      Date.UTC(2026, 10, 15, 7),
    );
    expect(ics).toContain('UID:k7f2xm@askstage.tv\r\n');
    expect(ics).toContain('DTSTART:20261118T190000Z\r\n');
    expect(ics).toContain('DTEND:20261118T200000Z\r\n');
    expect(ics).toContain('SUMMARY:Budget cooking\\; ask me\\, anything\r\n');
    for (const line of ics.split('\r\n'))
      expect(new TextEncoder().encode(line).length).toBeLessThanOrEqual(75);
    expect(ics.endsWith('END:VCALENDAR\r\n')).toBe(true);
    expect(icsDataURL('A B')).toBe('data:text/calendar;charset=utf-8,A%20B');
    const bare = buildIcs(
      { code: 'k7f2xm', title: 'T', startMs: 0, url: 'u' },
      0,
    );
    expect(bare).toContain('DESCRIPTION:Ask and vote: u');
  });

  it('folds multi-byte text by octets', () => {
    const ics = buildIcs(
      { code: 'c', title: 'é'.repeat(100), startMs: 0, url: 'u' },
      0,
    );
    for (const line of ics.split('\r\n'))
      expect(new TextEncoder().encode(line).length).toBeLessThanOrEqual(75);
  });
});

describe('people', () => {
  it('draws initials for a person without a picture', () => {
    expect(initials('Host One')).toBe('HO');
    expect(initials('  speaker  ')).toBe('S');
    expect(initials('')).toBe('');
  });
});

describe('pre-show fields from the live answer', () => {
  it('defaults: no agenda, no people, sign-in required, count shown', () => {
    expect(preShowOf(undefined)).toEqual({
      description: '',
      people: [],
      subscribers: undefined,
      hideSubscriberCount: false,
      anonymousQuestions: false,
      preview: false,
    });
  });

  it('reads the fields and drops malformed ones', () => {
    const live = {
      preShow: {
        description: 'Agenda',
        people: [{ name: 'Host', role: 'host' }, { name: '' }, null],
        subscribers: 12,
        hideSubscriberCount: true,
        anonymousQuestions: true,
        preview: true,
      },
    } as unknown as LiveAnswer;
    expect(preShowOf(live)).toEqual({
      description: 'Agenda',
      people: [{ name: 'Host', role: 'host' }],
      subscribers: 12,
      hideSubscriberCount: true,
      anonymousQuestions: true,
      preview: true,
    });
    const bad = {
      preShow: {
        description: 3,
        people: 'x',
        subscribers: -1,
        anonymousQuestions: 'yes',
      },
    } as unknown as LiveAnswer;
    expect(preShowOf(bad)).toMatchObject({
      description: '',
      people: [],
      subscribers: undefined,
      anonymousQuestions: false,
    });
  });
});

describe('the draft survives the sign-in round trip (owner 06:09Z)', () => {
  const fakeStorage = () => {
    const m = new Map<string, string>();
    return {
      getItem: (k: string) => m.get(k) ?? null,
      setItem: (k: string, v: string) => void m.set(k, v),
      removeItem: (k: string) => void m.delete(k),
      m,
    };
  };

  it('keeps text, name and the request ID in this tab, per show, and clears it', () => {
    const s = fakeStorage();
    new TabDraftStore(s).saveDraft('k7f2xm', {
      text: 'Q',
      name: 'N',
      requestID: 'r1',
    });
    // A new page load in the same tab (after the sign-in redirect) reads it back.
    const after = new TabDraftStore(s);
    expect(after.draft('k7f2xm')).toEqual({
      text: 'Q',
      name: 'N',
      requestID: 'r1',
    });
    expect(after.draft('other1')).toBeUndefined();
    after.saveDraft('k7f2xm', undefined);
    expect(s.m.size).toBe(0);
    after.saveDraft('k7f2xm', { text: '', name: '' });
    expect(s.m.size).toBe(0);
  });

  it('keeps a subscribe intent', () => {
    const s = fakeStorage();
    const st = new TabDraftStore(s);
    st.saveSubscribeIntent('k7f2xm', { requestID: 'r9' });
    expect(new TabDraftStore(s).subscribeIntent('k7f2xm')).toEqual({
      requestID: 'r9',
    });
    st.saveSubscribeIntent('k7f2xm', undefined);
    expect(new TabDraftStore(s).subscribeIntent('k7f2xm')).toBeUndefined();
  });

  it('works in memory when storage is blocked or broken', () => {
    const throwing = {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      },
      removeItem: () => {
        throw new Error('blocked');
      },
    };
    const st = new TabDraftStore(throwing);
    st.saveDraft('k7f2xm', { text: 'Q', name: 'N' });
    expect(st.draft('k7f2xm')).toEqual({ text: 'Q', name: 'N' });
    st.saveDraft('k7f2xm', undefined);
    expect(st.draft('k7f2xm')).toBeUndefined();
    expect(new TabDraftStore(undefined).draft('x')).toBeUndefined();
    const junk = fakeStorage();
    junk.setItem('askstage.draft.k7f2xm', '{not json');
    junk.setItem('askstage.subscribe.k7f2xm', '{"requestID":3}');
    expect(new TabDraftStore(junk).draft('k7f2xm')).toBeUndefined();
    expect(new TabDraftStore(junk).subscribeIntent('k7f2xm')).toBeUndefined();
  });
});
