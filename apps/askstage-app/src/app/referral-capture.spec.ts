import { DOCUMENT } from '@angular/common';
import { PLATFORM_ID } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  SneatAuthStateService,
  readReferralCodes,
  REFERRAL_CODES_STORAGE_KEY,
} from '@sneat/auth-core';
import { ASKSTAGE_REFERRAL_CONFIG } from '@sneat/extension-askstage';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SneatApiService } from '@sneat/api';
import { BehaviorSubject, Subject, of, throwError } from 'rxjs';
import { provideReferralCapture } from './referral-capture';

const landing = new URL('https://askstage.test/app');
const first = 'mi_' + 'a'.repeat(32);
const second = 'mi_' + 'b'.repeat(32);

function visit(
  href: string,
  serverAcceptsReferralCodes = true,
  platform = 'browser',
  navigation: NavigationTimingType = 'navigate',
) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      {
        provide: DOCUMENT,
        useValue: {
          location: { href },
          defaultView: {
            performance: { getEntriesByType: () => [{ type: navigation }] },
          },
        },
      },
      { provide: PLATFORM_ID, useValue: platform },
      provideReferralCapture({
        landing,
        serverAcceptsReferralCodes,
        isFirstNewShowRequest: () => false,
      }),
    ],
  });
  return TestBed.inject(ASKSTAGE_REFERRAL_CONFIG);
}

afterEach(() => {
  TestBed.resetTestingModule();
  localStorage.removeItem(REFERRAL_CODES_STORAGE_KEY);
  localStorage.removeItem('askstage.referrals.pending');
});

describe('AskStage referral capture on application startup', () => {
  it('preserves ordered public observations across another app visit and an auth return', () => {
    visit(landing.href + '?ref=' + first + '&src=podcast');
    visit(landing.href + '?ref=' + second + '&src=video');
    const original = readReferralCodes();
    visit(
      landing.href + '?ref=' + first + '&src=podcast',
      true,
      'browser',
      'reload',
    );
    visit(
      landing.href + '?ref=' + first + '&src=podcast',
      true,
      'browser',
      'back_forward',
    );
    expect(readReferralCodes()).toEqual(original);
    const config = visit('https://askstage.test/login');
    expect(
      readReferralCodes().map(({ code, source }) => ({ code, source })),
    ).toEqual([
      { code: first, source: 'podcast' },
      { code: second, source: 'video' },
    ]);
    expect(config.isFirstNewShowRequest('request')).toBe(false);
    visit(landing.href + '?ref=' + first + '&src=event');
    expect(readReferralCodes().map(({ code }) => code)).toEqual([
      second,
      first,
    ]);
  });

  it('ignores foreign landings, private query fields, disabled capture and server rendering', () => {
    const ref = '?ref=' + first;
    visit('https://foreign.test/app' + ref);
    visit(landing.href + ref + '&PIN=private');
    visit(landing.href + ref, false);
    visit(landing.href + ref, true, 'server');
    expect(readReferralCodes()).toEqual([]);
  });
});

