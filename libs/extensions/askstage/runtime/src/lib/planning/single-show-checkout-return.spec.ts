import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { BehaviorSubject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from './single-show-checkout-api';
import {
  ASKSTAGE_SINGLE_SHOW_RETURN_STORE,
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
  // Each case differs from the accepted address in one thing only, so a
  // check that stops rejecting it fails here.
  const valid = (path = `/studio/show/${record.code}`, query = '') =>
    `${path}?singleTier=2&space=${record.spaceID}&show=${record.showID}${query}`;
  it('accepts the control address used by the rejections below', () => {
    expect(
      matchingSingleShowReturnPath(valid(), DATED_SHOW, {
        tier: '2',
        spaceID: record.spaceID,
        showID: record.showID,
      }),
    ).toBe(true);
  });
  it.each([
    `//evil.test${valid()}`,
    `//return.invalid${valid()}`, // a protocol-relative path, even to the base
    `/\\evil.test${valid()}`,
    `/\\return.invalid${valid()}`,
    valid(`/${record.code}`), // the bare path is gone
    valid(`/show/${record.code}`), // the pre-Studio prefix
    valid(`/host/${record.code}`),
    valid('/studio/show/bcdf23'), // another show's code
    valid(`/studio/show/${record.code}/edit`),
    valid(`/studio/show/${record.code}/`),
    valid(`/studio/show/${record.code.toUpperCase()}`),
    valid(undefined, '&next=https://evil.test'),
    valid(undefined, '&show=other'),
    valid(undefined, '#top'),
    valid().replace('singleTier=2', 'singleTier=3'),
    valid().replace(`space=${record.spaceID}`, 'space=wrong'),
    valid().replace(`show=${record.showID}`, 'show=other'),
  ])('rejects an arbitrary server return path %s', (path) => {
    expect(
      matchingSingleShowReturnPath(path, DATED_SHOW, {
        tier: '2',
        spaceID: record.spaceID,
        showID: record.showID,
      }),
    ).toBe(false);
  });
  it('matches a demo (no tier) only with singleTier=0', () => {
    const quote = { spaceID: record.spaceID, showID: record.showID };
    const demo = valid().replace('singleTier=2', 'singleTier=0');
    expect(matchingSingleShowReturnPath(demo, DATED_SHOW, quote)).toBe(true);
    expect(matchingSingleShowReturnPath(valid(), DATED_SHOW, quote)).toBe(
      false,
    );
  });
  it('accepts exactly the authorized show, Space and verified bracket under /studio/show/, independent of query ordering', () => {
    expect(
      matchingSingleShowReturnPath(
        `/studio/show/${record.code}?show=${record.showID}&singleTier=2&space=${record.spaceID}`,
        DATED_SHOW,
        { tier: '2', spaceID: record.spaceID, showID: record.showID },
      ),
    ).toBe(true);
  });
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
            provide: ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
            useValue: true,
          },
          { provide: ASKSTAGE_SINGLE_SHOW_RETURN_STORE, useValue: store },
          {
            provide: ASKSTAGE_AUDIENCE_VIEWER,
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
      expect(navigate).toHaveBeenCalledWith(['/studio/show', record.code], {
        queryParams: {
          singleTier: '2',
          space: record.spaceID,
          show: record.showID,
        },
        replaceUrl: true,
      });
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
        { provide: ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED, useValue: true },
        { provide: ASKSTAGE_SINGLE_SHOW_RETURN_STORE, useValue: store },
        {
          provide: ASKSTAGE_AUDIENCE_VIEWER,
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
