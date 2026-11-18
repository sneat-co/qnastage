import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import type { ShowRefBody } from './planning-api';

/** Explicit host opt-in for an authenticated, isolated TEST rehearsal only. */
export const ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED =
  new InjectionToken<boolean>('ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED', {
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

export interface SingleShowQuote extends ShowRefBody {
  readonly tier: string;
  readonly priceCents: number;
  readonly currency: string;
  readonly scheduledStart: string;
  readonly channel: { readonly platform: string; readonly handle: string };
  readonly quoteRevision: string;
  readonly terms: SingleShowTerms;
}

export interface OpenSingleShowBody extends ShowRefBody {
  readonly channel: SingleShowQuote['channel'];
  readonly tier: string;
  readonly priceCents: number;
  readonly currency: string;
  readonly quoteRevision: string;
  readonly terms: {
    readonly accepted: true;
    readonly version: string;
    readonly refundTerms: string;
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
  quote(body: ShowRefBody): Promise<SingleShowQuote>;
  open(body: OpenSingleShowBody): Promise<SingleShowCheckout>;
}

export const ASKSTAGE_SINGLE_SHOW_CHECKOUT_API =
  new InjectionToken<SingleShowCheckoutApi>(
    'ASKSTAGE_SINGLE_SHOW_CHECKOUT_API',
    { providedIn: 'root', factory: () => inject(SneatSingleShowCheckoutApi) },
  );

@Injectable({ providedIn: 'root' })
export class SneatSingleShowCheckoutApi implements SingleShowCheckoutApi {
  private readonly api = inject(SneatApiService);
  quote(body: ShowRefBody): Promise<SingleShowQuote> {
    // No browser tier: read the currently verified channel's actual bracket.
    return firstValueFrom(
      this.api.post<SingleShowQuote>('askstage/single_show_offer', body),
    );
  }
  open(body: OpenSingleShowBody): Promise<SingleShowCheckout> {
    return firstValueFrom(
      this.api.post<SingleShowCheckout>(
        'askstage/open_single_show_checkout',
        body,
      ),
    );
  }
}

/** A live Checkout Session must never be opened from this TEST-only surface. */
export function singleShowTestCheckoutURL(value: string): string {
  const url = new URL(value);
  if (
    url.origin !== 'https://checkout.stripe.com' ||
    url.username ||
    url.password ||
    !url.pathname.startsWith('/c/pay/cs_test_')
  )
    throw new Error('Invalid TEST checkout');
  return url.href;
}

export const ASKSTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE = new InjectionToken<
  (url: string) => void
>('ASKSTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE', {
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

export const SINGLE_SHOW_AUDIENCE = [
  'Up to 999',
  '1,000–9,999',
  '10,000–99,999',
  '100,000–999,999',
  '1,000,000–9,999,999',
  '10,000,000+',
];

/** Missing policy content never falls back to marketing copy or placeholder terms. */
export function validSingleShowQuote(
  q: SingleShowQuote,
  ref: ShowRefBody,
): boolean {
  return (
    !!q &&
    q.spaceID === ref.spaceID &&
    q.showID === ref.showID &&
    /^[0-5]$/.test(q.tier) &&
    q.currency === 'EUR' &&
    Number.isSafeInteger(q.priceCents) &&
    q.priceCents > 0 &&
    Number.isFinite(Date.parse(q.scheduledStart)) &&
    !!q.channel?.platform?.trim() &&
    !!q.channel?.handle?.trim() &&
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
    q.channel.platform,
    q.channel.handle,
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
  ]);
}
