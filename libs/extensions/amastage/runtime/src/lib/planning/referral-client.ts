import { InjectionToken } from '@angular/core';
import type { CreateShowBody } from './planning-api';

/** One public referral observation in the create_show request. */
export interface ReferralObservation {
  readonly code: string;
  readonly source?: string;
  readonly at: string;
}

/** The shared @sneat/auth-core referral store exports used by the application. */
export interface ReferralDeviceStore {
  isReferralCode(value: unknown): value is string;
  captureReferralFromUrl(url: URL): boolean;
  /** Returns fresh, distinct observations in device order, oldest first. */
  readReferralCodes(): readonly ReferralObservation[];
}

export interface AmastageReferralConfig {
  readonly serverAcceptsReferralCodes: boolean;
  /** Signed account recording is mounted by the native host. */
  readonly accountRecordingEnabled?: boolean;
  /** Finish any signed account handoff before the first-show transaction fixes the winner. */
  readonly beforeNewShow?: (requestID: string) => Promise<void>;
  /** Enable partner self-service only when the mint and landing are both available. */
  readonly partnerLinksEnabled?: boolean;
  /** Exact origin and path of the approved public referral landing page. */
  readonly landing: Pick<URL, 'origin' | 'pathname'>;
  readonly store: ReferralDeviceStore;
  /**
   * Affirmative first-ever eligibility for this signed-in creator and request
   * ID, based on durable product history. A list of visible shows is insufficient.
   */
  isFirstNewShowRequest(requestID: string): boolean;
}

/** The product host supplies this only when the referral contract is supported. */
export const AMASTAGE_REFERRAL_CONFIG =
  new InjectionToken<AmastageReferralConfig>('AMASTAGE_REFERRAL_CONFIG');

const MAX_REFERRAL_CODES = 10;
const sourcePattern = /^[a-z0-9_-]{1,32}$/;

/** Capture only a referral query on the explicitly configured landing page. */
export function captureAmastageReferral(
  rawUrl: string,
  config: AmastageReferralConfig | null = null,
): boolean {
  if (config?.serverAcceptsReferralCodes !== true) return false;
  if (/\s|%(?![a-f0-9]{2})/i.test(rawUrl)) return false;
  try {
    const url = new URL(rawUrl);
    if (
      url.protocol !== 'https:' ||
      url.username ||
      url.password ||
      url.hash ||
      url.origin !== config.landing.origin ||
      url.pathname !== config.landing.pathname
    ) {
      return false;
    }
    const query = url.searchParams;
    // The public link has exactly one ref and at most one src. Reject other
    // keys, including encoded or differently cased invite and PIN parameters.
    const refs = query.getAll('ref');
    const sources = query.getAll('src');
    let paramCount = 0;
    query.forEach(() => paramCount++);
    if (
      paramCount !== refs.length + sources.length ||
      refs.length !== 1 ||
      !config.store.isReferralCode(refs[0]) ||
      sources.length > 1 ||
      (sources.length === 1 && !sourcePattern.test(sources[0]))
    ) {
      return false;
    }
    return config.store.captureReferralFromUrl(url);
  } catch {
    return false;
  }
}

type ReferralCreateShowBody = CreateShowBody & {
  readonly referralCodes?: readonly ReferralObservation[];
};

/** Only the adapter can add referralCodes to the outbound body. */
export function createShowReferralBody(
  body: CreateShowBody,
  config: AmastageReferralConfig | null,
): ReferralCreateShowBody {
  let base = body;
  if (Object.prototype.hasOwnProperty.call(body, 'referralCodes')) {
    const copy: CreateShowBody & { referralCodes?: unknown } = { ...body };
    delete copy.referralCodes;
    base = copy;
  }
  if (
    config?.serverAcceptsReferralCodes !== true ||
    config.accountRecordingEnabled === true
  )
    return base;
  try {
    if (config.isFirstNewShowRequest(body.requestID) !== true) return base;
    const codes: ReferralObservation[] = [];
    for (const entry of config.store
      .readReferralCodes()
      .slice(-MAX_REFERRAL_CODES)) {
      if (
        !entry ||
        typeof entry !== 'object' ||
        Object.keys(entry).some(
          (key) => key !== 'code' && key !== 'source' && key !== 'at',
        ) ||
        !config.store.isReferralCode(entry.code) ||
        typeof entry.at !== 'string'
      ) {
        continue;
      }
      const time = Date.parse(entry.at);
      if (!Number.isFinite(time)) continue;
      const source = entry.source;
      codes.push({
        code: entry.code,
        at: new Date(time).toISOString(),
        ...(typeof source === 'string' && sourcePattern.test(source)
          ? { source }
          : {}),
      });
    }
    return codes.length ? { ...base, referralCodes: codes } : base;
  } catch {
    // Optional device state or unavailable eligibility must not block New show.
    return base;
  }
}

/**
 * Adds the discount links this device opened (a voucher or code ID) to the
 * referral codes: Invitus resolves each to its inviter or creator, who
 * becomes the referrer at the creator's first show. They are forwarded on
 * the same terms as referral codes: only when the server accepts them, for
 * an explicitly eligible first request, and never beside signed account
 * recording. The newest observations are kept, at most MAX_REFERRAL_CODES.
 */
export function withDiscountReferrals<T extends CreateShowBody>(
  body: T & { readonly referralCodes?: readonly ReferralObservation[] },
  discounts: readonly ReferralObservation[],
  config: AmastageReferralConfig | null,
): T & { readonly referralCodes?: readonly ReferralObservation[] } {
  if (
    !discounts.length ||
    config?.serverAcceptsReferralCodes !== true ||
    config.accountRecordingEnabled === true
  )
    return body;
  try {
    if (config.isFirstNewShowRequest(body.requestID) !== true) return body;
  } catch {
    return body;
  }
  const seen = new Set(discounts.map((d) => d.code));
  const codes = [
    ...(body.referralCodes ?? []).filter((c) => !seen.has(c.code)),
    ...discounts,
  ].slice(-MAX_REFERRAL_CODES);
  return { ...body, referralCodes: codes };
}
