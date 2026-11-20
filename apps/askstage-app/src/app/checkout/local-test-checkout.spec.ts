import { TestBed } from '@angular/core/testing';
import { ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from '@sneat/extension-askstage';
import { describe, expect, it } from 'vitest';
import { ASKSTAGE_OPEN_CHECKOUT_PLANS } from './checkout-admission';
import {
  localTestCheckoutBuild,
  localTestCheckoutPlanList,
  localTestCheckoutPlans,
  provideLocalTestCheckoutPlans,
} from './local-test-checkout';

const at = (hostname: string) => ({ hostname });

describe('local TEST checkout plans', () => {
  it('opens every plan only in a local-test development build on localhost', () => {
    expect(localTestCheckoutPlans(at('localhost'), true, true)).toEqual(
      localTestCheckoutPlanList,
    );
    expect(localTestCheckoutPlans(at('127.0.0.1'), true, true)).toEqual(
      localTestCheckoutPlanList,
    );
    expect(localTestCheckoutPlanList).toEqual([
      'single',
      'pack5',
      'pack10',
      'weekly',
      'monthly',
    ]);
  });

  it('opens nothing when any guard fails', () => {
    expect(localTestCheckoutPlans(at('askstage.tv'), true, true)).toEqual([]);
    expect(localTestCheckoutPlans(at('localhost'), false, true)).toEqual([]);
    expect(localTestCheckoutPlans(at('localhost'), true, false)).toEqual([]);
    expect(localTestCheckoutPlans(undefined, true, true)).toEqual([]);
  });

  it('is not a local-test build under the unit-test configuration', () => {
    expect(localTestCheckoutBuild()).toBe(false);
    expect(provideLocalTestCheckoutPlans(at('localhost'))).toEqual([]);
  });

  it('opens the plans and the single-show TEST checkout, and nothing otherwise', () => {
    TestBed.configureTestingModule({
      providers: provideLocalTestCheckoutPlans(at('localhost'), true, true),
    });
    expect(TestBed.inject(ASKSTAGE_OPEN_CHECKOUT_PLANS)).toEqual(
      localTestCheckoutPlanList,
    );
    expect(TestBed.inject(ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED)).toBe(
      true,
    );
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: provideLocalTestCheckoutPlans(at('askstage.tv'), true, true),
    });
    expect(TestBed.inject(ASKSTAGE_OPEN_CHECKOUT_PLANS)).toEqual([]);
    expect(TestBed.inject(ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED)).toBe(
      false,
    );
  });
});
