import { paidShowAudienceBracket } from './paid-show-audience-brackets';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import type { ShowRefBody } from './planning-api';
import { paidCentsOf, type FirstDiscount } from './discount-links';
import type { WithdrawalConsentBody } from './withdrawal-consent';

/** Explicit host opt-in for an authenticated, isolated TEST rehearsal only. */
export const QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED =
  new InjectionToken<boolean>('QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED', {
    providedIn: 'root',
    factory: () => false,
  });

export interface SingleShowTerms {
  readonly version: string;
  readonly refundTerms: string;
  readonly text: string;
  readonly refundText: string;
  readonly termsURL?: string;
  readonly refundTermsURL?: string;
}

/** The EUR 5 demo's price (500 cents); a demo's offer has no tier. */
export const DEMO_PRICE_CENTS = 500;

/** A show reference that asks for the demo offer (`demo: true`; the tier is ignored). */
export interface SingleShowRef extends ShowRefBody {
  readonly demo?: true;
  /** First-purchase discount IDs this device holds (a voucher and/or a code). */
  readonly discountCodes?: readonly string[];
}

export interface SingleShowQuote extends ShowRefBody {
  /** Omitted for a demo. */
  readonly tier?: string;
  readonly demo?: boolean;
  readonly priceCents: number;
  readonly currency: string;
  readonly scheduledStart: string;
  /** Omitted for a demo. */
  readonly channel?: { readonly platform: string; readonly handle: string };
  readonly quoteRevision: string;
  readonly terms: SingleShowTerms;
  /** The first-purchase discount (priceCents is the list price), or why none applies. */
  readonly discount?: FirstDiscount;
}

/** What the show's checkout charges: the list price less an applied discount. */
export function singleShowPaidCents(q: SingleShowQuote): number {
  return paidCentsOf(q.discount, q.priceCents);
}

export interface OpenSingleShowBody extends ShowRefBody {
  readonly channel?: SingleShowQuote['channel'];
  readonly tier?: string;
  readonly demo?: true;
  readonly priceCents: number;
  readonly currency: string;
  readonly quoteRevision: string;
  readonly discountCodes?: readonly string[];
  readonly terms: {
    readonly accepted: true;
    readonly version: string;
    readonly refundTerms: string;
    /** The ticked withdrawal-right line; the server refuses without it. */
    readonly withdrawal: WithdrawalConsentBody;
  };
}

export interface SingleShowCheckout extends ShowRefBody {
  readonly chargeID: string;
  readonly state: string;
  readonly url?: string;
  readonly retryAfter?: number;
  readonly returnPath?: string;
  readonly terms: SingleShowTerms;
}

export interface SingleShowCheckoutApi {
  quote(body: SingleShowRef): Promise<SingleShowQuote>;
  open(body: OpenSingleShowBody): Promise<SingleShowCheckout>;
}

export const QNASTAGE_SINGLE_SHOW_CHECKOUT_API =
  new InjectionToken<SingleShowCheckoutApi>(
    'QNASTAGE_SINGLE_SHOW_CHECKOUT_API',
    { providedIn: 'root', factory: () => inject(SneatSingleShowCheckoutApi) },
  );

@Injectable({ providedIn: 'root' })
export class SneatSingleShowCheckoutApi implements SingleShowCheckoutApi {
  private readonly api = inject(SneatApiService);
  quote(body: SingleShowRef): Promise<SingleShowQuote> {
    // No browser tier: read the currently verified channel's actual bracket.
    return firstValueFrom(
      this.api.post<SingleShowQuote>('qnastage/single_show_offer', body),
    );
  }
  open(body: OpenSingleShowBody): Promise<SingleShowCheckout> {
    return firstValueFrom(
      this.api.post<SingleShowCheckout>(
        'qnastage/open_single_show_checkout',
        body,
      ),
    );
  }
}

/**
 * A Stripe-hosted TEST Checkout Session path, /{segment}/pay/cs_test_{id}:
 * Stripe serves both /c/pay/ and /g/pay/ (observed on API 2026-10-28.endive).
 * Exactly three segments and an alphanumeric ID, so no dot segment, encoded
 * slash or extra segment passes. Same expression as the backend's
 * testCheckoutPath.
 */
const TEST_CHECKOUT_PATH = /^\/[a-z]+\/pay\/cs_test_[A-Za-z0-9]+$/;

/** A live Checkout Session must never be opened from this TEST-only surface. */
export function singleShowTestCheckoutURL(value: string): string {
  const url = new URL(value);
  if (
    url.origin !== 'https://checkout.stripe.com' ||
    url.username ||
    url.password ||
    !TEST_CHECKOUT_PATH.test(url.pathname)
  )
    throw new Error('Invalid TEST checkout');
  return url.href;
}

export const QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE = new InjectionToken<
  (url: string) => void
>('QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE', {
  providedIn: 'root',
  factory: () => (url) =>
    window.location.assign(singleShowTestCheckoutURL(url)),
});

export function singleShowPolicyURL(
  value: string | undefined,
): string | undefined {
  if (!value) return undefined;
  try {
    const url = new URL(value);
    return url.protocol === 'https:' && !url.username && !url.password
      ? url.href
      : undefined;
  } catch {
    return undefined;
  }
}

/** Missing policy content never falls back to marketing copy or placeholder terms. */
export function validSingleShowQuote(
  q: SingleShowQuote,
  ref: SingleShowRef,
): boolean {
  const demo = ref.demo === true;
  return (
    !!q &&
    q.spaceID === ref.spaceID &&
    q.showID === ref.showID &&
    (demo
      ? q.priceCents === DEMO_PRICE_CENTS
      : !!paidShowAudienceBracket(q.tier ?? '')) &&
    q.currency === 'EUR' &&
    Number.isSafeInteger(q.priceCents) &&
    q.priceCents > 0 &&
    Number.isFinite(Date.parse(q.scheduledStart)) &&
    (demo || (!!q.channel?.platform?.trim() && !!q.channel?.handle?.trim())) &&
    /^[a-f0-9]{64}$/.test(q.quoteRevision) &&
    !!q.terms?.version?.trim() &&
    !!q.terms?.refundTerms?.trim() &&
    !!q.terms?.text?.trim() &&
    !!q.terms?.refundText?.trim()
  );
}

/** Also compare displayed content, even if an incorrectly configured server reuses a revision. */
export function singleShowQuoteIdentity(q: SingleShowQuote): string {
  return JSON.stringify([
    q.spaceID,
    q.showID,
    q.channel?.platform,
    q.channel?.handle,
    q.tier,
    q.priceCents,
    q.currency,
    q.scheduledStart,
    q.quoteRevision,
    q.terms.version,
    q.terms.refundTerms,
    q.terms.text,
    q.terms.refundText,
    q.terms.termsURL,
    q.terms.refundTermsURL,
    q.discount ?? null,
  ]);
}
