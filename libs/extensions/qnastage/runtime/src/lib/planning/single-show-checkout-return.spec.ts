import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { BehaviorSubject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from './single-show-checkout-api';
import {
  QNASTAGE_SINGLE_SHOW_RETURN_STORE,
  matchingSingleShowReturnPath,
  singleShowReturnStore,
  SINGLE_SHOW_RETURN_MAX_AGE_MS,
  type SingleShowReturnContext,
} from './single-show-checkout-return';
import { SingleShowCheckoutReturnComponent } from './single-show-checkout-return.component';
import { settle, DATED_SHOW } from './planning-fakes.testing';

const record: SingleShowReturnContext = {
  userID: 'organizer-a',
  spaceID: DATED_SHOW.spaceID,
  showID: DATED_SHOW.id,
  code: DATED_SHOW.code,
  handle: 'alex',
  tier: '2',
  chargeID: 'charge-a',
  createdAt: 1000,
};
function memory() {
  const values = new Map<string, string>();
  return {
    values,
    getItem: (k: string) => values.get(k) ?? null,
    setItem: (k: string, v: string) => {
      values.set(k, v);
    },
    removeItem: (k: string) => {
      values.delete(k);
    },
  };
}
afterEach(() => TestBed.resetTestingModule());
describe('single-show private per-tab TEST return', () => {
  it('stores only bounded structured references and expires them after 30 minutes', () => {
    const storage = memory();
    let now = 1000;
    const store = singleShowReturnStore(storage, () => now);
    store.save(record);
    expect(store.read('organizer-a')).toEqual(record);
    expect([...storage.values.values()][0]).not.toContain(
      'checkout.stripe.com',
    );
    now += SINGLE_SHOW_RETURN_MAX_AGE_MS;
    expect(store.read('organizer-a')).toBeUndefined();
    expect(storage.values.size).toBe(0);
  });
  it('does not restore a different account and discards the old private context', () => {
    const storage = memory();
    const store = singleShowReturnStore(storage, () => 1000);
    store.save(record);
    expect(store.read('organizer-b')).toBeUndefined();
    expect(store.read('organizer-a')).toBeUndefined();
  });
  it.each([
    { code: '//evil.test' },
    { tier: '6' },
    { createdAt: 2000 },
    { chargeID: '' },
    { showID: '../other' },
  ])('rejects invalid context: %j', (change) => {
    const store = singleShowReturnStore(memory(), () => 1000);
    expect(() => store.save({ ...record, ...change })).toThrow();
  });
  it.each([
    '//evil.test/rc8zf4?singleTier=2&space=space&show=show',
    '/studio/show/rc8zf4?singleTier=2&space=wrong&show=show',
    '/rc8zf4?singleTier=2&space=space&show=show', // the bare path is gone
    '/show/bcdf23?singleTier=2&space=space&show=show', // another show's code
    '/studio/show/rc8zf4/edit?singleTier=2&space=space&show=show',
    '/host/rc8zf4?singleTier=2&space=space&show=show',
    '/studio/show/rc8zf4?singleTier=2&space=space&show=show&next=https://evil.test',
  ])('rejects an arbitrary server return path %s', (path) => {
    expect(
      matchingSingleShowReturnPath(path, DATED_SHOW, {
        tier: '2',
        spaceID: DATED_SHOW.spaceID,
        showID: DATED_SHOW.id,
      }),
    ).toBe(false);
  });
  it.each(['/studio/show/', '/show/'])(
    'accepts exactly the authorized show, Space and verified bracket under %s, independent of query ordering',
    (prefix) => {
      // Both prefixes across the Studio release (batch review m1).
      expect(
        matchingSingleShowReturnPath(
          `${prefix}${record.code}?show=${record.showID}&singleTier=2&space=${record.spaceID}`,
          DATED_SHOW,
          { tier: '2', spaceID: record.spaceID, showID: record.showID },
        ),
      ).toBe(true);
    },
  );
  it.each(['success', 'cancel'] as const)(
    'restores %s to the same private detail without claiming payment',
    async (outcome) => {
      const storage = memory();
      const store = singleShowReturnStore(storage, () => 1000);
      store.save(record);
      const userID = new BehaviorSubject<string | undefined>('organizer-a');
      TestBed.configureTestingModule({
        imports: [SingleShowCheckoutReturnComponent],
        providers: [
          provideRouter([]),
          {
            provide: QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
            useValue: true,
          },
          { provide: QNASTAGE_SINGLE_SHOW_RETURN_STORE, useValue: store },
          {
            provide: QNASTAGE_AUDIENCE_VIEWER,
            useValue: { userID, signedIn: new BehaviorSubject(true) },
          },
        ],
      });
      const navigate = vi
        .spyOn(TestBed.inject(Router), 'navigate')
        .mockResolvedValue(true);
      const f = TestBed.createComponent(SingleShowCheckoutReturnComponent);
      f.componentRef.setInput('outcome', outcome);
      expect(await settle(f)).toContain('does not confirm payment');
      f.nativeElement.querySelector('button').click();
      expect(navigate).toHaveBeenCalledWith(
        ['/studio/p', 'alex', record.code],
        {
          queryParams: {
            singleTier: '2',
            space: record.spaceID,
            show: record.showID,
          },
          replaceUrl: true,
        },
      );
      userID.next('organizer-b');
      expect(await settle(f)).toContain('No recent checkout');
      expect(f.nativeElement.querySelector('button')).toBeNull();
      expect(f.nativeElement.querySelector('a').getAttribute('href')).toBe(
        '/studio',
      );
    },
  );
  it('rechecks expiry when the return action is clicked after sitting open', async () => {
    const storage = memory();
    let now = 1000;
    const store = singleShowReturnStore(storage, () => now);
    store.save(record);
    TestBed.configureTestingModule({
      imports: [SingleShowCheckoutReturnComponent],
      providers: [
        provideRouter([]),
        { provide: QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED, useValue: true },
        { provide: QNASTAGE_SINGLE_SHOW_RETURN_STORE, useValue: store },
        {
          provide: QNASTAGE_AUDIENCE_VIEWER,
          useValue: {
            userID: new BehaviorSubject('organizer-a'),
            signedIn: new BehaviorSubject(true),
          },
        },
      ],
    });
    const navigate = vi
      .spyOn(TestBed.inject(Router), 'navigate')
      .mockResolvedValue(true);
    const f = TestBed.createComponent(SingleShowCheckoutReturnComponent);
    f.componentRef.setInput('outcome', 'success');
    await settle(f);
    now += SINGLE_SHOW_RETURN_MAX_AGE_MS;
    f.nativeElement.querySelector('button').click();
    expect(await settle(f)).toContain('No recent checkout');
    expect(navigate).not.toHaveBeenCalled();
  });
});
