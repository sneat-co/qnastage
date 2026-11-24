import { TestBed } from '@angular/core/testing';
import {
  provideRouter,
  Router,
  UrlTree,
  type ActivatedRouteSnapshot,
  type RouterStateSnapshot,
  convertToParamMap,
} from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { AuthStatuses, SneatAuthStateService } from '@sneat/auth-core';
import { BehaviorSubject, NEVER, of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import {
  QNASTAGE_CHECKOUT_PLANS_ANSWER,
  QNASTAGE_OPEN_CHECKOUT_PLANS,
  purchaseEntryGuard,
  ServedCheckoutPlans,
} from './checkout-admission';

function setup(answer: () => Promise<unknown>, local: string[] = []) {
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      { provide: QNASTAGE_CHECKOUT_PLANS_ANSWER, useValue: answer },
      { provide: QNASTAGE_OPEN_CHECKOUT_PLANS, useValue: local },
      {
        provide: SneatAuthStateService,
        useValue: {
          authStatus: new BehaviorSubject(AuthStatuses.authenticated),
        },
      },
    ],
  });
  return TestBed.inject(ServedCheckoutPlans);
}

function guard(query: Record<string, string>) {
  const route = {
    queryParamMap: convertToParamMap(query),
  } as ActivatedRouteSnapshot;
  const state = { url: '/purchases' } as RouterStateSnapshot;
  return TestBed.runInInjectionContext(
    () => purchaseEntryGuard(route, state) as Promise<boolean | UrlTree>,
  );
}

describe('the server opens pack checkout', () => {
  it('opens only the packs the server names', async () => {
    const plans = setup(() =>
      Promise.resolve({ open: ['pack1', 'pack5', 'pack10', 'weekly', 'single'] }),
    );
    await plans.load();
    expect(plans.isOpen('pack1')).toBe(true);
    expect(plans.isOpen('pack5')).toBe(true);
    expect(plans.isOpen('pack10')).toBe(true);
    // Recurring plans and legacy single-show rail have no LIVE rail: only this build opens them.
    expect(plans.isOpen('weekly')).toBe(false);
    expect(plans.isOpen('single')).toBe(false);
  });

  it('stays closed until the server answers, and on a closed answer', async () => {
    let answer: (v: unknown) => void = () => undefined;
    const plans = setup(() => new Promise((resolve) => (answer = resolve)));
    expect(plans.isOpen('pack5')).toBe(false);
    answer({ open: [] });
    await plans.load();
    expect(plans.isOpen('pack5')).toBe(false);
  });

  it.each([null, 'pack5', { open: 'pack5' }, {}])(
    'stays closed on a malformed answer %j',
    async (body) => {
      const plans = setup(() => Promise.resolve(body));
      await plans.load();
      expect(plans.isOpen('pack5')).toBe(false);
    },
  );

  it('stays closed when the answer fails, and asks again after a pause', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      const answer = vi
        .fn<() => Promise<unknown>>()
        .mockRejectedValueOnce(new Error('offline'))
        .mockResolvedValue({ open: ['pack5'] });
      const plans = setup(answer);
      await plans.load();
      expect(plans.isOpen('pack5')).toBe(false);
      await plans.load();
      expect(answer).toHaveBeenCalledTimes(1);
      vi.setSystemTime(Date.now() + 30001);
      await plans.load();
      expect(plans.isOpen('pack5')).toBe(true);
      await plans.load();
      expect(answer).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it('gives up on a slow answer and stays closed', async () => {
    vi.useFakeTimers();
    const getAsAnonymous = vi.fn(() => NEVER);
    try {
      TestBed.configureTestingModule({
        providers: [
          {
            provide: SneatApiService,
            useValue: { getAsAnonymous },
          },
        ],
      });
      const plans = TestBed.inject(ServedCheckoutPlans);
      const loaded = plans.load();
      await vi.advanceTimersByTimeAsync(5001);
      await loaded;
      expect(plans.isOpen('pack5')).toBe(false);
      expect(getAsAnonymous).toHaveBeenCalledTimes(1);
      // A timeout pauses like a failure: no request until 30 s have passed.
      await vi.advanceTimersByTimeAsync(29_000);
      await plans.load();
      expect(getAsAnonymous).toHaveBeenCalledTimes(1);
      await vi.advanceTimersByTimeAsync(1_000);
      void plans.load();
      expect(getAsAnonymous).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps this build's own open plans", async () => {
    const plans = setup(() => Promise.resolve({ open: [] }), ['weekly']);
    await plans.load();
    expect(plans.isOpen('weekly')).toBe(true);
    expect(plans.isOpen('pack5')).toBe(false);
  });

  it('reads the public answer through the API by default', async () => {
    const getAsAnonymous = vi.fn(() => of({ open: ['pack10'] }));
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: { getAsAnonymous } }],
    });
    const plans = TestBed.inject(ServedCheckoutPlans);
    await plans.load();
    expect(getAsAnonymous).toHaveBeenCalledWith('qnastage/checkout_plans');
    expect(plans.isOpen('pack10')).toBe(true);
  });

  it('lets a pack link through the guard only once the server opens it', async () => {
    setup(() => Promise.resolve({ open: ['pack5'] }));
    expect(await guard({ tier: '0', plan: 'pack5' })).toBe(true);
    const closed = await guard({ tier: '0', plan: 'pack10', space: 's' });
    expect(closed).toBeInstanceOf(UrlTree);
    expect(TestBed.inject(Router).serializeUrl(closed as UrlTree)).toBe(
      '/checkout?tier=0&plan=pack10&space=s',
    );
    // Account management never waits on the answer.
    expect(await guard({ tier: '0', plan: 'pack10', billing: '1' })).toBe(true);
  });
});
