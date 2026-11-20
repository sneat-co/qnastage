// Local TEST buying: opens every checkout plan against the sneat-go local
// TEST host (ASKSTAGE_LOCAL_TEST_CHECKOUT=1, emulators and Stripe TEST keys
// only). Three guards, all required:
//   - the build defines ASKSTAGE_LOCAL_TEST_CHECKOUT as true: build.options
//     define it false for every configuration and only `local-test` overrides
//     it, so other bundles fold the check to false and drop the branch;
//   - a development build (isDevMode());
//   - the page is served from localhost or 127.0.0.1.
// Anywhere else ASKSTAGE_OPEN_CHECKOUT_PLANS keeps its default (no plan) and
// ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED its default (off).
// The server still verifies every purchase.

import { isDevMode, type Provider } from '@angular/core';
import { ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from '@sneat/extension-askstage';
import { ASKSTAGE_OPEN_CHECKOUT_PLANS } from './checkout-admission';
import type { CheckoutPlan } from './checkout-selection';

declare const ASKSTAGE_LOCAL_TEST_CHECKOUT: unknown;

// Every plan, in display order. The Record type makes a new CheckoutPlan a
// compile error here until it is listed.
const everyPlan: Record<CheckoutPlan, true> = {
  single: true,
  pack5: true,
  pack10: true,
  weekly: true,
  monthly: true,
};

export const localTestCheckoutPlanList = /* @__PURE__ */ Object.keys(
  everyPlan,
) as readonly CheckoutPlan[];

type Loc = Pick<Location, 'hostname'> | undefined;

/** Whether a build-time flag value means a local-test build: only boolean true. */
export function isLocalTestCheckoutFlag(flag: unknown): boolean {
  return flag === true;
}

/**
 * Whether this build was made with the `local-test` configuration. Every
 * other build defines the flag false, so the inline comparison folds to
 * false at build time (the same check isLocalTestCheckoutFlag makes; main.ts
 * repeats it inline, so the provider and the plan list are dropped from
 * those bundles).
 */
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
