import {
  QNASTAGE_CHECKOUT_PLANS_ANSWER,
  QNASTAGE_OPEN_CHECKOUT_PLANS,
} from './checkout-admission';
import { TestBed } from '@angular/core/testing';
import {
  NavigationEnd,
  Router,
  convertToParamMap,
  provideRouter,
} from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { filter, firstValueFrom } from 'rxjs';
import { qnastageRouterRoutes } from '../app-router';
import { checkoutSelection, resolveMemberHostingPrice } from './checkout-selection';

describe('AskStage checkout offer amounts', () => {
  const expected = [
    { pack5: 75, pack10: 110, pack1: 19, single: 19, weekly: 36, monthly: 96 },
    { pack5: 100, pack10: 160, pack1: 24, single: 24, weekly: 56, monthly: 144 },
    { pack5: 125, pack10: 210, pack1: 29, single: 29, weekly: 76, monthly: 192 },
    { pack5: 150, pack10: 260, pack1: 34, single: 34, weekly: 96, monthly: 240 },
    { pack5: 175, pack10: 310, pack1: 39, single: 39, weekly: 116, monthly: 288 },
    { pack5: 200, pack10: 360, pack1: 44, single: 44, weekly: 136, monthly: 336 },
  ];

  it.each(expected.map((amounts, tier) => [String(tier), amounts] as const))(
    'uses the approved totals for tier %s',
    (tier, amounts) => {
      for (const [plan, total] of Object.entries(amounts)) {
        const query = convertToParamMap({
          tier,
          plan,
          amount: '1',
          currency: 'USD',
        });
        expect(checkoutSelection(query)).toMatchObject({ tier, plan, total });
      }
    },
  );

  it.each([
    {},
    { plan: 'weekly' },
    { tier: '', plan: 'weekly' },
    { tier: '01', plan: 'weekly' },
    { tier: '0\n', plan: 'weekly' },
    { tier: '6', plan: 'weekly' },
    { tier: 'large', plan: 'weekly' },
    { tier: '3', plan: '' },
    { tier: '3', plan: 'pack' },
    { tier: '3', plan: 'pack4' },
    { tier: '3', plan: 'Weekly' },
    { tier: ['0', '1'], plan: 'single' },
    { tier: '0', plan: ['single', 'single'] },
  ])('rejects an invalid or ambiguous selection %j', (query) => {
    expect(checkoutSelection(convertToParamMap(query))).toBeUndefined();
  });
});

