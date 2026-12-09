import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  QNASTAGE_FOUNDING_API,
  QNASTAGE_FOUNDING_REDIRECT,
  type FoundingApi,
  type FoundingMeResponse,
} from './founding-api';
import { FoundingMembershipCardComponent } from './founding-membership-card.component';
import { FoundingCheckoutPanelComponent } from './founding-checkout-panel.component';

function stubFoundingApi(meResponse: FoundingMeResponse): FoundingApi {
  return {
    status: vi.fn(async () => ({
      campaignId: 'founding-v1',
      offerVersion: 'v1',
      status: 'active',
      milestoneEurCents: 10000000,
      netProgressEurCents: 2500000,
      milestoneReached: false,
      tiers: [],
    })),
    directory: vi.fn(async () => ({ members: [] })),
    me: vi.fn(async () => meResponse),
    checkout: vi.fn(async () => ({
      order: {
        orderId: 'fo_1',
        tier: 'believer',
        status: 'reserved',
        amountMinor: 25000,
        currency: 'EUR',
      },
      checkoutSessionId: 'cs_up_1',
      checkoutUrl: 'https://checkout.stripe.com/pay/cs_up_1',
    })),
    transfer: vi.fn(async () => ({ transferred: true })),
    directoryOptIn: vi.fn(async (req) => ({ optIn: req.optIn })),
    refund: vi.fn(async () => ({ actionId: 'act_1', outcome: 'applied' })),
  };
}