describe('recording links on the authenticated account', () => {
  const buyer = { uid: 'buyer-a', isAnonymous: false };
  function setup(
    href = landing.href + '?ref=' + first,
    locks = true,
    firstShow = false,
  ) {
    const users = new BehaviorSubject<null | typeof buyer>(null);
    const post = vi.fn().mockReturnValue(of(null));
    const view = Object.assign(new EventTarget(), {
      performance: { getEntriesByType: () => [{ type: 'navigate' }] },
      navigator: {
        locks: locks
          ? { request: async (_name: string, work: () => unknown) => work() }
          : undefined,
      },
      localStorage,
    });
    TestBed.configureTestingModule({
      providers: [
        { provide: PLATFORM_ID, useValue: 'browser' },
        {
          provide: DOCUMENT,
          useValue: {
            location: { href },
            defaultView: view,
          },
        },
        { provide: SneatAuthStateService, useValue: { authUser: users } },
        { provide: SneatApiService, useValue: { post } },
        provideReferralCapture({
          landing,
          accountRecordingEnabled: true,
          serverAcceptsReferralCodes: true,
          isFirstNewShowRequest: () => firstShow,
        }),
      ],
    });
    TestBed.inject(ASKSTAGE_REFERRAL_CONFIG);
    return { users, post, view };
  }
  it('records after signup, retries a lost reply on focus with the original hints and clears on acknowledgement', async () => {
    const { users, post, view } = setup();
    await vi.waitFor(() => expect(readReferralCodes()).toHaveLength(1));
    users.next({ uid: 'guest', isAnonymous: true });
    expect(post).not.toHaveBeenCalled();
    const codes = readReferralCodes();
    post.mockReturnValueOnce(throwError(() => new Error('lost')));
    users.next(buyer);
    await vi.waitFor(() =>
      expect(post).toHaveBeenCalledWith('invites/record_referral_codes', {
        expectedUserID: buyer.uid,
        productID: 'askstage',
        codes,
      }),
    );
    expect(readReferralCodes()).toEqual([]);
    expect(localStorage.getItem('askstage.referrals.pending')).not.toContain(
      buyer.uid,
    );
    view.dispatchEvent(new Event('focus'));
    await vi.waitFor(() => expect(post).toHaveBeenCalledTimes(2));
    await vi.waitFor(() =>
      expect(localStorage.getItem('askstage.referrals.pending')).toBeNull(),
    );
    view.dispatchEvent(new Event('online'));
    expect(post).toHaveBeenCalledTimes(2);
  });
  it('keeps an ambiguous request with its original account across a cold app restart and a different account', async () => {
    const firstTab = setup();
    firstTab.post.mockReturnValue(new Subject<void>());
    firstTab.users.next(buyer);
    await vi.waitFor(() => expect(firstTab.post).toHaveBeenCalledTimes(1));
    const original = firstTab.post.mock.calls[0];
    TestBed.resetTestingModule();
    const secondTab = setup('https://askstage.test/my');
    secondTab.users.next({ uid: 'buyer-b', isAnonymous: false });
    await new Promise((done) => setTimeout(done, 40));
    expect(secondTab.post).not.toHaveBeenCalled();
    secondTab.users.next(buyer);
    await vi.waitFor(() =>
      expect(secondTab.post.mock.calls).toEqual([original]),
    );
  });
  it('lets an established creator continue when optional account recording cannot prove eligibility', async () => {
    const { users, post } = setup();
    post.mockReturnValue(
      throwError(() => new Error('eligibility unconfirmed')),
    );
    users.next(buyer);
    await vi.waitFor(() => expect(post).toHaveBeenCalled());
    const config = TestBed.inject(ASKSTAGE_REFERRAL_CONFIG);
    await expect(
      config.beforeNewShow?.('ordinary-later-show'),
    ).resolves.toBeUndefined();
    expect(localStorage.getItem('askstage.referrals.pending')).toBeTruthy();
  });
  it('retains a confirmed first-show candidate until its original account can register it', async () => {
    const { users, post } = setup(landing.href + '?ref=' + first, true, true);
    post.mockReturnValue(
      throwError(() => new Error('temporarily unavailable')),
    );
    users.next(buyer);
    await vi.waitFor(() => expect(post).toHaveBeenCalled());
    const config = TestBed.inject(ASKSTAGE_REFERRAL_CONFIG);
    await expect(config.beforeNewShow?.('first')).rejects.toThrow(
      'temporarily unavailable',
    );
    post.mockReturnValue(of(null));
    await expect(config.beforeNewShow?.('first')).resolves.toBeUndefined();
    expect(localStorage.getItem('askstage.referrals.pending')).toBeNull();
  });
  it('keeps the account handoff closed when cross-tab ownership cannot be serialized', async () => {
    const { users, post, view } = setup(landing.href + '?ref=' + first, false);
    users.next(buyer);
    view.dispatchEvent(new Event('focus'));
    await new Promise((done) => setTimeout(done, 20));
    expect(post).not.toHaveBeenCalled();
  });
});
