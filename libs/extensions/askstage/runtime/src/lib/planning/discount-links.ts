// First-purchase discounts (ruling L71): a €15 gift voucher link
// /studio?voucher=ID or a €10 give-away code link /studio?code=ID. Opening
// one keeps its ID on this device; create_show sends it among the referral
// codes (its creator becomes the referrer) and checkout sends it as the
// discount. The server decides whether it applies; nothing here is trusted.
import { DOCUMENT } from '@angular/common';
import { inject, Injectable } from '@angular/core';

export const DISCOUNT_LINKS_KEY = 'askstage.discountLinks';

const VOUCHER_ID = /^[A-Z2-9]{10}$/;
const CODE_ID = /^[A-Z2-9]{8}$/;
/** A code's source tag (tracking only). */
export const DISCOUNT_SOURCE_PATTERN = /^[a-z0-9_-]{1,32}$/;

export interface HeldDiscounts {
  readonly voucher?: string;
  readonly code?: string;
  /** When the last link was opened (ISO). */
  readonly at?: string;
}

/** The server's FirstDiscount: listCents − discountCents = paidCents. */
export interface FirstDiscount {
  readonly kind?: 'voucher' | 'code';
  readonly codeID?: string;
  readonly listCents: number;
  readonly discountCents: number;
  readonly paidCents: number;
  readonly reason?: string;
}

/** Link your channel first: a handle alone can be renamed. */
export const LINK_CHANNEL_TEXT = 'Link your channel to use this discount';

const REASONS: Readonly<Record<string, string>> = {
  link_channel: LINK_CHANNEL_TEXT,
  already_purchased: 'Discounts apply to a first purchase only.',
  discount_used: 'Your account already used its discount.',
  channel_used: 'This channel already used a discount.',
  voucher_used: 'This voucher is already used.',
  expired: 'This discount has expired.',
  revoked: 'This discount was revoked.',
  own_discount: 'You cannot use your own discount.',
  not_found: 'This discount is not valid.',
  not_allowed: 'This discount does not apply at this price.',
  checkout_open: 'This checkout was opened without a discount.',
};

/** Why a presented discount does not apply, in the user's words. */
export function discountReasonText(reason: string | undefined): string {
  return (reason && REASONS[reason]) || 'This discount does not apply.';
}

/** A discount that takes money off. */
export function appliedDiscount(
  d: FirstDiscount | undefined,
): d is FirstDiscount & { kind: 'voucher' | 'code'; codeID: string } {
  return (
    !!d &&
    !!d.kind &&
    !!d.codeID &&
    Number.isSafeInteger(d.discountCents) &&
    d.discountCents > 0 &&
    d.paidCents === d.listCents - d.discountCents
  );
}

export function isVoucherID(value: unknown): value is string {
  return typeof value === 'string' && VOUCHER_ID.test(value);
}
export function isDiscountCodeID(value: unknown): value is string {
  return typeof value === 'string' && CODE_ID.test(value);
}

@Injectable({ providedIn: 'root' })
export class AskstageDiscountLinks {
  private readonly doc = inject(DOCUMENT);

  private storage(): Storage | undefined {
    try {
      return this.doc.defaultView?.localStorage ?? undefined;
    } catch {
      return undefined;
    }
  }

  read(): HeldDiscounts {
    try {
      const raw = JSON.parse(
        this.storage()?.getItem(DISCOUNT_LINKS_KEY) ?? '{}',
      );
      if (!raw || typeof raw !== 'object') return {};
      return {
        ...(isVoucherID(raw.voucher) ? { voucher: raw.voucher } : {}),
        ...(isDiscountCodeID(raw.code) ? { code: raw.code } : {}),
        ...(typeof raw.at === 'string' && Number.isFinite(Date.parse(raw.at))
          ? { at: raw.at }
          : {}),
      };
    } catch {
      return {};
    }
  }

  /** Keeps a link's voucher or code; a new one replaces the held one of its kind. */
  capture(voucher: unknown, code: unknown, now = new Date()): boolean {
    const v = isVoucherID(voucher) ? voucher : undefined;
    const c = isDiscountCodeID(code) ? code : undefined;
    if (!v && !c) return false;
    const held = {
      ...this.read(),
      ...(v ? { voucher: v } : {}),
      ...(c ? { code: c } : {}),
      at: now.toISOString(),
    };
    try {
      this.storage()?.setItem(DISCOUNT_LINKS_KEY, JSON.stringify(held));
      return true;
    } catch {
      return false;
    }
  }

  /** The held IDs, voucher first (it wins when both apply). */
  codes(): string[] {
    const held = this.read();
    return [held.voucher, held.code].filter((c): c is string => !!c);
  }

  /** The held IDs as create_show referral observations. */
  referralObservations(): { code: string; at: string }[] {
    const held = this.read();
    const at = held.at ?? new Date(0).toISOString();
    return this.codes().map((code) => ({ code, at }));
  }
}
