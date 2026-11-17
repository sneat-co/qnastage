import { TestBed } from '@angular/core/testing';
import { NavigationEnd, Router, convertToParamMap } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { filter, firstValueFrom } from 'rxjs';
import { provideAskstageRouter } from '../app-router';
import { checkoutSelection } from './checkout-selection';

describe('AskStage checkout offer amounts', () => {
  const expected = [
    { single: 19, pack4: 34, pack10: 81, weekly: 36, monthly: 96 },
    { single: 29, pack4: 72, pack10: 171, weekly: 76, monthly: 216 },
    { single: 39, pack4: 110, pack10: 261, weekly: 116, monthly: 336 },
    { single: 49, pack4: 148, pack10: 351, weekly: 156, monthly: 456 },
    { single: 59, pack4: 186, pack10: 441, weekly: 196, monthly: 576 },
    { single: 69, pack4: 224, pack10: 531, weekly: 236, monthly: 696 },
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
    { tier: '3', plan: 'Weekly' },
    { tier: ['0', '1'], plan: 'single' },
    { tier: '0', plan: ['single', 'single'] },
  ])('rejects an invalid or ambiguous selection %j', (query) => {
    expect(checkoutSelection(convertToParamMap(query))).toBeUndefined();
  });
});

describe('public AskStage checkout route', () => {
  beforeEach(() =>
    TestBed.configureTestingModule({ providers: provideAskstageRouter() }),
  );
  afterEach(() => TestBed.resetTestingModule());

  it('loads the real root route and changes plans using the URL', async () => {
    const harness = await RouterTestingHarness.create(
      '/checkout?tier=1&plan=single&price=1',
    );
    const router = TestBed.inject(Router);
    const page = harness.routeNativeElement;
    expect(page?.textContent).toContain('1,000–9,999 subscribers or followers');
    expect(page?.querySelector('.total')?.textContent).toContain('€29');
    expect(page?.querySelector('.total')?.textContent).toContain(
      'one-time payment',
    );
    expect(page?.textContent).toContain('Payment is currently unavailable.');
    expect(page?.querySelector('a')?.getAttribute('href')).toBe('/pricing/');
    expect(page?.querySelector('[type=submit]')).toBeNull();
    const plans = page?.querySelector('ion-radio-group');
    // Ionic uses the first divider label as the group's accessible name.
    const heading = plans
      ?.querySelector('ion-item-divider')
      ?.querySelector('ion-label > h2');
    expect(heading?.textContent).toBe('Choose a plan');

    for (const [plan, amount, cadence] of [
      ['pack4', '€72', 'one-time payment'],
      ['pack10', '€171', 'one-time payment'],
      ['weekly', '€76', 'every 4 weeks'],
      ['monthly', '€216', 'billed yearly'],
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
      expect(page?.querySelector('.total')?.textContent).toContain(amount);
      expect(page?.querySelector('.total')?.textContent).toContain(cadence);
    }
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
    ).toContain('€696');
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
    '/checkout',
  ])('shows a recoverable error for %s', async (url) => {
    const harness = await RouterTestingHarness.create(url);
    const page = harness.routeNativeElement;
    expect(page?.querySelector('[role=alert]')?.textContent).toContain(
      'invalid audience level or plan',
    );
    expect(page?.querySelector('a')?.getAttribute('href')).toBe('/pricing/');
    expect(page?.querySelector('.total')).toBeNull();
    expect(page?.querySelector('ion-radio-group')).toBeNull();
  });
});