describe('public AskStage checkout route', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({
      providers: [
        provideRouter(qnastageRouterRoutes),
        {
          provide: QNASTAGE_CHECKOUT_PLANS_ANSWER,
          useValue: () => Promise.resolve({ open: [] }),
        },
      ],
    }),
  );
  afterEach(() => TestBed.resetTestingModule());

  it('keeps a closed bookmarked offer public, with its price and separate management link', async () => {
    const harness = await RouterTestingHarness.create(
      '/purchases?tier=0&plan=pack5',
    );
    expect(TestBed.inject(Router).url).toBe('/checkout?tier=0&plan=pack5');
    expect(harness.routeNativeElement?.textContent).toContain(
      'Paid checkout has not opened for this plan.',
    );
    expect(
      harness.routeNativeElement?.querySelector('.total')?.textContent,
    ).toContain('€75');
    expect(
      harness.routeNativeElement?.querySelector('a[href="/purchases"]')
        ?.textContent,
    ).toContain('Manage existing purchases');
    expect(
      harness.routeNativeElement?.querySelector('a[href^="/purchases?"]'),
    ).toBeNull();
  });

  it('loads the real root route and changes plans using the URL', async () => {
    TestBed.overrideProvider(QNASTAGE_OPEN_CHECKOUT_PLANS, {
      useValue: ['single'],
    });
    const harness = await RouterTestingHarness.create(
      '/checkout?tier=1&plan=single&price=1',
    );
    const router = TestBed.inject(Router);
    const page = harness.routeNativeElement;
    expect(page?.querySelector('ion-select')?.textContent).toContain(
      '1,000+ subscribers or followers',
    );
    expect(page?.querySelector('.total')?.textContent).toContain('€24');
    expect(page?.querySelector('.total')?.textContent).toContain(
      'one-time payment',
    );
    expect(
      page?.querySelector('a[href*=purchases]')?.getAttribute('href'),
    ).toBe('/purchases?tier=1&plan=single');
    expect(page?.querySelector('a.brand-link')?.getAttribute('href')).toBe('/');
    expect(page?.querySelector('main a')?.getAttribute('href')).toBe(
      '/pricing/',
    );
    expect(page?.querySelector('[type=submit]')).toBeNull();
    const plans = page?.querySelector('ion-radio-group');
    // Ionic uses the first divider label as the group's accessible name.
    const heading = plans
      ?.querySelector('ion-item-divider')
      ?.querySelector('ion-label > h2');
    expect(heading?.textContent).toBe('Choose your plan');

    for (const [plan, amount, cadence] of [
      ['pack5', '€100', 'one-time payment'],
      ['pack10', '€160', 'one-time payment'],
      ['pack1', '€24', 'one-time payment'],
      ['weekly', '€56', 'billed every 4 weeks'],
      ['monthly', '€144', 'billed once a year'],
    ]) {
      const navigated = firstValueFrom(
        router.events.pipe(filter((event) => event instanceof NavigationEnd)),
      );
      plans?.dispatchEvent(
        new CustomEvent('ionChange', { detail: { value: plan } }),
      );
      await navigated;
      harness.detectChanges();
      expect(router.url).toBe(`/checkout?tier=1&plan=${plan}`);
      const selected = page?.querySelectorAll('.plan-row--selected ion-radio');
      expect(selected).toHaveLength(1);
      expect(selected?.[0].getAttribute('value')).toBe(plan);
      expect(page?.querySelector('.total')?.textContent).toContain(amount);
      expect(page?.querySelector('.total')?.textContent).toContain(cadence);
    }
  });

  it.each([
    ['0', ['€19', '€15', '€11', '€9', '€8']],
    ['1', ['€24', '€20', '€16', '€14', '€12']],
    ['2', ['€29', '€25', '€21', '€19', '€16']],
    ['3', ['€34', '€30', '€26', '€24', '€20']],
    ['4', ['€39', '€35', '€31', '€29', '€24']],
    ['5', ['€44', '€40', '€36', '€34', '€28']],
  ] as const)(
    'shows the price per show in every option for tier %s',
    async (tier, amounts) => {
      const harness = await RouterTestingHarness.create(
        `/checkout?tier=${tier}&plan=pack5`,
      );
      const allowances = ['300', '600', '900', '1,200', '1,500', '1,800'];
      expect(
        harness.routeNativeElement?.querySelector('.room-time-note')
          ?.textContent,
      ).toContain(allowances[Number(tier)] + ' person-minutes');
      const rows = harness.routeNativeElement?.querySelectorAll(
        'ion-radio .per-show',
      );
      expect(Array.from(rows ?? [], (row) => row.textContent?.trim())).toEqual(
        amounts.map((amount) => `${amount} per show`),
      );
    },
  );

  it('changes audience size from dropdown when a tier is selected', async () => {
    const harness = await RouterTestingHarness.create(
      '/checkout?tier=0&plan=pack5',
    );
    const router = TestBed.inject(Router);
    const select = harness.routeNativeElement?.querySelector('ion-select');
    expect(select?.querySelectorAll('ion-select-option')).toHaveLength(6);
    const navigated = firstValueFrom(
      router.events.pipe(filter((event) => event instanceof NavigationEnd)),
    );
    select?.dispatchEvent(
      new CustomEvent('ionChange', { detail: { value: '1' } }),
    );
    await navigated;
    harness.detectChanges();
    expect(router.url).toBe('/checkout?tier=1&plan=pack5');
    expect(
      harness.routeNativeElement?.querySelector('.total strong')?.textContent,
    ).toBe('€100');
  });

  it('shows audience size radio list with from-prices when no tier is set', async () => {
    const harness = await RouterTestingHarness.create('/checkout');
    const router = TestBed.inject(Router);
    const page = harness.routeNativeElement;
    expect(page?.querySelector('[role=alert]')).toBeNull();
    expect(page?.querySelector('ion-select')).toBeNull();
    expect(page?.querySelector('.total')).toBeNull();
    const rows = page?.querySelectorAll('ion-radio .per-show');
    expect(Array.from(rows ?? [], (row) => row.textContent?.trim())).toEqual([
      'from €8/show',
      'from €12/show',
      'from €16/show',
      'from €20/show',
      'from €24/show',
      'from €28/show',
    ]);
    const navigated = firstValueFrom(
      router.events.pipe(filter((event) => event instanceof NavigationEnd)),
    );
    page
      ?.querySelector('ion-radio-group')
      ?.dispatchEvent(new CustomEvent('ionChange', { detail: { value: '1' } }));
    await navigated;
    harness.detectChanges();
    expect(router.url).toBe('/checkout?tier=1&plan=single');
    expect(page?.querySelector('ion-select')).not.toBeNull();
    expect(page?.querySelector('.total strong')?.textContent).toBe('€24');
  });

  it.each([
    ['0', 'pack5', 'return them for €18'],
    ['0', 'pack10', 'return them for €15'],
    ['1', 'pack5', 'return them for €28'],
    ['5', 'pack10', 'return them for €140'],
    ['0', 'weekly', 'each week'],
    ['0', 'monthly', 'each month'],
  ])(
    'shows the return or renewal terms for tier %s %s',
    async (tier, plan, expected) => {
      const harness = await RouterTestingHarness.create(
        `/checkout?tier=${tier}&plan=${plan}`,
      );
      const terms = harness.routeNativeElement?.querySelector(
        'section[aria-labelledby="return-terms"], section[aria-labelledby="renewal-terms"]',
      );
      expect(terms?.textContent?.replace(/\s+/g, ' ')).toContain(expected);
    },
  );

  it('retains the original show when single-show admissions are open', async () => {
    TestBed.overrideProvider(QNASTAGE_OPEN_CHECKOUT_PLANS, {
      useValue: ['single'],
    });
    const h = await RouterTestingHarness.create(
      '/checkout?tier=2&plan=single&space=demo-studio&show=sh_demo0000000000000001',
    );
    const link = h.routeNativeElement?.querySelector('a[href^="/purchases?"]');
    expect(link?.textContent?.trim()).toBe('Continue with this show');
    expect(link?.getAttribute('href')).toBe(
      '/purchases?tier=2&plan=single&space=demo-studio&show=sh_demo0000000000000001',
    );
  });

  it('passes the selected team, tier and plan into authenticated purchase management', async () => {
    TestBed.overrideProvider(QNASTAGE_OPEN_CHECKOUT_PLANS, {
      useValue: ['pack10'],
    });
    const harness = await RouterTestingHarness.create(
      '/checkout?tier=2&plan=pack10&space=teamA',
    );
    const link = harness.routeNativeElement?.querySelector(
      'a[href^="/purchases"]',
    );
    expect(link?.textContent?.trim()).toBe('Continue to checkout — €210');
    expect(link?.getAttribute('href')).toBe(
      '/purchases?tier=2&plan=pack10&space=teamA',
    );
  });

  it('redirects a prefixed link to canonical checkout and keeps the selection', async () => {
    const harness = await RouterTestingHarness.create(
      '/app/checkout?tier=5&plan=monthly#review',
    );
    expect(TestBed.inject(Router).url).toBe(
      '/checkout?tier=5&plan=monthly#review',
    );
    expect(
      harness.routeNativeElement?.querySelector('.total')?.textContent,
    ).toContain('€336');
  });

  it.each(['/checkout', '/app/checkout'])(
    'defaults an omitted plan to Single at %s',
    async (path) => {
      const harness = await RouterTestingHarness.create(`${path}?tier=0`);
      expect(TestBed.inject(Router).url).toBe('/checkout?tier=0');
      const total = harness.routeNativeElement?.querySelector('.total');
      expect(total?.textContent).toContain('€19');
      expect(total?.textContent).toContain('one-time payment');
    },
  );

  it.each([
    '/checkout?tier=0&plan=single&plan=weekly',
    '/app/checkout?tier=0&tier=0&plan=single',
    '/checkout?tier=6&plan=single',
    '/checkout?tier=0&plan=',
    '/app/checkout?tier=0&plan=pack',
  ])('shows a recoverable error for %s', async (url) => {
    const harness = await RouterTestingHarness.create(url);
    const page = harness.routeNativeElement;
    expect(page?.querySelector('[role=alert]')?.textContent).toContain(
      'invalid audience level or plan',
    );
    expect(page?.querySelector('main a')?.getAttribute('href')).toBe(
      '/pricing/',
    );
    expect(page?.querySelector('.total')).toBeNull();
    expect(page?.querySelectorAll('ion-radio')).toHaveLength(6);
  });

  it('renders Founding Membership checkout for ?founding=backer and USD currency', async () => {
    const harness = await RouterTestingHarness.create(
      '/checkout?founding=backer&currency=USD',
    );
    const page = harness.routeNativeElement;
    expect(
      page?.querySelector('[data-test="founding-total"]')?.textContent,
    ).toContain('$275');
    expect(
      page?.querySelector('[data-test="founding-total"]')?.textContent,
    ).toContain('$343.75');
  });

  it('renders combined Founding + Solo Creator monthly checkout with remaining credits', async () => {
    const harness = await RouterTestingHarness.create(
      '/checkout?founding=champion&offer=solo-v1&plan=monthly',
    );
    const page = harness.routeNativeElement;
    expect(
      page?.querySelector('[data-test="founding-total"]')?.textContent,
    ).toContain('€1000');
    const combinedText =
      page?.querySelector('[data-test="founding-combined-summary"]')?.textContent ??
      '';
    expect(combinedText).toContain('Step 1:');
    expect(combinedText).toContain('Step 2:');
    expect(combinedText).toContain('€66');
    expect(combinedText).toContain('€934');
  });

  it('links only the exact server-approved EUR pack with its family intact', async () => {
    TestBed.overrideProvider(QNASTAGE_CHECKOUT_PLANS_ANSWER, {
      useValue: async () => ({
        open: ['pack5', 'solo-pack5', 'studio-weekly'],
      }),
    });
    const h = await RouterTestingHarness.create(
      '/checkout?offer=solo-v1&plan=pack5',
    );
    const cta = () =>
      h.routeNativeElement?.querySelector('[data-test="studio-checkout-cta"]');
    h.detectChanges();
    expect(cta()?.getAttribute('href')).toBe(
      '/purchases?offer=solo-v1&plan=pack5&currency=EUR',
    );
    expect(cta()?.textContent).toContain('€57');
    for (const q of [
      'offer=studio-v1&plan=pack5',
      'offer=solo-v1&plan=pack5&currency=USD',
      'offer=studio-v1&plan=weekly',
    ]) {
      await h.navigateByUrl('/checkout?' + q);
      h.detectChanges();
      expect(cta()).toBeNull();
    }
  });

  it('renders Studio pack checkout with Founding discount applied on pack price', async () => {
    const harness = await RouterTestingHarness.create(
      '/checkout?offer=studio-v1&plan=pack5',
    );
    const page = harness.routeNativeElement;
    expect(
      page?.querySelector('[data-test="studio-total"]')?.textContent,
    ).toContain('€90.25');
    const upsellText =
      page?.querySelector('[data-test="founding-upsell"]')?.textContent ?? '';
    expect(upsellText).toContain('€72.20');
    expect(upsellText).toContain('€63.17');
    expect(upsellText).toContain('€45.12');
    expect(upsellText).toContain('€250');
    expect(upsellText).toContain('€1000');
    expect(upsellText).toContain('refundable at any time');
    expect(upsellText).toContain('permanently ends your Founding Membership');
    expect(
      resolveMemberHostingPrice('solo-v1', 'pack5', 'EUR', 2000),
    ).toEqual({ regularMinor: 5700, memberMinor: 4560, savedMinor: 1140 });
    expect(
      resolveMemberHostingPrice('studio-v1', 'pack5', 'EUR', 3000),
    ).toEqual({ regularMinor: 9025, memberMinor: 6317, savedMinor: 2708 });
  });
});
