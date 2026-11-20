import { DOCUMENT } from '@angular/common';
import { Injector } from '@angular/core';
import { SneatAuthStateService } from '@sneat/auth-core';
import { BehaviorSubject } from 'rxjs';
import { afterEach, describe, expect, it } from 'vitest';
import {
  appliedDiscount,
  paidCentsOf,
  AskstageDiscountLinks,
  DISCOUNT_LINKS_KEY,
  DISCOUNT_SOURCE_PATTERN,
  discountReasonText,
  isDiscountCodeID,
  isVoucherID,
  LINK_CHANNEL_TEXT,
} from './discount-links';

const VOUCHER = 'V7K2QX9MPA';
const CODE = 'ASK7QX2P';

type AuthUser = { uid: string; isAnonymous?: boolean } | null | undefined;

function links(
  doc: unknown = document,
  user?: BehaviorSubject<AuthUser>,
): AskstageDiscountLinks {
  return Injector.create({
    providers: [
      { provide: DOCUMENT, useValue: doc },
      { provide: AskstageDiscountLinks, useClass: AskstageDiscountLinks },
      ...(user
        ? [{ provide: SneatAuthStateService, useValue: { authUser: user } }]
        : []),
    ],
  }).get(AskstageDiscountLinks);
}

afterEach(() => localStorage.clear());

describe('discount reasons and shapes', () => {
  it('says why a discount does not apply', () => {
    expect(discountReasonText('link_channel')).toBe(LINK_CHANNEL_TEXT);
    expect(LINK_CHANNEL_TEXT).toBe('Link your channel to use this discount');
    expect(discountReasonText('own_discount')).toBe(
      'You cannot use your own discount.',
    );
    expect(discountReasonText('checkout_open_elsewhere')).toBe(
      'This discount is being used in another checkout. Try again later.',
    );
    expect(discountReasonText('something_new')).toBe(
      'This discount does not apply.',
    );
    expect(discountReasonText(undefined)).toBe('This discount does not apply.');
  });

  it('accepts only a consistent applied discount', () => {
    const d = {
      kind: 'code' as const,
      codeID: CODE,
      listCents: 1900,
      discountCents: 1000,
      paidCents: 900,
    };
    expect(appliedDiscount(d, 1900)).toBe(true);
    expect(appliedDiscount(undefined, 1900)).toBe(false);
    expect(appliedDiscount({ ...d, kind: undefined }, 1900)).toBe(false);
    expect(appliedDiscount({ ...d, codeID: undefined }, 1900)).toBe(false);
    expect(
      appliedDiscount({ ...d, discountCents: 0, paidCents: 1900 }, 1900),
    ).toBe(false);
    expect(appliedDiscount({ ...d, discountCents: 1.5 }, 1900)).toBe(false);
    expect(appliedDiscount({ ...d, paidCents: 1900 }, 1900)).toBe(false);
    // Another list price than the offer's: neither line nor total applies it.
    expect(appliedDiscount(d, 2900)).toBe(false);
    expect(paidCentsOf(d, 2900)).toBe(2900);
    expect(paidCentsOf(d, 1900)).toBe(900);
    const negative = { ...d, listCents: 500, paidCents: -500 };
    expect(appliedDiscount(negative, 500)).toBe(false);
    expect(appliedDiscount({ ...d, paidCents: 900.5 }, 1900)).toBe(false);
  });

  it('knows voucher, code and source shapes', () => {
    expect(isVoucherID(VOUCHER)).toBe(true);
    expect(isVoucherID(CODE)).toBe(false);
    expect(isVoucherID(42)).toBe(false);
    expect(isDiscountCodeID(CODE)).toBe(true);
    expect(isDiscountCodeID('ask7qx2p')).toBe(false);
    expect(DISCOUNT_SOURCE_PATTERN.test('youtube_2026-11')).toBe(true);
    expect(DISCOUNT_SOURCE_PATTERN.test('Bad Tag')).toBe(false);
    expect(DISCOUNT_SOURCE_PATTERN.test('x'.repeat(33))).toBe(false);
  });
});

