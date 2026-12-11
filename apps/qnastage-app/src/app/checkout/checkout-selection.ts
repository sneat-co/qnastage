import { paidShowAudienceBrackets } from '@sneat/extension-qnastage';
import type { ParamMap } from '@angular/router';

export const checkoutTiers = paidShowAudienceBrackets;

export type FoundingTierID = 'backer' | 'believer' | 'champion';
export type FoundingCurrency = 'EUR' | 'USD';
export type HostingOfferVersion = 'solo-v1' | 'studio-v1';
export type HostingPlanKey =
  | 'single'
  | 'pack1'
  | 'pack5'
  | 'pack10'
  | 'weekly'
  | 'monthly';

export interface FoundingTierSpec {
  id: FoundingTierID;
  name: string;
  discountBp: number;
  initialAllocation: number;
  contributionMinor: Readonly<Record<FoundingCurrency, number>>;
  effectivePowerMinor: Readonly<Record<FoundingCurrency, number>>;
}

export const FOUNDING_TIERS: readonly FoundingTierSpec[] = [
  {
    id: 'backer',
    name: 'AskStage Backer',
    discountBp: 2000,
    initialAllocation: 200,
    contributionMinor: { EUR: 25000, USD: 27500 },
    effectivePowerMinor: { EUR: 31250, USD: 34375 },
  },
  {
    id: 'believer',
    name: 'AskStage Believer',
    discountBp: 3000,
    initialAllocation: 100,
    contributionMinor: { EUR: 50000, USD: 55000 },
    effectivePowerMinor: { EUR: 71429, USD: 78571 },
  },
  {
    id: 'champion',
    name: 'AskStage Champion',
    discountBp: 5000,
    initialAllocation: 50,
    contributionMinor: { EUR: 100000, USD: 110000 },
    effectivePowerMinor: { EUR: 200000, USD: 220000 },
  },
];

export interface HostingOfferSpec {
  version: HostingOfferVersion;
  label: string;
  maxOnScreen: number;
  maxGuests: number;
  pricesMinor: Readonly<
    Record<FoundingCurrency, Readonly<Record<HostingPlanKey, number>>>
  >;
}

export const HOSTING_PLAN_UNITS: Readonly<Record<HostingPlanKey, number>> = {
  single: 1,
  pack1: 1,
  pack5: 5,
  pack10: 10,
  weekly: 4,
  monthly: 12,
};

export const HOSTING_OFFERS: readonly HostingOfferSpec[] = [
  {
    version: 'solo-v1',
    label: 'Solo Creator',
    maxOnScreen: 3,
    maxGuests: 2,
    pricesMinor: {
      EUR: {
        single: 1200,
        pack1: 1200,
        pack5: 5700,
        pack10: 10800,
        weekly: 4200,
        monthly: 13200,
      },
      USD: {
        single: 1320,
        pack1: 1320,
        pack5: 6270,
        pack10: 11880,
        weekly: 4620,
        monthly: 14520,
      },
    },
  },
  {
    version: 'studio-v1',
    label: 'Studio',
    maxOnScreen: 6,
    maxGuests: 5,
    pricesMinor: {
      EUR: {
        single: 1900,
        pack1: 1900,
        pack5: 9025,
        pack10: 17100,
        weekly: 6600,
        monthly: 21000,
      },
      USD: {
        single: 2090,
        pack1: 2090,
        pack5: 9928,
        pack10: 18810,
        weekly: 7260,
        monthly: 23100,
      },
    },
  },
];

export function isFoundingTierID(v: unknown): v is FoundingTierID {
  return v === 'backer' || v === 'believer' || v === 'champion';
}

export function isHostingOfferVersion(v: unknown): v is HostingOfferVersion {
  return v === 'solo-v1' || v === 'studio-v1';
}

export function normalizeCurrency(v: unknown): FoundingCurrency {
  return v === 'USD' ? 'USD' : 'EUR';
}

/**
 * Resolves Founding Member price in minor cents matching Go's ResolvePrice rule:
 * applies the Founding discount on top of standard eligible plan catalogue
 * prices (including 5-packs, 10-packs, Monthly yearly, and Weekly), using the
 * same round-half-up integer basis-point arithmetic as Go.
 */
export function resolveMemberHostingPrice(
  offerVersion: HostingOfferVersion,
  plan: HostingPlanKey,
  currency: FoundingCurrency,
  discountBp: number,
): { regularMinor: number; memberMinor: number; savedMinor: number } {
  const offer = HOSTING_OFFERS.find((o) => o.version === offerVersion);
  if (!offer) return { regularMinor: 0, memberMinor: 0, savedMinor: 0 };
  const table = offer.pricesMinor[currency];
  const regularMinor = table[plan];
  const bp = Math.max(0, Math.min(10000, discountBp));
  if (bp === 0) {
    return { regularMinor, memberMinor: regularMinor, savedMinor: 0 };
  }
  const discountMinor = Math.floor((regularMinor * bp + 5000) / 10000);
  const memberMinor =
    discountMinor >= regularMinor ? 0 : regularMinor - discountMinor;
  return {
    regularMinor,
    memberMinor,
    savedMinor: Math.max(0, regularMinor - memberMinor),
  };
}

