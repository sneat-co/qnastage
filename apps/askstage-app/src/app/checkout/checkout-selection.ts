import type { ParamMap } from '@angular/router';

const plans = ['single', 'pack5', 'pack10', 'weekly', 'monthly'] as const;
export type CheckoutPlan = (typeof plans)[number];

export const showsPerPlan = {
  single: 1,
  pack5: 5,
  pack10: 10,
  weekly: 4,
  monthly: 12,
} satisfies Record<CheckoutPlan, number>;

// Product prices in whole euros. This is a preview of commercial terms.
export const checkoutTiers = [
  { id: '0', label: 'Up to 999', single: 19 },
  { id: '1', label: '1,000–9,999', single: 29 },
  { id: '2', label: '10,000–99,999', single: 39 },
  { id: '3', label: '100,000–999,999', single: 49 },
  { id: '4', label: '1,000,000–9,999,999', single: 59 },
  { id: '5', label: '10,000,000+', single: 69 },
] as const;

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
    single: prices.single,
    pack5: prices.single - 4,
    pack10: prices.single - 8,
    weekly: prices.single - 10,
    monthly: prices.single - 11,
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
    total,
    perShow,
    packReturnExample,
  };
}
