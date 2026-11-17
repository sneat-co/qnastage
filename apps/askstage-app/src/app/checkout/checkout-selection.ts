import type { ParamMap } from '@angular/router';

const plans = ['single', 'pack4', 'pack10', 'weekly', 'monthly'] as const;
export type CheckoutPlan = (typeof plans)[number];

// Product prices in whole euros. This is a preview of commercial terms.
const tiers = new Map([
  ['0', { audience: 'Up to 999', single: 19, pack4: 34, pack10: 81 }],
  ['1', { audience: '1,000–9,999', single: 29, pack4: 72, pack10: 171 }],
  ['2', { audience: '10,000–99,999', single: 39, pack4: 110, pack10: 261 }],
  ['3', { audience: '100,000–999,999', single: 49, pack4: 148, pack10: 351 }],
  [
    '4',
    { audience: '1,000,000–9,999,999', single: 59, pack4: 186, pack10: 441 },
  ],
  ['5', { audience: '10,000,000+', single: 69, pack4: 224, pack10: 531 }],
]);

export function isCheckoutPlan(value: unknown): value is CheckoutPlan {
  return plans.some((plan) => plan === value);
}

export function checkoutSelection(query: ParamMap) {
  const tierValues = query.getAll('tier');
  const planValues = query.getAll('plan');
  const tier = tierValues[0];
  const plan = planValues.length === 0 ? 'single' : planValues[0];
  const prices = tiers.get(tier);
  if (
    tierValues.length !== 1 ||
    planValues.length > 1 ||
    !prices ||
    !isCheckoutPlan(plan)
  ) {
    return undefined;
  }

  const totals = {
    single: prices.single,
    pack4: prices.pack4,
    pack10: prices.pack10,
    weekly: (prices.single - 10) * 4,
    monthly: (prices.single - 11) * 12,
  };
  return { tier, plan, audience: prices.audience, total: totals[plan] };
}
