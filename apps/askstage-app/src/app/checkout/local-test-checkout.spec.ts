import { TestBed } from '@angular/core/testing';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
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

  it('counts only a boolean true flag as a local-test build', () => {
    expect(localTestCheckoutBuild(true)).toBe(true);
    for (const flag of [false, undefined, null, 'true', 1, {}]) {
      expect(localTestCheckoutBuild(flag)).toBe(false);
    }
  });

  it('defines the flag false for every build and true only for local-test', () => {
    const project = JSON.parse(
      readFileSync(
        resolve(process.cwd(), 'apps/askstage-app/project.json'),
        'utf8',
      ),
    ) as {
      targets: Record<
        string,
        {
          options?: { define?: Record<string, string> };
          configurations?: Record<
            string,
            { define?: Record<string, string>; buildTarget?: string }
          >;
          defaultConfiguration?: string;
        }
      >;
    };
    const { build, serve } = project.targets;
    expect(build.defaultConfiguration).toBe('production');
    expect(serve.defaultConfiguration).toBe('development');
    expect(build.options?.define?.['ASKSTAGE_LOCAL_TEST_CHECKOUT']).toBe(
      'false',
    );
    const overriding = Object.entries(build.configurations ?? {})
      .filter(
        ([, c]) => c.define?.['ASKSTAGE_LOCAL_TEST_CHECKOUT'] !== undefined,
      )
      .map(([name, c]) => [name, c.define?.['ASKSTAGE_LOCAL_TEST_CHECKOUT']]);
    expect(overriding).toEqual([['local-test', 'true']]);
    expect(serve.configurations?.['local-test']?.buildTarget).toBe(
      'askstage-app:build:local-test',
    );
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