export function studioCheckoutSelection(query: ParamMap) {
  const offerValues = query.getAll('offer');
  if (offerValues.length !== 1) return undefined;
  const offerVersion = offerValues[0];
  if (!isHostingOfferVersion(offerVersion)) return undefined;
  const planValues = query.getAll('plan');
  const plan = planValues.length === 0 ? 'pack1' : planValues[0];
  if (planValues.length > 1 || !isCheckoutPlan(plan)) return undefined;
  const currency = normalizeCurrency(query.get('currency'));
  const offer = HOSTING_OFFERS.find((o) => o.version === offerVersion);
  if (!offer) return undefined;
  const regularMinor = offer.pricesMinor[currency][plan];
  return {
    offer,
    offerVersion,
    plan,
    currency,
    regularMinor,
    withTier: FOUNDING_TIERS.map((t) => ({
      tier: t,
      ...resolveMemberHostingPrice(offerVersion, plan, currency, t.discountBp),
    })),
  };
}

export function foundingCheckoutSelection(query: ParamMap) {
  const foundingValues = query.getAll('founding');
  if (foundingValues.length !== 1) return undefined;
  const tierId = foundingValues[0];
  if (!isFoundingTierID(tierId)) return undefined;
  const tier = FOUNDING_TIERS.find((t) => t.id === tierId);
  if (!tier) return undefined;
  const currency = normalizeCurrency(query.get('currency'));
  const contributionMinor = tier.contributionMinor[currency];
  const effectivePowerMinor = tier.effectivePowerMinor[currency];
  const offerVal = query.get('offer');
  let combined:
    | {
        offer: HostingOfferSpec;
        plan: HostingPlanKey;
        regularMinor: number;
        memberMinor: number;
        savedMinor: number;
        creditsRemainingMinor: number;
      }
    | undefined;
  if (offerVal && isHostingOfferVersion(offerVal)) {
    const planRaw = query.get('plan') ?? 'monthly';
    const plan: HostingPlanKey = isCheckoutPlan(planRaw) ? planRaw : 'monthly';
    const offer = HOSTING_OFFERS.find((o) => o.version === offerVal);
    if (!offer) return undefined;
    const price = resolveMemberHostingPrice(
      offerVal,
      plan,
      currency,
      tier.discountBp,
    );
    combined = {
      offer,
      plan,
      ...price,
      creditsRemainingMinor: Math.max(0, contributionMinor - price.memberMinor),
    };
  }
  return {
    tierId,
    tier,
    currency,
    contributionMinor,
    creditsMinor: contributionMinor,
    effectivePowerMinor,
    combined,
  };
}

const plans = ['pack5', 'pack10', 'pack1', 'single', 'weekly', 'monthly'] as const;
export type CheckoutPlan = (typeof plans)[number];

export const showsPerPlan = {
  pack5: 5,
  pack10: 10,
  pack1: 1,
  single: 1,
  weekly: 4,
  monthly: 12,
} satisfies Record<CheckoutPlan, number>;

export function isCheckoutPlan(value: unknown): value is CheckoutPlan {
  return plans.some((plan) => plan === value);
}

export function checkoutSelection(query: ParamMap) {
  const tierValues = query.getAll('tier');
  const planValues = query.getAll('plan');
  const tier = tierValues[0];
  const plan = planValues.length === 0 ? 'single' : planValues[0];
  const prices = checkoutTiers.find(({ id }) => id === tier);
  if (
    tierValues.length !== 1 ||
    planValues.length > 1 ||
    !prices ||
    !isCheckoutPlan(plan)
  ) {
    return undefined;
  }

  const perShow = {
    pack5: prices.single - 4,
    pack10: prices.single - 8,
    pack1: prices.single,
    single: prices.single,
    weekly: prices.single - 10,
    monthly: prices.monthly,
  };
  const total = perShow[plan] * showsPerPlan[plan];
  // Illustrative checkout copy. Paymentus calculates any actual refund
  // from the original purchase and its confirmed usage.
  const exampleUsed = plan === 'pack5' ? 3 : plan === 'pack10' ? 5 : 0;
  const packReturnExample = exampleUsed
    ? {
        used: exampleUsed,
        remaining: showsPerPlan[plan] - exampleUsed,
        refund: Math.max(0, total - exampleUsed * prices.single),
      }
    : undefined;
  return {
    tier,
    plan,
    audience: prices.label,
    roomPersonMinutes: prices.roomPersonMinutes,
    total,
    perShow,
    packReturnExample,
  };
}
