// First-purchase discounts (ruling L71): a €15 gift voucher link
// /studio?voucher=ID or a €10 give-away code link /studio?code=ID. Opening
// one keeps its ID on this device; create_show sends it among the referral
// codes (its creator becomes the referrer) and checkout sends it as the
// discount. The server decides whether it applies; nothing here is trusted.
import { DOCUMENT } from '@angular/common';
import { DestroyRef, inject, Injectable } from '@angular/core';
import { SneatAuthStateService } from '@sneat/auth-core';

export const DISCOUNT_LINKS_KEY = 'qnastage.discountLinks';

const VOUCHER_ID = /^[A-Z2-9]{10}$/;
const CODE_ID = /^[A-Z2-9]{8}$/;
/** A code's source tag (tracking only). */
export const DISCOUNT_SOURCE_PATTERN = /^[a-z0-9_-]{1,32}$/;

export interface HeldDiscounts {
  readonly voucher?: string;
  readonly code?: string;
  /** When the voucher's link was opened (ISO). */
  readonly voucherAt?: string;
  /** When the code's link was opened (ISO). */
  readonly codeAt?: string;
  /** The signed-in account that first saw them on this device. */
  readonly owner?: string;
}

/** Reasons that end a held discount on this device: it can never apply. */
const SPENT_FOR_ACCOUNT = new Set(['already_purchased', 'discount_used']);
const SPENT_DISCOUNT = new Set([
  'own_discount',
  'voucher_used',
  'expired',
  'revoked',
  'not_found',
]);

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
  // A consumed claim without a recorded first purchase (older records only).
  discount_used: 'Your account already used its discount.',
  channel_used: 'This channel already used a discount.',
  voucher_used: 'This voucher is already used.',
  expired: 'This discount has expired.',
  revoked: 'This discount was revoked.',
  own_discount: 'You cannot use your own discount.',
  not_found: 'This discount is not valid.',
  not_allowed: 'This discount does not apply at this price.',
  checkout_open: 'This checkout was opened without a discount.',
  // A hold, not a use: kept on the device, it may apply once that ends.
  checkout_open_elsewhere:
    'This discount is being used in another checkout. Try again later.',
};

/** Why a presented discount does not apply, in the user's words. */
export function discountReasonText(reason: string | undefined): string {
  return (reason && REASONS[reason]) || 'This discount does not apply.';
}

/**
 * A discount that takes money off the list price: its line and the amount
 * to pay use this one predicate, so they never disagree.
 */
export function appliedDiscount(
  d: FirstDiscount | undefined,
  listCents: number,
): d is FirstDiscount & { kind: 'voucher' | 'code'; codeID: string } {
  return (
    !!d &&
    !!d.kind &&
    !!d.codeID &&
    Number.isSafeInteger(d.discountCents) &&
    d.discountCents > 0 &&
    Number.isSafeInteger(d.paidCents) &&
    d.paidCents >= 0 &&
    d.listCents === listCents &&
    d.paidCents === d.listCents - d.discountCents
  );
}

/** What is paid: the list price less an applied discount. */
export function paidCentsOf(
  d: FirstDiscount | undefined,
  listCents: number,
): number {
  return appliedDiscount(d, listCents) ? d.paidCents : listCents;
}

export function isVoucherID(value: unknown): value is string {
  return typeof value === 'string' && VOUCHER_ID.test(value);
}
export function isDiscountCodeID(value: unknown): value is string {
  return typeof value === 'string' && CODE_ID.test(value);
}

@Injectable({ providedIn: 'root' })
export class QnastageDiscountLinks {
  private readonly doc = inject(DOCUMENT);
  private readonly auth = inject(SneatAuthStateService, { optional: true });
  /** The signed-in (non-guest) account, undefined when none or unknown. */
  private uid: string | undefined;

  constructor() {
    // Held links belong to the first account signed in with them: another
    // account on this device (a shared browser) never sees them, and
    // signing out forgets them.
    const sub = this.auth?.authUser.subscribe((user) => {
      const was = this.uid;
      this.uid = user && user.isAnonymous !== true ? user.uid : undefined;
      if (!this.uid) {
        if (was) this.clear(); // signed out
        return;
      }
      const held = this.stored();
      if ((held.voucher || held.code) && !held.owner)
        this.write({ ...held, owner: this.uid });
    });
    inject(DestroyRef).onDestroy(() => sub?.unsubscribe());
  }

  private storage(): Storage | undefined {
    try {
      return this.doc.defaultView?.localStorage ?? undefined;
    } catch {
      return undefined;
    }
  }

