import { inject, InjectionToken } from '@angular/core';
import { Router, type CanActivateFn } from '@angular/router';
import { sneatAuthGuard } from '@sneat/auth-core';
import { checkoutSelection, type CheckoutPlan } from './checkout-selection';

/** Plans whose new-buyer flow this deployment offers. The server verifies every purchase. */
export const ASKSTAGE_OPEN_CHECKOUT_PLANS = new InjectionToken<
  readonly CheckoutPlan[]
>('ASKSTAGE_OPEN_CHECKOUT_PLANS', { providedIn: 'root', factory: () => [] });

export function checkoutOpen(
  plans: readonly CheckoutPlan[],
  plan: CheckoutPlan,
): boolean {
  return Array.isArray(plans) && plans.includes(plan);
}

// Old new-purchase links can arrive directly at the authenticated page. Keep
// account management and provider return URLs on their original signed route.
export const purchaseEntryGuard: CanActivateFn = (route, state) => {
  const params = route.queryParamMap;
  const offer = checkoutSelection(params);
  if (
    offer &&
    params.get('billing') !== '1' &&
    !['success', 'cancel'].includes(params.get('singleShowCheckout') ?? '') &&
    !checkoutOpen(inject(ASKSTAGE_OPEN_CHECKOUT_PLANS), offer.plan)
  ) {
    return inject(Router).createUrlTree(['/checkout'], {
      queryParams: {
        tier: offer.tier,
        plan: offer.plan,
        space: params.get('space'),
        show: params.get('show'),
      },
    });
  }
  return sneatAuthGuard(route, state);
};
