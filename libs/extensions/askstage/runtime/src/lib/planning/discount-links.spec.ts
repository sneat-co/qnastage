import { DOCUMENT } from '@angular/common';
import { Injector } from '@angular/core';
import { afterEach, describe, expect, it } from 'vitest';
import {
  appliedDiscount,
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

function links(doc: unknown = document): AskstageDiscountLinks {
  return Injector.create({
    providers: [
      { provide: DOCUMENT, useValue: doc },
      { provide: AskstageDiscountLinks, useClass: AskstageDiscountLinks },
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
    expect(appliedDiscount(d)).toBe(true);
    expect(appliedDiscount(undefined)).toBe(false);
    expect(appliedDiscount({ ...d, kind: undefined })).toBe(false);
    expect(appliedDiscount({ ...d, codeID: undefined })).toBe(false);
    expect(appliedDiscount({ ...d, discountCents: 0, paidCents: 1900 })).toBe(
      false,
    );
    expect(appliedDiscount({ ...d, discountCents: 1.5 })).toBe(false);
    expect(appliedDiscount({ ...d, paidCents: 1900 })).toBe(false);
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
  it('keeps a link’s IDs, voucher first, newest per kind', () => {
    const l = links();
    expect(l.codes()).toEqual([]);
    expect(l.capture('bad', 'worse')).toBe(false);
    const at = new Date('2026-11-20T10:00:00.000Z');
    expect(l.capture(undefined, CODE, at)).toBe(true);
    expect(l.capture(VOUCHER, undefined, at)).toBe(true);
    expect(l.read()).toEqual({
      voucher: VOUCHER,
      code: CODE,
      at: at.toISOString(),
    });
    expect(l.codes()).toEqual([VOUCHER, CODE]);
    expect(l.referralObservations()).toEqual([
      { code: VOUCHER, at: at.toISOString() },
      { code: CODE, at: at.toISOString() },
    ]);
    expect(l.capture(undefined, 'BSK7QX2P', at)).toBe(true);
    expect(l.codes()).toEqual([VOUCHER, 'BSK7QX2P']);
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
    expect(none.capture(VOUCHER, undefined)).toBe(true); // nothing to keep it in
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
