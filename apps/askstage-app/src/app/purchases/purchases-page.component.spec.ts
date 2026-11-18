import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import {
  ASKSTAGE_PLANNER,
  ASKSTAGE_PLANNING_API,
  type PlannedShow,
} from '@sneat/extension-askstage';
import { BehaviorSubject, of } from 'rxjs';
import { appRoutes } from '../app.routes';
import { sneatAuthGuard } from '@sneat/auth-core';
import {
  hostedCheckoutURL,
  PurchaseApi,
  type ReturnQuote,
  type ShowPurchase,
} from './purchase-api';
import { PurchasesPageComponent } from './purchases-page.component';

const bought: ShowPurchase = {
  purchaseID: 'p1',
  plan: 'monthly',
  tier: '0',
  available: 0,
  reserved: 0,
  delivered: 3,
  refundEstimateCents: 3900,
  renewing: true,
  closed: false,
  expired: false,
  scheduledGrants: ['2026-12-01T13:45:00Z'],
  periodEnd: '2027-01-01T00:00:00Z',
};
describe('organizer purchase management', () => {
  let record: ShowPurchase;
  let user: BehaviorSubject<string | undefined>;
  let api: ReturnType<typeof createApi>;
  function createApi() {
    return {
      withdrawals: vi.fn<PurchaseApi['withdrawals']>(async () => ({
        enabled: false,
      })),
      subscriptions: vi.fn<PurchaseApi['subscriptions']>(async () => ({
        subscriptions: [record],
      })),
      list: vi.fn(async () => ({ purchases: [record] })),
      quote: vi.fn(async (): Promise<ReturnQuote> => ({
        refundCents: 3900,
        remaining: 9,
        revision: 'rev-1',
      })),
      confirm: vi.fn<PurchaseApi['confirm']>(async () => {
        record = { ...record, closed: true, renewing: false };
        return { refundCents: 3900, remaining: 9, revision: 'rev-2' };
      }),
      stop: vi.fn(async () => {
        record = { ...record, renewing: false };
        return { renewing: false };
      }),
      checkout: vi.fn<PurchaseApi['checkout']>(async () => ({
        checkoutURL: 'https://example.test/fake',
      })),
    };
  }
  let planningShows = vi.fn<(space: string) => Promise<PlannedShow[]>>();
  function draft(spaceID: string, id: string): PlannedShow {
    return {
      spaceID,
      id,
      code: 'rc8zf4',
      title: 'Friday conversation',
      state: 'planning',
      level: { kind: 'video' },
      createdBy: 'u1',
      createdAt: '2026-11-18T10:00:00Z',
      description: '',
    };
  }
  beforeEach(() => {
    planningShows = vi.fn(async (space: string) => [
      draft(space, 'draft'),
      { ...draft('other', 'foreign') },
      { ...draft(space, 'already'), state: 'scheduled' as const },
    ]);
    sessionStorage.clear();
    record = { ...bought };
    user = new BehaviorSubject<string | undefined>('u1');
    api = createApi();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'purchases', component: PurchasesPageComponent },
        ]),
        {
          provide: ASKSTAGE_PLANNER,
          useValue: {
            signedIn: of(true),
            account: of('ready'),
            spaces: of([
              { id: 'a', title: 'A' },
              { id: 'b', title: 'B' },
            ]),
            userID: user,
          },
        },
        { provide: PurchaseApi, useValue: api },
        { provide: ASKSTAGE_PLANNING_API, useValue: { planningShows } },
      ],
    });
  });
  afterEach(() => TestBed.resetTestingModule());

  it('selects only an editable plan in the authenticated team and carries all three source identifiers', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&plan=single&tier=2',
    );
    await settle(h);
    const picker = h.routeNativeElement?.querySelector(
      'askstage-single-show-picker',
    );
    if (!picker) throw new Error('Missing organizer show picker');
    expect(picker.textContent).toContain('€39');
    expect(
      Array.from(picker.querySelectorAll('option'), (o) => o.value),
    ).toEqual(['', 'draft']);
    const select = picker.querySelector('select');
    if (!select) throw new Error('Missing draft show selection');
    select.value = 'draft';
    select.dispatchEvent(new Event('change'));
    await settle(h);
    expect(picker.querySelector('a')?.getAttribute('href')).toBe(
      '/rc8zf4?singleTier=2&space=a&show=draft',
    );
    expect(picker.querySelector('[href*=new]')?.getAttribute('href')).toBe(
      '/shows/new?space=a&singleTier=2',
    );
    expect(api.list).not.toHaveBeenCalled();
    expect(api.checkout).not.toHaveBeenCalled();
  });
  it('cannot turn an unscoped or out-of-team show URL into a payment handoff', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&plan=single&tier=1&show=foreign',
    );
    await settle(h);
    expect(h.routeNativeElement?.textContent).toContain(
      'unavailable for checkout in this team',
    );
    expect(h.routeNativeElement?.querySelector('a[href*="rc8zf4"]')).toBeNull();
    await h.navigateByUrl('/purchases?plan=single&tier=1&show=draft');
    await settle(h);
    expect(
      h.routeNativeElement?.querySelector('askstage-single-show-picker'),
    ).toBeNull();
    expect(api.checkout).not.toHaveBeenCalled();
  });
  function button(h: RouterTestingHarness, label: string) {
    return Array.from(
      h.routeNativeElement?.querySelectorAll('button') ?? [],
    ).find((b) => b.textContent?.trim() === label);
  }
  function click(h: RouterTestingHarness, label: string) {
    const action = button(h, label);
    if (!action) throw new Error('Missing action ' + label);
    action.click();
  }
  async function settle(h: RouterTestingHarness) {
    await h.fixture.whenStable();
    h.detectChanges();
  }
  it('guards purchase management and requires an authorized team choice', async () => {
    expect(appRoutes.find((r) => r.path === 'purchases')?.canActivate).toEqual([
      sneatAuthGuard,
    ]);
    const h = await RouterTestingHarness.create('/purchases?space=foreign');
    await settle(h);
    expect(api.list).not.toHaveBeenCalled();
    const select = h.routeNativeElement?.querySelector('select');
    if (!select) throw new Error('Missing team chooser');
    select.value = 'b';
    select.dispatchEvent(new Event('change'));
    await settle(h);
    expect(api.list).toHaveBeenCalledWith('b');
    expect(api.checkout).not.toHaveBeenCalled();
  });
  it('shows the whole current-period surrender and reuses the request ID after ambiguous failure', async () => {
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    click(h, 'Get refund (up to €39)');
    await settle(h);
    expect(h.routeNativeElement?.textContent).toContain('€39.00');
    expect(h.routeNativeElement?.textContent).toContain('9 remaining shows');
    expect(api.confirm).not.toHaveBeenCalled();
    api.confirm.mockRejectedValueOnce(new Error('network'));
    click(h, 'Confirm return');
    await settle(h);
    expect(h.routeNativeElement?.querySelector('[role=alert]')).toBeTruthy();
    click(h, 'Confirm return');
    await settle(h);
    const key = api.confirm.mock.calls[0][2];
    expect(key).toBeTruthy();
    expect(api.confirm.mock.calls[1]).toEqual(['a', 'p1', key, 'rev-1']);
    expect(h.routeNativeElement?.textContent).toContain('Closed');
  });
  it('asks for the current quote when an older purchase list omits the estimate', async () => {
    delete record.refundEstimateCents;
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    click(h, 'Check refund amount');
    await settle(h);
    expect(api.quote).toHaveBeenCalledWith('a', 'p1');
    expect(button(h, 'Confirm return')).toBeDefined();
    expect(api.confirm).not.toHaveBeenCalled();
  });
  it('explains a zero quote when all five shows in a pack were delivered', async () => {
    record = {
      ...bought,
      plan: 'pack5',
      delivered: 5,
      renewing: false,
      scheduledGrants: [],
    };
    delete record.refundEstimateCents;
    api.quote.mockResolvedValueOnce({
      refundCents: 0,
      remaining: 0,
      revision: 'fully-used',
    });
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    click(h, 'Check refund amount');
    await settle(h);
    expect(h.routeNativeElement?.textContent).toContain(
      'The return value is €0. This purchase has no shows left to return.',
    );
    expect(button(h, 'Confirm return')).toBeUndefined();
    expect(api.confirm).not.toHaveBeenCalled();
  });
  it('retains shows on a zero quote and lets the customer stop only renewal', async () => {
    record = { ...record, refundEstimateCents: 0 };
    api.quote.mockResolvedValueOnce({
      refundCents: 0,
      remaining: 6,
      revision: 'v2',
    });
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    click(h, 'See refund calculation');
    await settle(h);
    expect(button(h, 'Confirm return')).toBeUndefined();
    expect(h.routeNativeElement?.textContent).toContain(
      'You keep your remaining shows',
    );
    const schedule = h.routeNativeElement?.querySelector('li')?.textContent;
    expect(schedule).toMatch(/Dec 1, 2026.*1:45:00\sPM UTC/);
    click(h, 'Stop renewal');
    await settle(h);
    expect(h.routeNativeElement?.querySelector('li')?.textContent).toBe(
      schedule,
    );
    expect(api.stop).toHaveBeenCalledOnce();
    expect(api.confirm).not.toHaveBeenCalled();
    expect(h.routeNativeElement?.textContent).toContain(
      'Your paid period continues',
    );
  });
  it('shows the exact expiry and removes actions for an expired period', async () => {
    record = { ...record, expired: true, available: 1 };
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    const text = h.routeNativeElement?.textContent;
    expect(text).toContain('Expired');
    expect(text).toMatch(/Jan 1, 2027.*12:00:00\sAM UTC/);
    expect(text).toContain('0 shows available across your purchases');
    expect(button(h, 'Get refund (up to €39)')).toBeUndefined();
    expect(button(h, 'Stop renewal')).toBeUndefined();
    expect(h.routeNativeElement?.querySelector('li')).toBeNull();
  });
  it('lets the original payer manage billing for a former team without requesting team usage', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1',
    );
    await settle(h);
    expect(api.subscriptions).toHaveBeenCalledWith('former');
    expect(api.list).not.toHaveBeenCalled();
    expect(h.routeNativeElement?.textContent).not.toContain('delivered');
    click(h, 'Stop renewal');
    await settle(h);
    expect(api.stop).toHaveBeenCalledWith('former', 'p1', expect.any(String));
    expect(button(h, 'Stop renewal')).toBeUndefined();
    user.next(undefined);
    await settle(h);
    expect(h.routeNativeElement?.textContent).not.toContain('Monthly plan');
  });
  it('resumes a positive accepted return after expiry with the original revision', async () => {
    record = {
      ...record,
      expired: true,
      pendingReturn: { refundCents: 3900, remaining: 9, revision: 'original' },
    };
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    expect(button(h, 'Get refund (up to €39)')).toBeUndefined();
    click(h, 'Resume return');
    await settle(h);
    expect(api.confirm).toHaveBeenCalledWith(
      'a',
      'p1',
      expect.any(String),
      'original',
    );
    expect(h.routeNativeElement?.textContent).toContain(
      'credited to your shared euro balance',
    );
  });
  it('blocks use and return for a payment under review', async () => {
    record = { ...record, available: 1, restricted: true };
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    expect(button(h, 'Get refund (up to €39)')).toBeUndefined();
    expect(h.routeNativeElement?.textContent).toContain('0 shows available');
    expect(h.routeNativeElement?.textContent).toContain('payment is reviewed');
  });
  it('blocks returns with reservations and hides a delayed quote after sign-out', async () => {
    record = { ...record, reserved: 1 };
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    expect(button(h, 'Get refund (up to €39)')).toBeUndefined();
    record = { ...record, reserved: 0 };
    click(h, 'Refresh purchases');
    await settle(h);
    let finish!: (q: ReturnQuote) => void;
    api.quote.mockImplementationOnce(
      () =>
        new Promise((r) => {
          finish = r;
        }),
    );
    click(h, 'Get refund (up to €39)');
    user.next(undefined);
    finish({ refundCents: 3900, remaining: 9, revision: 'late' });
    await settle(h);
    expect(button(h, 'Confirm return')).toBeUndefined();
    expect(api.confirm).not.toHaveBeenCalled();
  });
  it('keeps the order on ambiguous failure and starts a fresh one only after verified unpaid expiry', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=pack5',
    );
    await settle(h);
    api.checkout.mockRejectedValueOnce(new Error('network'));
    click(h, 'Continue to payment');
    await settle(h);
    api.checkout.mockRejectedValueOnce(
      new HttpErrorResponse({
        status: 409,
        error: { error: { code: 'checkout_expired_unpaid' } },
      }),
    );
    click(h, 'Continue to payment');
    await settle(h);
    expect(api.checkout.mock.calls[1][1]).toBe(api.checkout.mock.calls[0][1]);
    expect(h.routeNativeElement?.textContent).toContain(
      'expired without payment',
    );
    expect(api.checkout).toHaveBeenCalledTimes(2);
    click(h, 'Continue to payment');
    await settle(h);
    expect(api.checkout.mock.calls[2][1]).not.toBe(
      api.checkout.mock.calls[0][1],
    );
  });
  it('rejects an unexpected checkout destination and waits for an explicit purchase action', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=pack5',
    );
    await settle(h);
    expect(
      h.routeNativeElement?.querySelector(
        'a[href="/payment-and-refund-policy/"]',
      ),
    ).toBeTruthy();
    expect(api.checkout).not.toHaveBeenCalled();
    click(h, 'Continue to payment');
    await settle(h);
    expect(api.checkout).toHaveBeenCalledWith(
      'a',
      expect.any(String),
      '0',
      'pack5',
    );
    expect(h.routeNativeElement?.querySelector('[role=alert]')).toBeTruthy();
  });
});

describe('hosted checkout destination', () => {
  it.each([
    'javascript:alert(1)',
    'http://checkout.stripe.com/a',
    'https://checkout.stripe.com.example.com/a',
    'https://u:p@checkout.stripe.com/a',
    'https://checkout.stripe.com:444/a',
  ])('rejects %s', (url) => expect(() => hostedCheckoutURL(url)).toThrow());
  it('accepts HTTPS Stripe Checkout', () =>
    expect(
      hostedCheckoutURL('https://checkout.stripe.com/c/pay/cs_test_1'),
    ).toBe('https://checkout.stripe.com/c/pay/cs_test_1'));
});
