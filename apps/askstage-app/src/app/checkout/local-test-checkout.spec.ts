import { TestBed } from '@angular/core/testing';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from '@sneat/extension-askstage';
import { describe, expect, it } from 'vitest';
import { ASKSTAGE_OPEN_CHECKOUT_PLANS } from './checkout-admission';
import {
  isLocalTestCheckoutFlag,
  localTestCheckoutBuild,
  localTestCheckoutPlanList,
  localTestCheckoutPlans,
  provideLocalTestCheckoutPlans,
} from './local-test-checkout';

const at = (hostname: string) => ({ hostname });
const flag = 'ASKSTAGE_LOCAL_TEST_CHECKOUT';

interface TargetConfig {
  define?: Record<string, string>;
  buildTarget?: string;
}
interface AppProject {
  targets: Record<
    string,
    {
      options?: TargetConfig;
      configurations?: Record<string, TargetConfig>;
      defaultConfiguration?: string;
    }
  >;
}

/** The app's project.json, next to src/ (import.meta.url is this spec's source path). */
function readAppProject(): AppProject {
  // fileURLToPath, not new URL(path, import.meta.url): Vite rewrites that
  // pattern into an asset URL.
  const here = dirname(fileURLToPath(import.meta.url));
  return JSON.parse(
    readFileSync(join(here, '../../../project.json'), 'utf8'),
  ) as AppProject;
}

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
    expect(isLocalTestCheckoutFlag(true)).toBe(true);
    for (const value of [false, undefined, null, 'true', 1, {}]) {
      expect(isLocalTestCheckoutFlag(value)).toBe(false);
    }
  });

  it('defines the flag false for every build and true only for local-test', () => {
    const project = readAppProject();
    const { build, serve } = project.targets;
    expect(build.defaultConfiguration).toBe('production');
    expect(serve.defaultConfiguration).toBe('development');
    expect(build.options?.define?.[flag]).toBe('false');
    // Only local-test sets the flag true, and it exists. Any other
    // configuration with its own define block must repeat false (a define
    // block may replace the base one).
    expect(build.configurations?.['local-test']?.define?.[flag]).toBe('true');
    for (const [name, c] of Object.entries(build.configurations ?? {})) {
      if (name !== 'local-test' && c.define) {
        expect(c.define[flag], name).toBe('false');
      }
    }
    // Outside build, nothing sets the flag and nothing names local-test (a
    // buildTarget such as build:production,local-test, a -c local-test
    // command), except serve's own local-test configuration.
    expect(serve.configurations?.['local-test']).toEqual({
      buildTarget: 'askstage-app:build:local-test',
    });
    for (const [target, t] of Object.entries(project.targets)) {
      if (target === 'build') continue;
      const rest =
        target === 'serve'
          ? {
              ...t,
              configurations: Object.fromEntries(
                Object.entries(t.configurations ?? {}).filter(
                  ([n]) => n !== 'local-test',
                ),
              ),
            }
          : t;
      const text = JSON.stringify(rest);
      expect(text, target).not.toContain(flag);
      expect(text, target).not.toContain('local-test');
    }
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