describe('FoundingMembershipCardComponent', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('renders non-member CTA when no founding membership exists', async () => {
    const api = stubFoundingApi({ balanceMinor: 0 });
    const redirect = vi.fn();
    TestBed.configureTestingModule({
      imports: [FoundingMembershipCardComponent],
      providers: [
        provideRouter([]),
        { provide: QNASTAGE_FOUNDING_API, useValue: api },
        { provide: QNASTAGE_FOUNDING_REDIRECT, useValue: redirect },
      ],
    });
    const fixture = TestBed.createComponent(FoundingMembershipCardComponent);
    fixture.componentRef.setInput('spaceId', 'sp-personal');
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('[data-test="founding-nonmember-cta"]')?.textContent).toContain(
      'Every euro you contribute',
    );
    expect(api.me).toHaveBeenCalledWith('sp-personal');
  });

  it('requires explicit termination consent before enabling refund submit and supports upgrade/directory/transfer', async () => {
    const api = stubFoundingApi({
      foundingSpaceId: 'sp-personal',
      balanceMinor: 25000,
      currency: 'EUR',
      membership: {
        membershipId: 'fm_1',
        campaignId: 'founding-v1',
        offerVersion: 'v1',
        tier: 'backer',
        discountBp: 2000,
        status: 'active',
        currency: 'EUR',
        payingSpaceId: 'sp-personal',
        qualifyingContributionMinor: 25000,
        eurEquivalentCents: 25000,
        activatedAt: '2026-12-08T10:00:00Z',
      },
    });
    const redirect = vi.fn();
    TestBed.configureTestingModule({
      imports: [FoundingMembershipCardComponent],
      providers: [
        provideRouter([]),
        { provide: QNASTAGE_FOUNDING_API, useValue: api },
        { provide: QNASTAGE_FOUNDING_REDIRECT, useValue: redirect },
      ],
    });
    const fixture = TestBed.createComponent(FoundingMembershipCardComponent);
    fixture.componentRef.setInput('spaceId', 'sp-personal');
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('[data-test="founding-tier-badge"]')?.textContent).toContain(
      '20% lifetime discount',
    );
    expect(host.querySelector('[data-test="founding-balance"]')?.textContent).toContain(
      '€250',
    );

    const amountInput = host.querySelector(
      '[data-test="founding-refund-amount"]',
    ) as HTMLInputElement;
    amountInput.value = '250';
    amountInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const refundSubmit = host.querySelector(
      '[data-test="founding-refund-submit"]',
    ) as HTMLButtonElement;
    expect(refundSubmit.disabled).toBe(true);

    const reasonSelect = host.querySelector(
      '[data-test="founding-refund-reason"]',
    ) as HTMLSelectElement;
    expect(reasonSelect.tagName).toBe('SELECT');
    expect(
      host.querySelector('[data-test="founding-refundable-balance"]')?.textContent,
    ).toContain('€250');

    const consentCheckbox = host.querySelector(
      '[data-test="founding-refund-consent"]',
    ) as HTMLInputElement;
    expect(
      consentCheckbox.parentElement?.textContent,
    ).toContain('cannot rejoin');
    consentCheckbox.checked = true;
    consentCheckbox.dispatchEvent(new Event('change'));
    fixture.detectChanges();
    expect(refundSubmit.disabled).toBe(false);

    refundSubmit.click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(api.refund).toHaveBeenCalledWith(
      expect.objectContaining({
        payingSpaceId: 'sp-personal',
        entitleSpaceId: 'sp-personal',
        amountMinor: 25000,
        foundingConsent: true,
      }),
    );

    const upgradeBtn = host.querySelector(
      '[data-test="founding-upgrade-believer"]',
    ) as HTMLButtonElement;
    upgradeBtn.click();
    await fixture.whenStable();
    expect(api.checkout).toHaveBeenCalledWith(
      expect.objectContaining({
        tier: 'believer',
        billingCountry: 'IE',
        currency: 'EUR',
        upgrade: true,
      }),
    );
    expect(redirect).toHaveBeenCalledWith(
      'https://checkout.stripe.com/pay/cs_up_1',
    );
  });

  it('derives billingCountry=US on USD upgrade and renders initial checkout panel redirecting to Stripe', async () => {
    const redirect = vi.fn();
    const api = stubFoundingApi({
      foundingSpaceId: 'sp-usd',
      balanceMinor: 27500,
      currency: 'USD',
      membership: {
        membershipId: 'fm_usd',
        campaignId: 'founding-v1',
        offerVersion: 'v1',
        tier: 'backer',
        discountBp: 2000,
        status: 'active',
        currency: 'USD',
        payingSpaceId: 'sp-usd',
        qualifyingContributionMinor: 27500,
        eurEquivalentCents: 25000,
        activatedAt: '2026-12-08T10:00:00Z',
      },
    });
    TestBed.configureTestingModule({
      imports: [FoundingMembershipCardComponent, FoundingCheckoutPanelComponent],
      providers: [
        provideRouter([]),
        { provide: QNASTAGE_FOUNDING_API, useValue: api },
        { provide: QNASTAGE_FOUNDING_REDIRECT, useValue: redirect },
      ],
    });

    const cardFix = TestBed.createComponent(FoundingMembershipCardComponent);
    cardFix.componentRef.setInput('spaceId', 'sp-usd');
    cardFix.detectChanges();
    await cardFix.whenStable();
    cardFix.detectChanges();
    (
      cardFix.nativeElement.querySelector(
        '[data-test="founding-upgrade-believer"]',
      ) as HTMLButtonElement
    ).click();
    await cardFix.whenStable();
    expect(api.checkout).toHaveBeenCalledWith(
      expect.objectContaining({
        tier: 'believer',
        billingCountry: 'US',
        currency: 'USD',
        upgrade: true,
      }),
    );
    expect(redirect).toHaveBeenCalledWith(
      'https://checkout.stripe.com/pay/cs_up_1',
    );

    const panelFix = TestBed.createComponent(FoundingCheckoutPanelComponent);
    panelFix.componentRef.setInput('spaceId', 'sp-new');
    panelFix.componentRef.setInput('tierId', 'champion');
    panelFix.componentRef.setInput('currency', 'EUR');
    panelFix.componentRef.setInput('offerVersion', 'solo-v1');
    panelFix.componentRef.setInput('plan', 'monthly');
    panelFix.detectChanges();
    await panelFix.whenStable();
    panelFix.detectChanges();
    (
      panelFix.nativeElement.querySelector(
        '[data-test="founding-start-checkout"]',
      ) as HTMLButtonElement
    ).click();
    await panelFix.whenStable();
    expect(api.checkout).toHaveBeenCalledWith(
      expect.objectContaining({
        spaceId: 'sp-new',
        tier: 'champion',
        billingCountry: 'IE',
        currency: 'EUR',
        upgrade: false,
        combinedPlan: { offerVersion: 'solo-v1', plan: 'monthly' },
        successUrl: expect.stringContaining('offer=solo-v1'),
      }),
    );
    const panelPayload = vi.mocked(api.checkout).mock.calls.find(
      (c) => (c[0] as { spaceId?: string }).spaceId === 'sp-new',
    )?.[0] as { payingSpaceId?: string } | undefined;
    expect(panelPayload?.payingSpaceId).toBeUndefined();
    expect(redirect).toHaveBeenCalledTimes(2);

    // G3-03: Canada maps to EUR to match backend ResolveCurrencyForBillingCountry.
    const countrySelect = panelFix.nativeElement.querySelector(
      'select',
    ) as HTMLSelectElement;
    countrySelect.value = 'CA';
    countrySelect.dispatchEvent(new Event('change'));
    panelFix.detectChanges();
    (
      panelFix.nativeElement.querySelector(
        '[data-test="founding-start-checkout"]',
      ) as HTMLButtonElement
    ).click();
    await panelFix.whenStable();
    expect(api.checkout).toHaveBeenLastCalledWith(
      expect.objectContaining({
        billingCountry: 'CA',
        currency: 'EUR',
      }),
    );
  });

  it('shows terminated state when founding membership is terminated', async () => {
    const api = stubFoundingApi({
      foundingSpaceId: 'sp-personal',
      balanceMinor: 0,
      currency: 'EUR',
      membership: {
        membershipId: 'fm_2',
        campaignId: 'founding-v1',
        offerVersion: 'v1',
        tier: 'champion',
        discountBp: 5000,
        status: 'terminated_by_voluntary_refund',
        currency: 'EUR',
        payingSpaceId: 'sp-personal',
        qualifyingContributionMinor: 100000,
        eurEquivalentCents: 100000,
        activatedAt: '2026-12-08T10:00:00Z',
      },
    });
    const redirect = vi.fn();
    TestBed.configureTestingModule({
      imports: [FoundingMembershipCardComponent],
      providers: [
        provideRouter([]),
        { provide: QNASTAGE_FOUNDING_API, useValue: api },
        { provide: QNASTAGE_FOUNDING_REDIRECT, useValue: redirect },
      ],
    });
    const fixture = TestBed.createComponent(FoundingMembershipCardComponent);
    fixture.componentRef.setInput('spaceId', 'sp-personal');
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(
      host.querySelector('[data-test="founding-inactive-notice"]')?.textContent,
    ).toContain('terminated_by_voluntary_refund');
    expect(host.querySelector('[data-test="founding-refund-submit"]')).toBeNull();
  });

  it('hides payer balance and refund form for business-space co-owner without payingSpaceId', async () => {
    const api = stubFoundingApi({
      foundingSpaceId: 'sp-biz',
      balanceMinor: 0,
      currency: 'EUR',
      membership: {
        membershipId: 'fm_shared',
        campaignId: 'founding-v1',
        offerVersion: 'v1',
        tier: 'champion',
        discountBp: 5000,
        status: 'active',
        currency: 'EUR',
        qualifyingContributionMinor: 100000,
        eurEquivalentCents: 100000,
        activatedAt: '2026-12-08T10:00:00Z',
      },
    });
    TestBed.configureTestingModule({
      imports: [FoundingMembershipCardComponent],
      providers: [
        provideRouter([]),
        { provide: QNASTAGE_FOUNDING_API, useValue: api },
        { provide: QNASTAGE_FOUNDING_REDIRECT, useValue: vi.fn() },
      ],
    });
    const fixture = TestBed.createComponent(FoundingMembershipCardComponent);
    fixture.componentRef.setInput('spaceId', 'sp-biz');
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('[data-test="founding-balance"]')).toBeNull();
    expect(
      host.querySelector('[data-test="founding-balance-owner-only"]'),
    ).not.toBeNull();
    expect(host.querySelector('[data-test="founding-refund-submit"]')).toBeNull();
    expect(
      host.querySelector('[data-test="founding-refund-payer-only"]'),
    ).not.toBeNull();
  });
});
