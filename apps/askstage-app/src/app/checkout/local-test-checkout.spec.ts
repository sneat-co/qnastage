import { TestBed } from '@angular/core/testing';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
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

/** The app's project.json, found upwards from the working directory (workspace root or the app folder). */
function readAppProject(): AppProject {
  for (let dir = process.cwd(); ; dir = dirname(dir)) {
    for (const path of [
      join(dir, 'apps/askstage-app/project.json'),
      join(dir, 'project.json'),
    ]) {
      if (existsSync(path)) {
        const project = JSON.parse(readFileSync(path, 'utf8')) as AppProject & {
          name?: string;
        };
        if (project.name === 'askstage-app') return project;
      }
    }
    if (dirname(dir) === dir)
      throw new Error('askstage-app project.json not found');
  }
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
    for (const flag of [false, undefined, null, 'true', 1, {}]) {
      expect(isLocalTestCheckoutFlag(flag)).toBe(false);
    }
  });

  it('defines the flag false for every build and true only for local-test', () => {
    const project = readAppProject();
    const { build, serve } = project.targets;
    expect(build.defaultConfiguration).toBe('production');
    expect(serve.defaultConfiguration).toBe('development');
    expect(build.options?.define?.[flag]).toBe('false');
    // Only local-test sets the flag true. Any other configuration with its own
    // define block must repeat false (a define block may replace the base one).
    for (const [name, c] of Object.entries(build.configurations ?? {})) {
      if (name === 'local-test') {
        expect(c.define?.[flag]).toBe('true');
      } else if (c.define) {
        expect(c.define[flag], name).toBe('false');
      }
    }
    // No other target sets the flag, and only serve:local-test builds local-test.
    for (const [target, t] of Object.entries(project.targets)) {
      if (target !== 'build') {
        expect(JSON.stringify(t), target).not.toContain(flag);
      }
      const builds = [
        ['options', t.options?.buildTarget],
        ...Object.entries(t.configurations ?? {}).map(([n, c]) => [
          n,
          c.buildTarget,
        ]),
      ].filter(([, b]) => typeof b === 'string' && b.endsWith(':local-test'));
      expect(builds, target).toEqual(
        target === 'serve'
          ? [['local-test', 'askstage-app:build:local-test']]
          : [],
      );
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
