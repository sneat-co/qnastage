import {
  DISCOUNT_LINKS_KEY,
  WITHDRAWAL_CONSENT_VERSION,
} from '@sneat/extension-qnastage';
import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import {
  QNASTAGE_PLANNER,
  QNASTAGE_PLANNING_API,
  OrganiserSpace,
  type PlannedShow,
} from '@sneat/extension-qnastage';
import { BehaviorSubject, of } from 'rxjs';
import { appRoutes } from '../app.routes';
import {
  QNASTAGE_CHECKOUT_PLANS_ANSWER,
  QNASTAGE_OPEN_CHECKOUT_PLANS,
  purchaseEntryGuard,
} from '../checkout/checkout-admission';
import {
  hostedCheckoutURL,
  PurchaseApi,
  type ReturnQuote,
  type RenewalQuote,
  type ShowPurchase,
} from './purchase-api';
import { QNASTAGE_FOUNDING_API } from '../founding/founding-api';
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
  const renewal: RenewalQuote = {
    purchaseID: 'p1',
    periodStart: '2027-01-01T00:00:00Z',
    plan: 'monthly',
    currentAmountMinor: 9600,
    amountMinor: 21600,
    currency: 'EUR',
    tier: '1',
    decision: 'awaiting_acceptance',
    revision: 'a'.repeat(64),
  };
  function createApi() {
    return {
      withdrawals: vi.fn<PurchaseApi['withdrawals']>(async () => ({
        enabled: false,
      })),
      subscriptions: vi.fn<PurchaseApi['subscriptions']>(async () => ({
        subscriptions: [record],
      })),
      reviewRenewal: vi.fn<PurchaseApi['reviewRenewal']>(async () => ({
        ...renewal,
      })),
      acceptRenewal: vi.fn<PurchaseApi['acceptRenewal']>(async () => ({
        ...renewal,
        decision: 'accepted',
      })),
      list: vi.fn<PurchaseApi['list']>(async () => ({ purchases: [record] })),
      observeCheckout: vi.fn<PurchaseApi['observeCheckout']>(async () => ({
        state: 'open',
      })),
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
      quoteCheckout: vi.fn<PurchaseApi['quoteCheckout']>(
        async (_space, channel, plan) => ({
          ...channel,
          handle: '@verified-channel',
          subscribers: 1010,
          tier: '1',
          amountMinor: 12500,
          currency: 'EUR',
          plan,
          revision: 'receipt-1',
        }),
      ),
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
        {
          provide: QNASTAGE_CHECKOUT_PLANS_ANSWER,
          useValue: () => Promise.resolve({ open: [] }),
        },
        {
          provide: QNASTAGE_OPEN_CHECKOUT_PLANS,
          useValue: ['single', 'pack5', 'pack10', 'weekly', 'monthly'],
        },
        provideRouter([
          { path: 'purchases', component: PurchasesPageComponent },
        ]),
        {
          provide: QNASTAGE_PLANNER,
          useValue: {
            signedIn: of(true),
            account: of('ready'),
            memberSpaces: of(0),
            spaces: of([
              { id: 'a', title: 'A' },
              { id: 'b', title: 'B' },
            ]),
            userID: user,
          },
        },
        { provide: PurchaseApi, useValue: api },
        {
          provide: QNASTAGE_FOUNDING_API,
          useValue: {
            status: vi.fn(async () => ({})),
            directory: vi.fn(async () => ({ members: [] })),
            me: vi.fn(async () => ({ balanceMinor: 0 })),
            checkout: vi.fn(async () => ({})),
            transfer: vi.fn(async () => ({ transferred: true })),
            directoryOptIn: vi.fn(async () => ({ optIn: true })),
            refund: vi.fn(async () => ({ actionId: 'a1', outcome: 'applied' })),
          },
        },
        {
          provide: QNASTAGE_PLANNING_API,
          useValue: {
            planningShows,
            getAskPage: vi.fn(async (spaceID: string) =>
              spaceID === 'a'
                ? { handle: 'team-a', publishedAt: '2026-11-18T10:00:00Z' }
                : null,
            ),
          },
        },
      ],
    });
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it.each(['pack5', 'pack10', 'weekly', 'monthly'])(
    'sets up an organizer team before the first %s purchase with no show',
    async (plan) => {
      const teams = new BehaviorSubject<
        readonly { id: string; title: string }[]
      >([]);
      let failFirst: (() => void) | undefined;
      const membership = new BehaviorSubject<number | undefined>(0);
      const ensure = vi.fn(async () => {
        if (ensure.mock.calls.length === 1)
          await new Promise<void>((_, reject) => {
            failFirst = () => reject(Error('unavailable'));
          });
        const team = { id: 'new-team', title: 'Creator' };
        teams.next([team]);
        return team;
      });
      TestBed.overrideProvider(OrganiserSpace, { useValue: { ensure } });
      TestBed.overrideProvider(QNASTAGE_PLANNER, {
        useValue: {
          userID: user,
          signedIn: of(true),
          account: of('ready'),
          spaces: teams,
          memberSpaces: membership,
        },
      });
      api.list.mockResolvedValue({ purchases: [] });
      const url = '/purchases?tier=2&plan=' + plan;
      const h = await RouterTestingHarness.create(url);
      await settle(h);
      expect(ensure).not.toHaveBeenCalled();
      click(h, 'Set up my organizer team');
      h.detectChanges();
      teams.next([]);
      h.detectChanges();
      const pending = button(h, 'Setting up your team…');
      expect(pending?.disabled).toBe(true);
      const screen: PurchasesPageComponent =
        h.routeDebugElement?.componentInstance;
      await screen['createPurchaseTeam']();
      membership.next(undefined);
      h.detectChanges();
      membership.next(0);
      h.detectChanges();
      expect(button(h, 'Setting up your team…')?.disabled).toBe(true);
      expect(ensure).toHaveBeenCalledTimes(1);
      membership.next(undefined);
      h.detectChanges();
      if (!failFirst) throw Error('Missing setup attempt');
      failFirst();
      await expect(ensure.mock.results[0].value).rejects.toThrow('unavailable');
      await settle(h);
      membership.next(0);
      h.detectChanges();
      expect(h.routeNativeElement?.textContent).toContain(
        'could not be set up',
      );
      click(h, 'Set up my organizer team');
      await settle(h);
      expect(
        h.routeNativeElement?.querySelector('qnastage-verified-plan-checkout'),
      ).toBeTruthy();
      expect(TestBed.inject(Router).url).toBe(url);
      expect(api.list).toHaveBeenCalledWith('new-team');
      expect(planningShows).not.toHaveBeenCalled();
      expect(api.checkout).not.toHaveBeenCalled();
    },
  );

  it.each([
    { members: 1, suffix: '?tier=2&plan=pack5' },
    { members: undefined, suffix: '?tier=2&plan=weekly' },
    { members: 0, suffix: '?tier=2&plan=pack5&space=unrelated' },
    { members: 0, suffix: '' },
    { members: 0, suffix: '?tier=2&plan=single' },
    { members: 0, suffix: '?tier=2&plan=weekly&billing=1' },
  ])(
    'does not create a purchase team outside a first-time offer, $suffix ($members membership)',
    async ({ members, suffix }) => {
      const ensure = vi.fn();
      TestBed.overrideProvider(OrganiserSpace, { useValue: { ensure } });
      TestBed.overrideProvider(QNASTAGE_PLANNER, {
        useValue: {
          userID: user,
          signedIn: of(true),
          account: of('ready'),
          spaces: of([]),
          memberSpaces: of(members),
        },
      });
      const h = await RouterTestingHarness.create('/purchases' + suffix);
      await settle(h);
      expect(h.routeNativeElement?.textContent).not.toContain(
        'Set up my organizer team',
      );
      expect(ensure).not.toHaveBeenCalled();
    },
  );

  it.each([
    '/purchases?founding=backer',
    '/purchases?offer=studio-v1&plan=pack5',
  ])(
    'enables organizer team setup for zero-space arrivals on %s',
    async (url) => {
      TestBed.overrideProvider(QNASTAGE_CHECKOUT_PLANS_ANSWER, {
        useValue: async () => ({ open: ['studio-pack5'] }),
      });
      const ensure = vi.fn().mockRejectedValue(new Error('halt'));
      TestBed.overrideProvider(OrganiserSpace, { useValue: { ensure } });
      TestBed.overrideProvider(QNASTAGE_PLANNER, {
        useValue: {
          userID: user,
          signedIn: of(true),
          account: of('ready'),
          spaces: of([]),
          memberSpaces: of(0),
        },
      });
      const h = await RouterTestingHarness.create(url);
      await settle(h);
      expect(h.routeNativeElement?.textContent).toContain(
        'Set up my organizer team',
      );
      expect(ensure).not.toHaveBeenCalled();
    },
  );

  it('selects only an editable plan in the authenticated team and carries all three source identifiers', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&plan=single&tier=2',
    );
    await settle(h);
    const picker = h.routeNativeElement?.querySelector(
      'qnastage-single-show-picker',
    );
    if (!picker) throw new Error('Missing organizer show picker');
    expect(picker.textContent).toContain('€29');
    expect(
      Array.from(picker.querySelectorAll('option'), (o) => o.value),
    ).toEqual(['', 'draft']);
    const select = picker.querySelector('select');
    if (!select) throw new Error('Missing draft show selection');
    select.value = 'draft';
    select.dispatchEvent(new Event('change'));
    await settle(h);
    expect(picker.querySelector('a')?.getAttribute('href')).toBe(
      '/studio/p/team-a/rc8zf4?singleTier=2&space=a&show=draft',
    );
    expect(picker.querySelector('[href*=new]')?.getAttribute('href')).toBe(
      '/studio/p/team-a/new-show?singleTier=2',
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
      h.routeNativeElement?.querySelector('qnastage-single-show-picker'),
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
  function withdrawalBox(h: RouterTestingHarness) {
    return h.routeNativeElement?.querySelector<HTMLIonCheckboxElement>(
      'qnastage-verified-plan-checkout [data-test=withdrawal-consent]',
    );
  }
  function tickWithdrawal(h: RouterTestingHarness, checked = true) {
    const box = withdrawalBox(h);
    if (!box) throw new Error('Missing withdrawal consent');
    box.dispatchEvent(new CustomEvent('ionChange', { detail: { checked } }));
    h.detectChanges();
  }
  async function settle(h: RouterTestingHarness) {
    await h.fixture.whenStable();
    h.detectChanges();
  }
  it('guards purchase management and requires an authorized team choice', async () => {
    expect(appRoutes.find((r) => r.path === 'purchases')?.canActivate).toEqual([
      purchaseEntryGuard,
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
  it('returns a previously purchased period with admissions closed and reuses the request ID after an ambiguous failure', async () => {
    TestBed.overrideProvider(QNASTAGE_OPEN_CHECKOUT_PLANS, { useValue: [] });
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    click(h, 'Get refund (up to €39)');
    await settle(h);
    expect(h.routeNativeElement?.textContent).toContain('€39.00');
    expect(h.routeNativeElement?.textContent).toContain('9 remaining shows');
    expect(api.confirm).not.toHaveBeenCalled();
    api.confirm.mockRejectedValueOnce(new Error('network'));
    click(h, 'Confirm return to balance');
    await settle(h);
    expect(h.routeNativeElement?.querySelector('[role=alert]')).toBeTruthy();
    click(h, 'Confirm return to balance');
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
    expect(button(h, 'Confirm return to balance')).toBeDefined();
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
    expect(button(h, 'Confirm return to balance')).toBeUndefined();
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
    expect(button(h, 'Confirm return to balance')).toBeUndefined();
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
  it('groups only currently available shows once under their paid audience band', async () => {
    api.list.mockResolvedValue({
      purchases: [
        {
          ...bought,
          purchaseID: 'pack1',
          tier: '1',
          available: 1,
          reserved: 1,
        },
        {
          ...bought,
          purchaseID: 'current',
          tier: '1',
          available: 1,
          scheduledGrants: ['2030-12-10'],
        },
        { ...bought, purchaseID: 'larger', tier: '2', available: 3 },
        {
          ...bought,
          purchaseID: 'pending',
          tier: '1',
          available: 8,
          pendingReturn: { remaining: 8, refundCents: 20, revision: 'a' },
        },
        {
          ...bought,
          purchaseID: 'hold',
          tier: '1',
          available: 8,
          restricted: true,
        },
        {
          ...bought,
          purchaseID: 'ended',
          tier: '2',
          available: 8,
          closed: true,
        },
        {
          ...bought,
          purchaseID: 'expired',
          tier: '2',
          available: 8,
          expired: true,
        },
        { ...bought, purchaseID: 'locked', tier: '3', available: 0 },
      ],
    });
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    const summary = () =>
      h.routeNativeElement?.querySelector(
        'section[aria-labelledby="available-shows"]',
      )?.textContent;
    const table = h.routeNativeElement?.querySelector(
      'table[aria-labelledby="available-shows"]',
    );
    expect(
      Array.from(table?.querySelectorAll('th[scope="col"]') ?? [], (x) =>
        x.textContent?.trim(),
      ),
    ).toEqual(['Subscribers or followers', 'Shows']);
    expect(
      Array.from(table?.querySelectorAll('tbody tr') ?? [], (row) =>
        Array.from(row.children, (cell) => cell.textContent?.trim()),
      ),
    ).toEqual([
      ['1,000+', '2'],
      ['10,000+', '3'],
    ]);
    expect(summary()).not.toContain('100,000+');
    api.list.mockResolvedValue({
      purchases: [{ ...bought, tier: '1', available: 1 }],
    });
    click(h, 'Refresh purchases');
    await settle(h);
    expect(summary()).toContain('1,000+ — 1 show');
    expect(summary()).not.toContain('10,000+');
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
  function reviewedSubscription() {
    vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2026-11-18T12:00:00Z'));
    api.subscriptions.mockImplementation(async () => ({
      subscriptions: [{ ...record, renewalDecision: 'awaiting_acceptance' }],
    }));
  }
  it('opens the paid plan without accepting, shows exact next-period terms, and sends only the selected revision', async () => {
    reviewedSubscription();
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1',
    );
    await settle(h);
    expect(api.acceptRenewal).not.toHaveBeenCalled();
    expect(api.reviewRenewal).not.toHaveBeenCalled();
    click(h, 'Review next renewal');
    await settle(h);
    expect(api.reviewRenewal).toHaveBeenCalledWith('former', 'p1');
    expect(h.routeNativeElement?.textContent).toContain('€96.00');
    expect(h.routeNativeElement?.textContent).toContain('€216.00');
    expect(api.acceptRenewal).not.toHaveBeenCalled();
    click(h, 'Accept €216.00 for next period');
    await settle(h);
    expect(api.acceptRenewal).toHaveBeenCalledExactlyOnceWith(
      'former',
      'p1',
      renewal.revision,
    );
    expect(h.routeNativeElement?.textContent).toContain(
      'You accepted this price for the next period.',
    );
  });
  it('declines a changed price through the original stop operation and retains the paid period', async () => {
    reviewedSubscription();
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1',
    );
    await settle(h);
    click(h, 'Review next renewal');
    await settle(h);
    click(h, 'Decline and stop renewal');
    await settle(h);
    expect(api.stop).toHaveBeenCalledWith('former', 'p1', expect.any(String));
    expect(api.acceptRenewal).not.toHaveBeenCalled();
    expect(h.routeNativeElement?.textContent).toContain(
      'Renewal stopped. Your paid period continues.',
    );
  });
  it('asks for a new review after a changed or ambiguous acceptance and never silently confirms an expired offer', async () => {
    reviewedSubscription();
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1',
    );
    await settle(h);
    click(h, 'Review next renewal');
    await settle(h);
    api.acceptRenewal.mockRejectedValueOnce(
      new HttpErrorResponse({ status: 409 }),
    );
    click(h, 'Accept €216.00 for next period');
    await settle(h);
    expect(button(h, 'Accept €216.00 for next period')).toBeUndefined();
    expect(h.routeNativeElement?.textContent).toContain(
      'This renewal offer changed or expired',
    );
    api.reviewRenewal.mockResolvedValueOnce({
      ...renewal,
      periodStart: '2020-01-01T00:00:00Z',
    });
    click(h, 'Review next renewal');
    await settle(h);
    expect(button(h, 'Accept €216.00 for next period')).toBeUndefined();
    expect(api.acceptRenewal).toHaveBeenCalledTimes(1);
  });
  it('offers manual verification only for the affected renewal and clears it after a successful review', async () => {
    reviewedSubscription();
    api.subscriptions.mockResolvedValue({
      subscriptions: [record, { ...record, purchaseID: 'p2' }].map((row) => ({
        ...row,
        renewalDecision: 'awaiting_acceptance',
      })),
    });
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1',
    );
    await settle(h);
    const link =
      'a[href="mailto:support@askstage.tv?subject=Channel%20audience%20verification"]';
    for (const [status, code] of [
      [409, 'purchase_audience_unverified'],
      [503, 'purchase_audience_unavailable'],
    ] as const) {
      api.reviewRenewal.mockRejectedValueOnce(
        new HttpErrorResponse({ status, error: { error: { code } } }),
      );
      click(h, 'Review next renewal');
      await settle(h);
      expect(
        h.routeNativeElement?.querySelector('#plan-p1 ' + link)?.textContent,
      ).toContain('Request manual audience verification');
      expect(
        h.routeNativeElement?.querySelector('#plan-p2 ' + link),
      ).toBeNull();
      expect(button(h, 'Accept €216.00 for next period')).toBeUndefined();
      expect(api.acceptRenewal).not.toHaveBeenCalled();
    }
    click(h, 'Review next renewal');
    await settle(h);
    expect(h.routeNativeElement?.querySelector(link)).toBeNull();
    expect(button(h, 'Accept €216.00 for next period')).toBeDefined();
  });

  it('preserves manual verification guidance when a renewal is rechecked at acceptance', async () => {
    reviewedSubscription();
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1',
    );
    await settle(h);
    for (const [status, code] of [
      [409, 'purchase_audience_unverified'],
      [503, 'purchase_audience_unavailable'],
    ] as const) {
      click(h, 'Review next renewal');
      await settle(h);
      const failure = new HttpErrorResponse({
        status,
        error: { error: { code } },
      });
      api.acceptRenewal.mockRejectedValueOnce(failure);
      if (status === 503)
        api.reviewRenewal.mockRejectedValueOnce(new Error('readback lost'));
      click(h, 'Accept €216.00 for next period');
      await settle(h);
      expect(h.routeNativeElement?.textContent).toContain(
        'Request manual audience verification',
      );
      expect(h.routeNativeElement?.textContent).not.toContain(
        'Your renewal price was accepted.',
      );
      expect(button(h, 'Accept €216.00 for next period')).toBeUndefined();
    }
    expect(api.acceptRenewal).toHaveBeenCalledTimes(2);
    expect(api.reviewRenewal).toHaveBeenCalledTimes(3);
  });

  it.each([401, 403, 404])(
    'keeps the decision unconfirmed and conceals audience guidance when readback returns %i',
    async (status) => {
      reviewedSubscription();
      const h = await RouterTestingHarness.create(
        '/purchases?space=former&billing=1',
      );
      await settle(h);
      click(h, 'Review next renewal');
      await settle(h);
      api.acceptRenewal.mockRejectedValueOnce(
        status === 401
          ? new Error('Acceptance response lost')
          : new HttpErrorResponse({
              status: 503,
              error: { error: { code: 'purchase_audience_unavailable' } },
            }),
      );
      api.reviewRenewal.mockRejectedValueOnce(
        new HttpErrorResponse({ status }),
      );
      click(h, 'Accept €216.00 for next period');
      await settle(h);
      expect(api.acceptRenewal).toHaveBeenCalledTimes(1);
      expect(h.routeNativeElement?.textContent).toContain(
        'The renewal decision could not be confirmed. Your account cannot read it right now.',
      );
      expect(h.routeNativeElement?.textContent).not.toContain(
        'Request manual audience verification',
      );
    },
  );

  it('explains when the current verified offer still needs consent after a failed acceptance', async () => {
    reviewedSubscription();
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1',
    );
    await settle(h);
    click(h, 'Review next renewal');
    await settle(h);
    api.acceptRenewal.mockRejectedValueOnce(
      new HttpErrorResponse({
        status: 503,
        error: { error: { code: 'purchase_audience_unavailable' } },
      }),
    );
    click(h, 'Accept €216.00 for next period');
    await settle(h);
    expect(h.routeNativeElement?.textContent).toContain(
      'The current renewal price still needs your acceptance.',
    );
    expect(h.routeNativeElement?.textContent).not.toContain(
      'Request manual audience verification',
    );
    expect(button(h, 'Accept €216.00 for next period')).toBeDefined();
    expect(api.acceptRenewal).toHaveBeenCalledTimes(1);
  });

  it('reconciles a lost acceptance without posting it again and moves focus to the paid plan', async () => {
    reviewedSubscription();
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1#plan-p1',
    );
    await settle(h);
    expect(document.activeElement?.id).toBe('plan-p1');
    click(h, 'Review next renewal');
    await settle(h);
    api.acceptRenewal.mockRejectedValueOnce(new Error('response lost'));
    api.reviewRenewal.mockResolvedValueOnce({
      ...renewal,
      decision: 'accepted',
    });
    click(h, 'Accept €216.00 for next period');
    await settle(h);
    expect(api.acceptRenewal).toHaveBeenCalledTimes(1);
    expect(api.reviewRenewal).toHaveBeenCalledTimes(2);
    expect(h.routeNativeElement?.textContent).toContain(
      'You accepted this price',
    );
  });
  it('drops an otherwise identical quote when its reviewed period starts', async () => {
    reviewedSubscription();
    const h = await RouterTestingHarness.create(
      '/purchases?space=former&billing=1',
    );
    await settle(h);
    click(h, 'Review next renewal');
    await settle(h);
    vi.mocked(Date.now).mockReturnValue(Date.parse(renewal.periodStart));
    click(h, 'Accept €216.00 for next period');
    await settle(h);
    expect(api.acceptRenewal).not.toHaveBeenCalled();
    expect(button(h, 'Accept €216.00 for next period')).toBeUndefined();
    expect(button(h, 'Refresh billing status')).toBeDefined();
  });
  it('explains a missing deep-linked purchase and a still-unconfirmed prior period without showing an approval button', async () => {
    api.subscriptions.mockResolvedValue({
      subscriptions: [{ ...record, renewalDecision: 'payment_unconfirmed' }],
    });
    const h = await RouterTestingHarness.create(
      '/purchases?space=formerly&billing=1#plan-absent',
    );
    await settle(h);
    expect(h.routeNativeElement?.textContent).toContain(
      'unavailable to your billing account',
    );
    expect(h.routeNativeElement?.textContent).toContain('still unconfirmed');
    expect(button(h, 'Review next renewal')).toBeUndefined();
  });
  it('distinguishes an expired unanswered offer from a positively stopped plan', async () => {
    api.subscriptions.mockResolvedValue({
      subscriptions: [
        {
          ...record,
          purchaseID: 'expired',
          renewing: false,
          renewalDecision: 'awaiting_acceptance',
        },
        {
          ...record,
          purchaseID: 'stopped',
          renewing: false,
          renewalDecision: 'stopped',
        },
      ],
    });
    const h = await RouterTestingHarness.create(
      '/purchases?space=formerly&billing=1',
    );
    await settle(h);
    expect(
      h.routeNativeElement?.querySelector('#plan-expired')?.textContent,
    ).toContain('This paid period ended.');
    expect(
      h.routeNativeElement?.querySelector('#plan-expired')?.textContent,
    ).not.toContain('Renewal stopped');
    expect(
      h.routeNativeElement?.querySelector('#plan-stopped')?.textContent,
    ).toContain('Renewal stopped');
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
    expect(h.routeNativeElement?.textContent).not.toContain('Monthly host');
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
  it.each([
    ['open refund or hold', { restricted: true }],
    ['open dispute', { restricted: true, disputeOpen: true }],
  ])(
    'shows frozen rights as an informational status for %s, not as an error',
    async (_label, flags) => {
      record = { ...bought, available: 1, ...flags };
      const h = await RouterTestingHarness.create('/purchases?space=a');
      await settle(h);
      const root = h.routeNativeElement as HTMLElement;
      expect(button(h, 'Get refund (up to €39)')).toBeUndefined();
      expect(root.textContent).toContain('0 shows available');
      expect(root.querySelector('[role=alert]')).toBeNull();
      expect(root.querySelectorAll('ion-card ion-card')).toHaveLength(0);
      expect(
        root
          .querySelector('[data-test="purchase-card"] > ion-item-divider')
          ?.getAttribute('color'),
      ).toBe('light');
      const badge = root.querySelector('[data-test="purchase-status"]');
      expect(badge?.textContent?.trim()).toBe('Frozen');
      expect(badge?.getAttribute('color')).toBe('warning');
      const status = root.querySelector('[data-test="rights-status"]');
      expect(status?.getAttribute('role')).toBe('status');
      expect(status?.textContent?.replace(/\s+/g, ' ')).toContain(
        'Frozen while a refund or dispute is open.',
      );
      expect(api.quote).not.toHaveBeenCalled();
    },
  );
  it('shows dispute-lost purchases as permanently frozen without a fatal error and restores actions once unfrozen', async () => {
    record = {
      ...bought,
      available: 2,
      delivered: 1,
      restricted: true,
      disputeLost: true,
    };
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    const root = h.routeNativeElement as HTMLElement;
    expect(button(h, 'Get refund (up to €39)')).toBeUndefined();
    expect(root.textContent).toContain('0 shows available');
    expect(root.querySelector('[role=alert]')).toBeNull();
    const badge = root.querySelector('[data-test="purchase-status"]');
    expect(badge?.textContent?.trim()).toBe('Dispute lost');
    expect(badge?.getAttribute('color')).toBe('medium');
    const status = root.querySelector('[data-test="rights-status"]');
    expect(status?.getAttribute('role')).toBe('status');
    expect(status?.textContent?.replace(/\s+/g, ' ')).toContain(
      'payment dispute was lost',
    );
    expect(status?.textContent?.replace(/\s+/g, ' ')).toContain(
      'already delivered are unaffected',
    );
    // Unfreezing (e.g., refund failed / dispute won) restores shows and K5b return.
    record = {
      ...bought,
      available: 2,
      delivered: 1,
      restricted: false,
      disputeOpen: false,
      disputeLost: false,
    };
    click(h, 'Refresh purchases');
    await settle(h);
    expect(root.querySelector('[data-test="rights-status"]')).toBeNull();
    expect(root.textContent).toContain('2 shows');
    expect(button(h, 'Get refund (up to €39)')).toBeDefined();
  });
  it('blocks returns with reservations and hides a delayed quote after sign-out', async () => {
    record = { ...record, reserved: 1 };
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    expect(button(h, 'Get refund (up to €39)')).toBeUndefined();
    const bookingHelp =
      'a[href="mailto:support@askstage.tv?subject=Reserved%20show"]';
    expect(
      h.routeNativeElement?.querySelector(bookingHelp)?.textContent,
    ).toContain('Get help with a reserved show');
    expect(h.routeNativeElement?.textContent?.replace(/\s+/g, ' ')).toContain(
      'we check how much of it aired',
    );
    expect(api.quote).not.toHaveBeenCalled();
    record = { ...record, reserved: 0 };
    click(h, 'Refresh purchases');
    await settle(h);
    expect(h.routeNativeElement?.querySelector(bookingHelp)).toBeNull();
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
    expect(button(h, 'Confirm return to balance')).toBeUndefined();
    expect(api.confirm).not.toHaveBeenCalled();
  });
  async function enterChannel(h: RouterTestingHarness, handle = '@creator') {
    const input = h.routeNativeElement?.querySelector<HTMLInputElement>(
      'qnastage-verified-plan-checkout input',
    );
    if (!input) throw Error('Missing channel');
    input.value = handle;
    input.dispatchEvent(new Event('input'));
    await settle(h);
  }
  async function reviewPrice(h: RouterTestingHarness) {
    click(h, 'Verify audience and price');
    await vi.waitFor(async () => {
      await settle(h);
      expect(
        h.routeNativeElement?.querySelector(
          'qnastage-verified-plan-checkout [role=status]',
        ),
      ).toBeNull();
    });
  }
  it('keeps Solo and Studio quotes, attempts and paid shows separate on the same channel', async () => {
    TestBed.overrideProvider(QNASTAGE_CHECKOUT_PLANS_ANSWER, {
      useValue: async () => ({ open: ['solo-pack5', 'studio-pack5'] }),
    });
    record = {
      ...bought,
      plan: 'solo-pack5',
      tier: '',
      available: 2,
      renewing: false,
    };
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&offer=solo-v1&plan=pack5&currency=EUR',
    );
    await settle(h);
    expect(
      h.routeNativeElement?.querySelector('[data-test="purchase-card"]')
        ?.textContent,
    ).toContain('Solo Creator');
    expect(h.routeNativeElement?.textContent).toContain('2 shows');
    for (const [family, amount] of [
      ['solo', 5700],
      ['studio', 9025],
    ] as const) {
      if (family === 'studio') {
        await h.navigateByUrl('/purchases?space=a&offer=studio-v1&plan=pack5');
        await settle(h);
      }
      const key = `${family}-pack5` as const;
      const attempt = api.quoteCheckout.mock.calls.length;
      await enterChannel(h);
      api.quoteCheckout.mockImplementationOnce(
        async (_space, channel, plan) => ({
          ...channel,
          plan,
          currency: 'EUR',
          tier: '',
          subscribers: 123,
          amountMinor: amount,
          revision: family,
        }),
      );
      await reviewPrice(h);
      expect(api.quoteCheckout.mock.calls[attempt]?.[2]).toBe(key);
      const request = api.quoteCheckout.mock.calls[attempt]?.[3];
      expect(h.routeNativeElement?.textContent).not.toContain('Pricing band');
      expect(h.routeNativeElement?.textContent).not.toContain(
        'previous checkout',
      );
      api.checkout.mockRejectedValueOnce(new Error('network'));
      tickWithdrawal(h);
      click(h, 'Continue to payment');
      await vi.waitFor(() =>
        expect(api.checkout.mock.calls[attempt]?.slice(1, 5)).toEqual([
          request,
          { platform: 'youtube', handle: '@creator' },
          key,
          family,
        ]),
      );
      await settle(h);
    }
    await h.navigateByUrl('/purchases?space=a&offer=solo-v1&plan=pack5');
    await settle(h);
    await enterChannel(h);
    await reviewPrice(h);
    expect(api.quoteCheckout).toHaveBeenCalledTimes(2);
    expect(h.routeNativeElement?.textContent).toContain('previous checkout');
  });

  it.each([
    { plan: 'pack5', tier: '0', amountMinor: 7500 },
    { plan: 'studio-pack5', tier: '', amountMinor: 9025 },
    { plan: 'solo-pack5', tier: '', amountMinor: 7500 },
    { plan: 'solo-pack5', tier: '0', amountMinor: 5700 },
  ] as const)('rejects a mismatched public offer %j', async (wrong) => {
    TestBed.overrideProvider(QNASTAGE_CHECKOUT_PLANS_ANSWER, {
      useValue: async () => ({ open: ['solo-pack5'] }),
    });
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&offer=solo-v1&plan=pack5',
    );
    await settle(h);
    await enterChannel(h);
    api.quoteCheckout.mockResolvedValueOnce({
      ...wrong,
      platform: 'youtube',
      handle: '@creator',
      currency: 'EUR',
      subscribers: 123,
      revision: 'r',
    });
    await reviewPrice(h);
    expect(button(h, 'Continue to payment')).toBeUndefined();
    expect(api.checkout).not.toHaveBeenCalled();
  });

  it.each([
    'offer=solo-v1',
    'offer=solo-v1&tier=0',
    'offer=unknown&tier=0',
    'offer=studio-v1&currency=USD',
    'offer=studio-v1&currency=EUR&currency=USD',
  ])('never falls back to a legacy plan for %s', async (query) => {
    TestBed.overrideProvider(QNASTAGE_CHECKOUT_PLANS_ANSWER, {
      useValue: async () => ({ open: ['pack5', 'studio-pack5'] }),
    });
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&plan=pack5&' + query,
    );
    await settle(h);
    expect(
      h.routeNativeElement?.querySelector('qnastage-verified-plan-checkout'),
    ).toBeNull();
  });

  it('will not substitute a regular-price quote for a private offer', async () => {
    const offerID = '9a557ce7-641a-446e-9968-f9d593a75853';
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=pack5&packOffer=' + offerID,
    );
    await settle(h);
    await enterChannel(h);
    await reviewPrice(h);
    expect(api.quoteCheckout).toHaveBeenCalledWith(
      'a',
      { platform: 'youtube', handle: '@creator' },
      'pack5',
      expect.any(String),
      [],
      offerID,
    );
    expect(button(h, 'Continue to payment')).toBeUndefined();
    expect(api.checkout).not.toHaveBeenCalled();
  });

  it('reviews a private €1 quote and confirms its original checkout request', async () => {
    const offerID = '9a557ce7-641a-446e-9968-f9d593a75853';
    const requestID = '8a557ce7-641a-446e-9968-f9d593a75853';
    api.quoteCheckout.mockResolvedValueOnce({
      platform: 'youtube',
      handle: '@verified-channel',
      subscribers: 1010,
      tier: '1',
      amountMinor: 12500,
      currency: 'EUR',
      plan: 'pack5',
      revision: 'private-token',
      privatePackOffer: { id: offerID, plan: 'pack5', paidMinor: 100 },
      requestID,
    });
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=pack5&packOffer=' + offerID,
    );
    await settle(h);
    await enterChannel(h);
    await reviewPrice(h);
    expect(h.routeNativeElement?.textContent).toContain('€1.00');
    expect(h.routeNativeElement?.textContent).not.toContain('€125.00');

    tickWithdrawal(h);
    click(h, 'Continue to payment');
    await vi.waitFor(() =>
      expect(api.checkout).toHaveBeenCalledWith(
        'a',
        requestID,
        { platform: 'youtube', handle: '@creator' },
        'pack5',
        'private-token',
        expect.objectContaining({ accepted: true }),
      ),
    );
  });

  it('prices the selected channel at purchase for a first-time creator and ignores the public tier', async () => {
    api.list.mockResolvedValue({ purchases: [] });
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=pack5',
    );
    await settle(h);
    expect(api.quoteCheckout).not.toHaveBeenCalled();
    expect(button(h, 'Continue to payment')).toBeUndefined();
    await enterChannel(h);
    await reviewPrice(h);
    expect(planningShows).not.toHaveBeenCalled();
    expect(api.quoteCheckout).toHaveBeenCalledWith(
      'a',
      { platform: 'youtube', handle: '@creator' },
      'pack5',
      expect.any(String),
      [],
    );
    const visible = h.routeNativeElement?.textContent;
    for (const evidence of ['@verified-channel', '1,010', '1,000+', '€125.00'])
      expect(visible).toContain(evidence);
    expect(visible).not.toContain('€75.00');
    expect(api.checkout).not.toHaveBeenCalled();
    expect(
      h.routeNativeElement?.querySelector(
        'a[href="/payment-and-refund-policy/"]',
      ),
    ).toBeTruthy();
    // EU withdrawal-right line: required, unticked, and blocks payment.
    const box = withdrawalBox(h);
    expect(box?.checked).toBe(false);
    expect(box?.textContent).toContain(
      'I understand I lose my right to withdraw once all my shows are delivered.',
    );
    expect(box?.parentElement?.querySelector('a[href="/terms/"]')).toBeTruthy();
    expect(button(h, 'Continue to payment')?.disabled).toBe(true);
    click(h, 'Continue to payment');
    await settle(h);
    expect(api.checkout).not.toHaveBeenCalled();
    tickWithdrawal(h);
    expect(button(h, 'Continue to payment')?.disabled).toBe(false);
    tickWithdrawal(h, false);
    expect(button(h, 'Continue to payment')?.disabled).toBe(true);
    // A tick never survives a new review: editing the channel discards it.
    tickWithdrawal(h);
    await enterChannel(h, '@creator ');
    expect(withdrawalBox(h)).toBeFalsy();
    await enterChannel(h);
    await reviewPrice(h);
    expect(withdrawalBox(h)?.checked).toBe(false);
    expect(button(h, 'Continue to payment')?.disabled).toBe(true);
    tickWithdrawal(h);
    click(h, 'Continue to payment');
    await vi.waitFor(() => expect(api.checkout).toHaveBeenCalledTimes(1));
    await settle(h);
    expect(api.checkout).toHaveBeenCalledWith(
      'a',
      expect.any(String),
      { platform: 'youtube', handle: '@creator' },
      'pack5',
      'receipt-1',
      { accepted: true, version: WITHDRAWAL_CONSENT_VERSION },
    );
    expect(h.routeNativeElement?.querySelector('[role=alert]')).toBeTruthy();
  });
  it('sends a held discount for a pack and shows list, discount and what is paid', async () => {
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({ code: 'ASK7QX2P', at: '2026-11-20T10:00:00.000Z' }),
    );
    try {
      api.list.mockResolvedValue({ purchases: [] });
      api.quoteCheckout.mockImplementationOnce(async (_s, channel, plan) => ({
        ...channel,
        handle: '@verified-channel',
        subscribers: 1010,
        tier: '1',
        amountMinor: 12500,
        currency: 'EUR',
        plan,
        revision: 'receipt-1',
        discount: {
          kind: 'code',
          codeID: 'ASK7QX2P',
          listCents: 12500,
          discountCents: 1000,
          paidCents: 11500,
        },
      }));
      const h = await RouterTestingHarness.create(
        '/purchases?space=a&tier=0&plan=pack5',
      );
      await settle(h);
      await enterChannel(h);
      await reviewPrice(h);
      expect(api.quoteCheckout).toHaveBeenCalledWith(
        'a',
        { platform: 'youtube', handle: '@creator' },
        'pack5',
        expect.any(String),
        ['ASK7QX2P'],
      );
      const root = h.routeNativeElement as HTMLElement;
      expect(
        root.querySelector('[data-test="pack-list-price"]')?.textContent,
      ).toContain('€125.00');
      expect(
        root.querySelector('[data-test="pack-discount"]')?.textContent,
      ).toContain('€10.00');
      expect(root.textContent).toContain('€115.00');
    } finally {
      localStorage.removeItem(DISCOUNT_LINKS_KEY);
    }
  });
  it('says why a held discount does not apply to a pack', async () => {
    api.list.mockResolvedValue({ purchases: [] });
    api.quoteCheckout.mockImplementationOnce(async (_s, channel, plan) => ({
      ...channel,
      handle: '@verified-channel',
      subscribers: 1010,
      tier: '1',
      amountMinor: 12500,
      currency: 'EUR',
      plan,
      revision: 'receipt-1',
      discount: {
        listCents: 12500,
        discountCents: 0,
        paidCents: 12500,
        reason: 'link_channel',
      },
    }));
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=pack5',
    );
    await settle(h);
    await enterChannel(h);
    await reviewPrice(h);
    const root = h.routeNativeElement as HTMLElement;
    expect(
      root.querySelector('[data-test="pack-no-discount"]')?.textContent,
    ).toContain('Link your channel to use this discount');
    expect(root.querySelector('[data-test="pack-list-price"]')).toBeNull();
  });
  it('forgets a held discount the quote proved this account can never use', async () => {
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({ code: 'ASK7QX2P', codeAt: '2026-11-20T10:00:00.000Z' }),
    );
    try {
      api.list.mockResolvedValue({ purchases: [] });
      api.quoteCheckout.mockImplementationOnce(async (_s, channel, plan) => ({
        ...channel,
        handle: '@verified-channel',
        subscribers: 1010,
        tier: '1',
        amountMinor: 12500,
        currency: 'EUR',
        plan,
        revision: 'receipt-1',
        discount: {
          listCents: 12500,
          discountCents: 0,
          paidCents: 12500,
          reason: 'already_purchased',
        },
      }));
      const h = await RouterTestingHarness.create(
        '/purchases?space=a&tier=0&plan=pack10',
      );
      await settle(h);
      await enterChannel(h);
      await reviewPrice(h);
      expect(api.quoteCheckout).toHaveBeenCalledWith(
        'a',
        { platform: 'youtube', handle: '@creator' },
        'pack10',
        expect.any(String),
        ['ASK7QX2P'],
      );
      const root = h.routeNativeElement as HTMLElement;
      expect(
        root.querySelector('[data-test="pack-no-discount"]')?.textContent,
      ).toContain('Discounts apply to a first purchase only.');
      expect(localStorage.getItem(DISCOUNT_LINKS_KEY)).toBeNull();
    } finally {
      localStorage.removeItem(DISCOUNT_LINKS_KEY);
    }
  });
  it('checks only the saved original for the signed buyer after admissions close', async () => {
    TestBed.overrideProvider(QNASTAGE_OPEN_CHECKOUT_PLANS, { useValue: [] });
    api.list.mockResolvedValue({
      purchases: [record],
      checkoutObservation: true,
    });
    const channel = { platform: 'youtube', handle: '@creator' };
    const fingerprint = JSON.stringify([
      'u1',
      'a',
      'pack5',
      channel.platform,
      channel.handle,
    ]);
    const digest = new Uint8Array(
      await crypto.subtle.digest(
        'SHA-256',
        new TextEncoder().encode(fingerprint),
      ),
    );
    const key =
      'qnastage.plan-checkout.' +
      Array.from(digest, (b) => b.toString(16).padStart(2, '0')).join('');
    const original = JSON.stringify({
      id: 'old-1',
      quote: {
        ...channel,
        handle: '@verified',
        subscribers: 999,
        tier: '0',
        amountMinor: 7500,
        currency: 'EUR',
        plan: 'pack5',
        revision: 'frozen-token',
      },
    });
    sessionStorage.setItem(key, original);
    const h = await RouterTestingHarness.create('/purchases?space=a');
    await settle(h);
    const select = h.routeNativeElement?.querySelector<HTMLSelectElement>(
      'label select:has(option[value="pack5"])',
    );
    if (!select) throw new Error('Missing original plan selection');
    select.value = 'pack5';
    select.dispatchEvent(new Event('change'));
    await settle(h);
    await enterChannel(h);
    click(h, 'Check original checkout');
    await vi.waitFor(async () => {
      await settle(h);
      expect(h.routeNativeElement?.textContent).toContain(
        'The original checkout is still open.',
      );
    });
    expect(api.observeCheckout).toHaveBeenCalledWith(
      'a',
      'old-1',
      channel,
      'pack5',
      'frozen-token',
    );
    expect(button(h, 'Continue to payment')).toBeUndefined();
    expect(api.quoteCheckout).not.toHaveBeenCalled();
    expect(api.checkout).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(key)).toBe(original);
    user.next('different');
    await settle(h);
    await enterChannel(h);
    click(h, 'Check original checkout');
    await vi.waitFor(async () => {
      await settle(h);
      expect(h.routeNativeElement?.textContent).toContain(
        'No earlier checkout',
      );
    });
    expect(api.observeCheckout).toHaveBeenCalledTimes(1);
  });
  it('uses a selected draft as an editable locator and always gets fresh verification', async () => {
    planningShows.mockResolvedValue([
      {
        ...draft('a', 'current'),
        channel: { platform: 'twitch', handle: '@original' },
      },
      {
        ...draft('b', 'foreign'),
        channel: { platform: 'youtube', handle: '@foreign' },
      },
      {
        ...draft('a', 'text'),
        level: { kind: 'text' },
        channel: { platform: 'youtube', handle: '@text' },
      },
    ]);
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=pack10',
    );
    await settle(h);
    click(h, 'Use a channel from a draft');
    await settle(h);
    const select = h.routeNativeElement?.querySelector<HTMLSelectElement>(
      'qnastage-verified-plan-checkout select',
    );
    if (!select) throw Error('Missing draft selector');
    expect(Array.from(select.options).map((o) => o.value)).toEqual([
      '',
      'current',
    ]);
    select.value = 'current';
    select.dispatchEvent(new Event('change'));
    await settle(h);
    expect(api.quoteCheckout).not.toHaveBeenCalled();
    expect(button(h, 'Continue to payment')).toBeUndefined();
    await reviewPrice(h);
    expect(api.quoteCheckout).toHaveBeenCalledWith(
      'a',
      { platform: 'twitch', handle: '@original' },
      'pack10',
      expect.any(String),
      [],
    );
  });
  it('retains an ambiguous order until a definite expiry; then verifies again', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=pack5',
    );
    await settle(h);
    await enterChannel(h);
    await reviewPrice(h);
    api.checkout.mockRejectedValueOnce(new Error('network'));
    tickWithdrawal(h);
    click(h, 'Continue to payment');
    await vi.waitFor(() => expect(api.checkout).toHaveBeenCalledTimes(1));
    await settle(h);
    await h.navigateByUrl('/purchases?space=b');
    await settle(h);
    await h.navigateByUrl('/purchases?space=a&tier=0&plan=pack5');
    await settle(h);
    await enterChannel(h);
    api.quoteCheckout.mockImplementationOnce(async (_space, channel, plan) => ({
      ...channel,
      plan,
      revision: 'changed',
      amountMinor: 17500,
      currency: 'EUR',
      subscribers: 20000,
      tier: '2',
    }));
    await reviewPrice(h);
    expect(h.routeNativeElement?.textContent).toContain(
      'previous checkout may still be open',
    );
    expect(h.routeNativeElement?.textContent).toContain('€125.00');
    expect(api.quoteCheckout).toHaveBeenCalledTimes(1);
    api.checkout.mockRejectedValueOnce(
      new HttpErrorResponse({
        status: 409,
        error: { error: { code: 'checkout_expired_unpaid' } },
      }),
    );
    tickWithdrawal(h);
    click(h, 'Continue to payment');
    await vi.waitFor(() => expect(api.checkout).toHaveBeenCalledTimes(2));
    await settle(h);
    expect(api.checkout.mock.calls[0][1]).toBe(
      api.quoteCheckout.mock.calls[0][3],
    );
    expect(api.checkout.mock.calls[0][1]).toBe(api.checkout.mock.calls[1][1]);
    expect(button(h, 'Continue to payment')).toBeUndefined();
    expect(h.routeNativeElement?.textContent).toContain(
      'expired without payment',
    );
    await reviewPrice(h);
    tickWithdrawal(h);
    click(h, 'Continue to payment');
    await vi.waitFor(() => expect(api.checkout).toHaveBeenCalledTimes(3));
    expect(api.checkout.mock.calls[2][1]).not.toBe(
      api.checkout.mock.calls[0][1],
    );
  });
  it('requires a fresh review after a changed revision and clears it after editing the channel', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=weekly',
    );
    await settle(h);
    await enterChannel(h);
    await reviewPrice(h);
    api.checkout.mockRejectedValueOnce(
      new HttpErrorResponse({
        status: 409,
        error: { error: { code: 'purchase_quote_changed' } },
      }),
    );
    tickWithdrawal(h);
    click(h, 'Continue to payment');
    await vi.waitFor(() => expect(api.checkout).toHaveBeenCalledTimes(1));
    await settle(h);
    expect(button(h, 'Continue to payment')).toBeUndefined();
    expect(h.routeNativeElement?.textContent).toContain('price changed');
    await reviewPrice(h);
    await enterChannel(h, '@different');
    expect(button(h, 'Continue to payment')).toBeUndefined();
    expect(h.routeNativeElement?.textContent).not.toContain(
      '@verified-channel',
    );
  });
  it('offers manual verification for hidden counts, and keeps infrastructure failure retryable', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=0&plan=monthly',
    );
    await settle(h);
    await enterChannel(h);
    api.quoteCheckout.mockRejectedValueOnce(
      new HttpErrorResponse({
        status: 409,
        error: { error: { code: 'purchase_audience_unverified' } },
      }),
    );
    await reviewPrice(h);
    expect(
      h.routeNativeElement?.querySelector(
        'a[href^="mailto:support@askstage.tv"]',
      ),
    ).toBeTruthy();
    expect(button(h, 'Continue to payment')).toBeUndefined();
    api.quoteCheckout.mockRejectedValueOnce(
      new HttpErrorResponse({ status: 503 }),
    );
    await reviewPrice(h);
    expect(
      h.routeNativeElement?.querySelector(
        'a[href^="mailto:support@askstage.tv"]',
      ),
    ).toBeNull();
    expect(api.checkout).not.toHaveBeenCalled();
    api.quoteCheckout.mockRejectedValueOnce(
      new HttpErrorResponse({
        status: 503,
        error: { error: { code: 'purchase_audience_unavailable' } },
      }),
    );
    await reviewPrice(h);
    expect(
      h.routeNativeElement?.querySelector(
        'a[href^="mailto:support@askstage.tv"]',
      ),
    ).toBeTruthy();
    expect(button(h, 'Continue to payment')).toBeUndefined();
  });
  it('accepts a verified zero, rejects an absent count and discards a late cross-account quote', async () => {
    const h = await RouterTestingHarness.create(
      '/purchases?space=a&tier=5&plan=pack5',
    );
    await settle(h);
    await enterChannel(h);
    const base = await api.quoteCheckout(
      'a',
      { platform: 'youtube', handle: '@zero' },
      'pack5',
      'request',
    );
    api.quoteCheckout.mockResolvedValueOnce({
      ...base,
      tier: '0',
      amountMinor: 7500,
      subscribers: 0,
    });
    await reviewPrice(h);
    expect(h.routeNativeElement?.textContent).toContain(
      '0 subscribers or followers',
    );
    expect(h.routeNativeElement?.textContent).toContain('300 person-minutes');
    expect(h.routeNativeElement?.textContent).not.toContain(
      '1,800 person-minutes',
    );
    await enterChannel(h, '@missing');
    api.quoteCheckout.mockResolvedValueOnce({
      ...base,
      subscribers: undefined as unknown as number,
    });
    await reviewPrice(h);
    expect(button(h, 'Continue to payment')).toBeUndefined();
    let finish!: (q: typeof base) => void;
    api.quoteCheckout.mockImplementationOnce(
      () =>
        new Promise((r) => {
          finish = r;
        }),
    );
    click(h, 'Verify audience and price');
    await vi.waitFor(() => expect(finish).toBeTypeOf('function'));
    user.next(undefined);
    finish(base);
    await settle(h);
    expect(button(h, 'Continue to payment')).toBeUndefined();
    expect(h.routeNativeElement?.textContent).not.toContain(
      '@verified-channel',
    );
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

describe('signed-in purchase quote transport', () => {
  it('submits only the original locator and reviewed revision through the native API', async () => {
    const post = vi.fn(() => of({}));
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
    const api = TestBed.inject(PurchaseApi);
    const channel = { platform: 'youtube', handle: '@channel' };
    await api.quoteCheckout('team', channel, 'weekly', 'request');
    await api.checkout('team', 'request', channel, 'weekly', 'review-id', {
      accepted: true,
      version: WITHDRAWAL_CONSENT_VERSION,
    });
    expect(post.mock.calls).toEqual([
      [
        'qnastage/quote_purchase_checkout',
        { spaceID: 'team', channel, plan: 'weekly', requestID: 'request' },
      ],
      [
        'qnastage/purchase_checkout',
        {
          spaceID: 'team',
          channel,
          plan: 'weekly',
          revision: 'review-id',
          requestID: 'request',
          consent: {
            accepted: true,
            version: WITHDRAWAL_CONSENT_VERSION,
          },
        },
      ],
    ]);
    await api.quote('team', 'p1');
    await api.confirm('team', 'p1', 'req-return', 'rev-1');
    expect(post.mock.calls.slice(2)).toEqual([
      ['qnastage/quote_show_return', { spaceID: 'team', purchaseID: 'p1' }],
      [
        'qnastage/return_show_purchase',
        {
          spaceID: 'team',
          purchaseID: 'p1',
          requestID: 'req-return',
          revision: 'rev-1',
        },
      ],
    ]);
    expect('quoteCardReturn' in api).toBe(false);
    expect('confirmCardReturn' in api).toBe(false);
    TestBed.resetTestingModule();
  });
});