describe('AskstageDiscountLinks', () => {
  it('keeps a link’s IDs, voucher first, newest per kind, each at its time', () => {
    const l = links();
    expect(l.codes()).toEqual([]);
    expect(l.effective()).toBeUndefined();
    expect(l.capture('bad', 'worse')).toBe(false);
    const t1 = new Date('2026-11-20T10:00:00.000Z');
    const t2 = new Date('2026-11-20T11:00:00.000Z');
    expect(l.capture(undefined, CODE, t1)).toBe(true);
    expect(l.effective()).toBe('code');
    expect(l.capture(VOUCHER, undefined, t2)).toBe(true);
    expect(l.effective()).toBe('voucher');
    expect(l.read()).toEqual({
      voucher: VOUCHER,
      code: CODE,
      voucherAt: t2.toISOString(),
      codeAt: t1.toISOString(),
    });
    expect(l.codes()).toEqual([VOUCHER, CODE]);
    expect(l.referralObservations()).toEqual([
      { code: VOUCHER, at: t2.toISOString() },
      { code: CODE, at: t1.toISOString() },
    ]);
    expect(l.capture(undefined, 'BSK7QX2P', t2)).toBe(true);
    expect(l.codes()).toEqual([VOUCHER, 'BSK7QX2P']);
  });

  it('keeps the first time of an ID opened again, signed in or out', () => {
    const t1 = new Date('2026-11-20T10:00:00.000Z');
    const t2 = new Date('2026-11-20T11:00:00.000Z');
    const out = links(document, new BehaviorSubject<AuthUser>(null));
    out.capture(VOUCHER, CODE, t1);
    out.capture(VOUCHER, 'BSK7QX2P', t2);
    const kept = () =>
      JSON.parse(localStorage.getItem(DISCOUNT_LINKS_KEY) ?? '{}');
    expect(kept()).toEqual({
      voucher: VOUCHER,
      voucherAt: t1.toISOString(),
      code: 'BSK7QX2P',
      codeAt: t2.toISOString(),
    });
    localStorage.clear();
    const signedIn = links(
      document,
      new BehaviorSubject<AuthUser>({ uid: 'u1' }),
    );
    signedIn.capture(undefined, CODE, t1);
    signedIn.capture(undefined, CODE, t2);
    expect(signedIn.read().codeAt).toBe(t1.toISOString());
  });

  it('reads an older device’s one time for both links', () => {
    const at = '2026-11-20T10:00:00.000Z';
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({ voucher: VOUCHER, code: CODE, at }),
    );
    expect(links().read()).toEqual({
      voucher: VOUCHER,
      code: CODE,
      voucherAt: at,
      codeAt: at,
    });
  });

  it('forgets what a checkout proved can never apply', () => {
    const l = links();
    l.capture(VOUCHER, CODE);
    l.settle([VOUCHER, CODE], undefined);
    l.settle([VOUCHER, CODE], 'not_allowed'); // a price or plan thing: kept
    l.settle([VOUCHER, CODE], 'own_discount'); // which one is unknown: kept
    l.settle([VOUCHER], 'checkout_open_elsewhere'); // only held elsewhere: kept
    expect(l.codes()).toEqual([VOUCHER, CODE]);
    l.settle([CODE], 'expired');
    expect(l.codes()).toEqual([VOUCHER]);
    l.settle([VOUCHER], 'voucher_used');
    expect(l.codes()).toEqual([]);
    expect(localStorage.getItem(DISCOUNT_LINKS_KEY)).toBeNull();
    l.capture(VOUCHER, CODE);
    l.settle([VOUCHER], 'revoked');
    expect(l.codes()).toEqual([CODE]);
    l.capture(VOUCHER, undefined);
    l.settle([VOUCHER, CODE], 'already_purchased');
    expect(l.codes()).toEqual([]);
    l.capture(VOUCHER, undefined);
    l.settle([VOUCHER], 'discount_used');
    expect(l.codes()).toEqual([]);
  });

  it('keeps links for the account first signed in with them', () => {
    const user = new BehaviorSubject<AuthUser>(undefined);
    const l = links(document, user);
    expect(l.capture(VOUCHER, undefined)).toBe(true); // opened signed out
    expect(l.effective()).toBe('voucher');
    expect(l.codes()).toEqual([]); // nothing until the account is known
    user.next({ uid: 'guest', isAnonymous: true });
    expect(l.codes()).toEqual([]);
    user.next({ uid: 'uA' });
    expect(l.read().owner).toBe('uA');
    expect(l.codes()).toEqual([VOUCHER]);
    l.capture(undefined, CODE);
    expect(l.read().owner).toBe('uA');
    l.settle([CODE], 'expired');
    expect(l.read()).toEqual(expect.objectContaining({ owner: 'uA' }));
    user.next({ uid: 'uB' }); // another account on this browser
    expect(l.codes()).toEqual([]);
    expect(l.effective()).toBeUndefined();
    l.capture(undefined, CODE); // its own link replaces the other's
    expect(l.read()).toEqual(
      expect.objectContaining({ code: CODE, owner: 'uB' }),
    );
    expect(l.read().voucher).toBeUndefined();
    user.next(null); // signing out forgets them
    expect(localStorage.getItem(DISCOUNT_LINKS_KEY)).toBeNull();
    // Signed out, another account's links are neither shown nor merged.
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({ voucher: VOUCHER, owner: 'uA' }),
    );
    expect(l.effective()).toBeUndefined();
    l.capture(undefined, CODE);
    expect(
      JSON.parse(localStorage.getItem(DISCOUNT_LINKS_KEY) ?? '{}'),
    ).toEqual(expect.objectContaining({ code: CODE }));
    expect(
      JSON.parse(localStorage.getItem(DISCOUNT_LINKS_KEY) ?? '{}').voucher,
    ).toBeUndefined();
    l.clear();
    expect(l.codes()).toEqual([]);
  });

  it('ignores stored data it does not recognise', () => {
    const l = links();
    localStorage.setItem(DISCOUNT_LINKS_KEY, 'not json');
    expect(l.read()).toEqual({});
    localStorage.setItem(DISCOUNT_LINKS_KEY, 'null');
    expect(l.read()).toEqual({});
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({ voucher: 'x', code: CODE, at: 'never' }),
    );
    expect(l.read()).toEqual({ code: CODE });
    expect(l.referralObservations()).toEqual([
      { code: CODE, at: new Date(0).toISOString() },
    ]);
  });

  it('works without storage', () => {
    const none = links({ defaultView: null });
    expect(none.read()).toEqual({});
    expect(none.capture(VOUCHER, undefined)).toBe(false); // nothing to keep it in
    const throwing = links({
      get defaultView() {
        throw new Error('blocked');
      },
    });
    expect(throwing.read()).toEqual({});
    const full = links({
      defaultView: {
        localStorage: {
          getItem: () => null,
          setItem: () => {
            throw new Error('quota');
          },
        },
      },
    });
    expect(full.capture(VOUCHER, undefined)).toBe(false);
  });
});