  /**
   * The links held for the signed-in account: none until it is known (with
   * sign-in on this page), and none of another account's.
   */
  read(): HeldDiscounts {
    const held = this.stored();
    if (!this.auth) return held; // no accounts here
    if (!this.uid || (held.owner && held.owner !== this.uid)) return {};
    return held;
  }

  /** What this device keeps, whoever's it is. */
  private stored(): HeldDiscounts {
    try {
      const raw = JSON.parse(
        this.storage()?.getItem(DISCOUNT_LINKS_KEY) ?? '{}',
      );
      if (!raw || typeof raw !== 'object') return {};
      const when = (v: unknown) =>
        typeof v === 'string' && Number.isFinite(Date.parse(v)) ? v : undefined;
      // An older device kept one time for both links.
      const voucherAt = when(raw.voucherAt) ?? when(raw.at);
      const codeAt = when(raw.codeAt) ?? when(raw.at);
      const owner = typeof raw.owner === 'string' ? raw.owner : undefined;
      return {
        ...(isVoucherID(raw.voucher) ? { voucher: raw.voucher } : {}),
        ...(isDiscountCodeID(raw.code) ? { code: raw.code } : {}),
        ...(isVoucherID(raw.voucher) && voucherAt ? { voucherAt } : {}),
        ...(isDiscountCodeID(raw.code) && codeAt ? { codeAt } : {}),
        ...(owner ? { owner } : {}),
      };
    } catch {
      return {};
    }
  }

  private write(held: HeldDiscounts): boolean {
    const store = this.storage();
    if (!store) return false; // nothing can be kept on this device
    try {
      if (held.voucher || held.code)
        store.setItem(DISCOUNT_LINKS_KEY, JSON.stringify(held));
      else store.removeItem(DISCOUNT_LINKS_KEY);
      return true;
    } catch {
      return false;
    }
  }

  /**
   * Keeps a link's voucher or code, each with when its link was first
   * opened (a held ID opened again keeps its time); a new one replaces the
   * held one of its kind. False when nothing could be kept (no valid ID, or
   * no storage on this device).
   */
  capture(voucher: unknown, code: unknown, now = new Date()): boolean {
    const v = isVoucherID(voucher) ? voucher : undefined;
    const c = isDiscountCodeID(code) ? code : undefined;
    if (!v && !c) return false;
    const at = now.toISOString();
    // Signed in: this account's links; signed out: unclaimed ones only.
    const kept = this.stored();
    const held = this.uid ? this.read() : kept.owner ? {} : kept;
    return this.write({
      ...held,
      ...(v
        ? {
            voucher: v,
            voucherAt:
              v === held.voucher && held.voucherAt ? held.voucherAt : at,
          }
        : {}),
      ...(c
        ? { code: c, codeAt: c === held.code && held.codeAt ? held.codeAt : at }
        : {}),
      ...(this.uid ? { owner: held.owner ?? this.uid } : {}),
    });
  }

  /** The discount checkout will try first: the voucher wins. */
  effective(): 'voucher' | 'code' | undefined {
    const kept = this.stored();
    const held = this.uid ? this.read() : kept.owner ? {} : kept;
    return held.voucher ? 'voucher' : held.code ? 'code' : undefined;
  }

  /** Forgets every held discount (sign-out, or an account that used its one). */
  clear(): void {
    this.write({});
  }

  /**
   * Forgets what a checkout's answer proves can never apply: all held
   * discounts when the account is past its first purchase or used its
   * discount; the one presented discount when it is the account's own,
   * used, expired, revoked or unknown.
   */
  settle(presented: readonly string[], reason: string | undefined): void {
    if (!reason) return;
    if (SPENT_FOR_ACCOUNT.has(reason)) {
      this.clear();
      return;
    }
    if (!SPENT_DISCOUNT.has(reason) || presented.length !== 1) return;
    const held = this.read();
    const [id] = presented;
    this.write({
      ...(held.voucher && held.voucher !== id
        ? { voucher: held.voucher, voucherAt: held.voucherAt }
        : {}),
      ...(held.code && held.code !== id
        ? { code: held.code, codeAt: held.codeAt }
        : {}),
      ...(held.owner ? { owner: held.owner } : {}),
    });
  }

  /** The held IDs, voucher first (it wins when both apply). */
  codes(): string[] {
    const held = this.read();
    return [held.voucher, held.code].filter((c): c is string => !!c);
  }

  /** The held IDs as create_show referral observations, each at its own time. */
  referralObservations(): { code: string; at: string }[] {
    const held = this.read();
    const epoch = new Date(0).toISOString();
    return [
      ...(held.voucher
        ? [{ code: held.voucher, at: held.voucherAt ?? epoch }]
        : []),
      ...(held.code ? [{ code: held.code, at: held.codeAt ?? epoch }] : []),
    ];
  }
}
