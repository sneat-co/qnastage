import { paidShowAudienceBrackets } from '@sneat/extension-qnastage';
import type { ParamMap } from '@angular/router';

export const checkoutTiers = paidShowAudienceBrackets;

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
    roomPersonMinutes: prices.roomPersonMinutes,
    total,
    perShow,
    packReturnExample,
  };
}
