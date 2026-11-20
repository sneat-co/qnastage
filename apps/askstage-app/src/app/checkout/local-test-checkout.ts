// Local TEST buying: opens every checkout plan against the sneat-go local
// TEST host (ASKSTAGE_LOCAL_TEST_CHECKOUT=1, emulators and Stripe TEST keys
// only). Three guards, all required:
//   - the `local-test` build configuration defines ASKSTAGE_LOCAL_TEST_CHECKOUT
//     (production never does, so the branch is removed from its bundle);
//   - a development build (isDevMode());
//   - the page is served from localhost or 127.0.0.1.
// Anywhere else ASKSTAGE_OPEN_CHECKOUT_PLANS keeps its default (no plan) and
// ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED its default (off).
// The server still verifies every purchase.

import { isDevMode, type Provider } from '@angular/core';
import { ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from '@sneat/extension-askstage';
import { ASKSTAGE_OPEN_CHECKOUT_PLANS } from './checkout-admission';
import type { CheckoutPlan } from './checkout-selection';

declare const ASKSTAGE_LOCAL_TEST_CHECKOUT: boolean | undefined;

export const localTestCheckoutPlanList: readonly CheckoutPlan[] = [
  'single',
  'pack5',
  'pack10',
  'weekly',
  'monthly',
];

type Loc = Pick<Location, 'hostname'> | undefined;

/** Whether this build was made with the `local-test` configuration. */
export function localTestCheckoutBuild(): boolean {
  return (
    typeof ASKSTAGE_LOCAL_TEST_CHECKOUT !== 'undefined' &&
    ASKSTAGE_LOCAL_TEST_CHECKOUT === true
  );
}

/** The plans to open, or none when any guard fails. */
export function localTestCheckoutPlans(
  location: Loc,
  build: boolean,
  devMode: boolean,
): readonly CheckoutPlan[] {
  if (
    !build ||
    !devMode ||
    !location ||
    !['localhost', '127.0.0.1'].includes(location.hostname)
  ) {
    return [];
  }
  return localTestCheckoutPlanList;
}

/**
 * For a local TEST build on localhost: every plan in ASKSTAGE_OPEN_CHECKOUT_PLANS
 * and the single-show TEST checkout on; nothing elsewhere.
 */
export function provideLocalTestCheckoutPlans(
  location: Loc = globalThis.location,
  build = localTestCheckoutBuild(),
  devMode = isDevMode(),
): Provider[] {
  const plans = localTestCheckoutPlans(location, build, devMode);
  return plans.length
    ? [
        { provide: ASKSTAGE_OPEN_CHECKOUT_PLANS, useValue: plans },
        { provide: ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED, useValue: true },
      ]
    : [];
}
