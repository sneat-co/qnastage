import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SingleShowCheckoutComponent } from './single-show-checkout.component';
import {
  QNASTAGE_SINGLE_SHOW_CHECKOUT_API,
  QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE,
  QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
  singleShowTestCheckoutURL,
  singleShowPolicyURL,
  SneatSingleShowCheckoutApi,
  type SingleShowQuote,
} from './single-show-checkout-api';
import { DATED_SHOW, settle } from './planning-fakes.testing';
import { SneatApiService } from '@sneat/api';
import { BehaviorSubject, of } from 'rxjs';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { QNASTAGE_SINGLE_SHOW_RETURN_STORE } from './single-show-checkout-return';
import { DISCOUNT_LINKS_KEY, LINK_CHANNEL_TEXT } from './discount-links';
import {
  WITHDRAWAL_CONSENT_VERSION,
  withdrawalConsentBody,
} from './withdrawal-consent';

const show = {
  ...DATED_SHOW,
  start: '2030-11-22T20:30:00Z',
  level: { kind: 'video' as const },
  channel: { platform: 'youtube', handle: '@studio' },
};
const offer: SingleShowQuote = {
  spaceID: show.spaceID,
  showID: show.id,
  tier: '2',
  priceCents: 3900,
  currency: 'EUR',
  scheduledStart: show.start,
  channel: show.channel,
  quoteRevision: 'a'.repeat(64),
  terms: {
    version: 'test-terms-1',
    refundTerms: 'test-refund-1',
    text: 'One local TEST video show.',
    refundText: 'A full refund cancels the show.',
    termsURL: 'https://example.test/terms/1',
  },
};
let api: { quote: ReturnType<typeof vi.fn>; open: ReturnType<typeof vi.fn> };
let navigate: ReturnType<typeof vi.fn>;
let signedIn: BehaviorSubject<boolean>;
let userID: BehaviorSubject<string | undefined>;
let returnStore: {
  save: ReturnType<typeof vi.fn>;
  read: ReturnType<typeof vi.fn>;
};

function setup(enabled?: boolean) {
  TestBed.configureTestingModule({
    imports: [SingleShowCheckoutComponent],
    providers: [
      { provide: QNASTAGE_SINGLE_SHOW_CHECKOUT_API, useValue: api },
      { provide: QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE, useValue: navigate },
      { provide: QNASTAGE_AUDIENCE_VIEWER, useValue: { signedIn, userID } },
      { provide: QNASTAGE_SINGLE_SHOW_RETURN_STORE, useValue: returnStore },
      ...(enabled === undefined
        ? []
        : [
            {
              provide: QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
              useValue: enabled,
            },
          ]),
    ],
  });
  const fixture = TestBed.createComponent(SingleShowCheckoutComponent);
  fixture.componentRef.setInput('show', show);
  return fixture;
}
function tick(fixture: ReturnType<typeof setup>, selector: string) {
  fixture.nativeElement
    .querySelector(selector)
    .dispatchEvent(new CustomEvent('ionChange', { detail: { checked: true } }));
  fixture.detectChanges();
}
/** Ticks both required lines: the terms and the withdrawal right. */
function consent(fixture: ReturnType<typeof setup>) {
  tick(fixture, '[data-test=single-show-consent]');
  tick(fixture, '[data-test=withdrawal-consent]');
}
function click(fixture: ReturnType<typeof setup>, name: string) {
  fixture.nativeElement.querySelector(`[data-test="${name}"]`).click();
}
beforeEach(() => {
  api = {
    quote: vi.fn().mockResolvedValue(offer),
    open: vi.fn().mockResolvedValue({
      spaceID: offer.spaceID,
      showID: offer.showID,
      chargeID: 'charge1',
      state: 'awaiting_payment',
      terms: offer.terms,
      url: 'https://checkout.stripe.com/c/pay/cs_test_fixture',
      returnPath: `/studio/show/${show.code}?singleTier=${offer.tier}&space=${show.spaceID}&show=${show.id}`,
    }),
  };
  navigate = vi.fn();
  signedIn = new BehaviorSubject(true);
  userID = new BehaviorSubject<string | undefined>('organizer-a');
  returnStore = { save: vi.fn(), read: vi.fn() };
});
afterEach(() => TestBed.resetTestingModule());

describe('organizer single-show TEST checkout', () => {
  it('ignores the old opening if the show input changes before effects run', async () => {
    let release!: (value: unknown) => void;
    api.open.mockReturnValueOnce(
      new Promise((resolve) => {
        release = resolve;
      }),
    );
    const f = setup(true);
    await settle(f);
    consent(f);
    click(f, 'open-single-show-checkout');
    await settle(f);
    f.componentRef.setInput('show', { ...show, id: 'different-show' });
    release({
      spaceID: offer.spaceID,
      showID: offer.showID,
      chargeID: 'charge-a',
      state: 'awaiting_payment',
      terms: offer.terms,
      url: 'https://checkout.stripe.com/c/pay/cs_test_a',
    });
    await Promise.resolve();
    await Promise.resolve();
    expect(navigate).not.toHaveBeenCalled();
  });
  it.each(['signout', 'account-switch', 'leave', 'destroy'])(
    'ignores an outstanding opening after %s',
    async (change) => {
      let release!: (value: unknown) => void;
      api.open.mockReturnValueOnce(
        new Promise((resolve) => {
          release = resolve;
        }),
      );
      const f = setup(true);
      await settle(f);
      consent(f);
      click(f, 'open-single-show-checkout');
      await settle(f);
      expect(api.open).toHaveBeenCalledTimes(1);
      if (change === 'signout') signedIn.next(false);
      if (change === 'account-switch') userID.next('organizer-b');
      if (change === 'leave') f.componentRef.setInput('active', false);
      if (change === 'destroy') f.destroy();
      else await settle(f);
      release({
        spaceID: offer.spaceID,
        showID: offer.showID,
        chargeID: 'charge-a',
        state: 'awaiting_payment',
        terms: offer.terms,
        url: 'https://checkout.stripe.com/c/pay/cs_test_a',
      });
      await Promise.resolve();
      await Promise.resolve();
      expect(navigate).not.toHaveBeenCalled();
      if (change === 'account-switch')
        expect(f.nativeElement.querySelector('ion-checkbox').checked).toBe(
          false,
        );
    },
  );
  it('invalidates an outstanding response immediately when the account changes before rendering', async () => {
    let release!: (value: unknown) => void;
    api.open.mockReturnValueOnce(
      new Promise((resolve) => {
        release = resolve;
      }),
    );
    const f = setup(true);
    await settle(f);
    consent(f);
    click(f, 'open-single-show-checkout');
    await settle(f);
    userID.next('organizer-b');
    release({
      spaceID: offer.spaceID,
      showID: offer.showID,
      chargeID: 'charge-a',
      state: 'awaiting_payment',
      terms: offer.terms,
      url: 'https://checkout.stripe.com/c/pay/cs_test_a',
    });
    await Promise.resolve();
    expect(navigate).not.toHaveBeenCalled();
  });
  it('defaults off and makes no quote or opening call', async () => {
    const f = setup();
    expect(await settle(f)).toBe('');
    expect(api.quote).not.toHaveBeenCalled();
    expect(api.open).not.toHaveBeenCalled();
  });
  it('reads current channel, actual bracket and policies without trusting the navigation tier', async () => {
    const f = setup(true);
    const text = await settle(f);
    expect(text).toContain('youtube · @studio');
    expect(text).toContain('10,000–99,999');
    expect(text).toContain('1,800 person-minutes');
    expect(text).toContain('39.00');
    expect(text).toContain(offer.terms.text);
    expect(text).toContain(offer.terms.refundText);
    expect(text).toContain(offer.terms.version);
    expect(api.quote).toHaveBeenCalledWith({
      spaceID: show.spaceID,
      showID: show.id,
    });
    expect(
      f.nativeElement.querySelector('[data-test=open-single-show-checkout]')
        .disabled,
    ).toBe(true);
  });
  it('shows a demo quote with the wire shape (empty channel, empty tier) as a plain EUR 5 offer', async () => {
    const demoShow = {
      ...show,
      level: { kind: 'video' as const, demo: true },
      demo: true,
    };
    api.quote.mockResolvedValue({
      ...offer,
      tier: '',
      priceCents: 500,
      channel: { platform: '', handle: '' },
      demo: true,
    });
    const f = setup(true);
    f.componentRef.setInput('show', demoShow);
    const text = await settle(f);
    expect(text).toContain('5.00');
    expect(text).toContain('Demo');
    expect(text).not.toContain('Verified channel');
    expect(text).not.toContain('subscribers or followers');
    expect(text).not.toContain('person-minutes');
    expect(api.quote).toHaveBeenCalledWith({
      spaceID: show.spaceID,
      showID: show.id,
      demo: true,
    });
  });
  it('requires consent, freshly verifies eligibility, and opens through the authenticated DTO', async () => {
    const f = setup(true);
    await settle(f);
    click(f, 'open-single-show-checkout');
    await settle(f);
    expect(api.open).not.toHaveBeenCalled();
    // The terms alone are not enough: the withdrawal-right line is separate.
    tick(f, '[data-test=single-show-consent]');
    const pay = f.nativeElement.querySelector(
      '[data-test=open-single-show-checkout]',
    );
    expect(pay.disabled).toBe(true);
    expect(
      f.nativeElement.querySelector('[data-test=withdrawal-consent]')
        .textContent,
    ).toContain(
      'I understand I lose my right to withdraw once my show is delivered.',
    );
    click(f, 'open-single-show-checkout');
    await settle(f);
    expect(api.open).not.toHaveBeenCalled();
    tick(f, '[data-test=withdrawal-consent]');
    expect(pay.disabled).toBe(false);
    click(f, 'open-single-show-checkout');
    await settle(f);
    expect(api.quote).toHaveBeenCalledTimes(2);
    expect(api.open).toHaveBeenCalledExactlyOnceWith({
      spaceID: show.spaceID,
      showID: show.id,
      channel: offer.channel,
      tier: '2',
      priceCents: 3900,
      currency: 'EUR',
      quoteRevision: offer.quoteRevision,
      terms: {
        accepted: true,
        version: 'test-terms-1',
        refundTerms: 'test-refund-1',
        withdrawal: {
          accepted: true,
          version: WITHDRAWAL_CONSENT_VERSION,
        },
      },
    });
    expect(navigate).toHaveBeenCalledWith(
      'https://checkout.stripe.com/c/pay/cs_test_fixture',
    );
    expect(returnStore.save).toHaveBeenCalledWith(
      expect.objectContaining({
        userID: 'organizer-a',
        spaceID: show.spaceID,
        showID: show.id,
        code: show.code,
        tier: '2',
        chargeID: 'charge1',
      }),
    );
  });
  it('stays on the show if private per-tab return storage is blocked', async () => {
    returnStore.save.mockImplementationOnce(() => {
      throw new Error('Blocked storage');
    });
    const f = setup(true);
    await settle(f);
    consent(f);
    click(f, 'open-single-show-checkout');
    expect(await settle(f)).toContain('Checkout could not be opened');
    expect(navigate).not.toHaveBeenCalled();
  });
  it('rejects a checkout return path that points at a different show', async () => {
    api.open.mockResolvedValueOnce({
      spaceID: offer.spaceID,
      showID: offer.showID,
      chargeID: 'charge-a',
      state: 'awaiting_payment',
      terms: offer.terms,
      url: 'https://checkout.stripe.com/c/pay/cs_test_a',
      returnPath: '//evil.test/',
    });
    const f = setup(true);
    await settle(f);
    consent(f);
    click(f, 'open-single-show-checkout');
    expect(await settle(f)).toContain('Checkout could not be opened');
    expect(returnStore.save).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
  });
  it.each([
    { quoteRevision: 'b'.repeat(64) },
    { priceCents: 4900 },
    { tier: '3' },
    { channel: { platform: 'youtube', handle: '@changed' } },
    { terms: { ...offer.terms, refundText: 'Changed refund policy' } },
    { scheduledStart: '2030-01-01T00:00:00Z' },
  ])(
    'clears stale consent if any displayed offer content changes: %j',
    async (change) => {
      const f = setup(true);
      await settle(f);
      consent(f);
      api.quote.mockResolvedValueOnce({ ...offer, ...change });
      click(f, 'open-single-show-checkout');
      expect(await settle(f)).toContain('The offer changed');
      expect(api.open).not.toHaveBeenCalled();
      expect(f.nativeElement.querySelector('ion-checkbox').checked).toBe(false);
      expect(
        f.nativeElement.querySelector('[data-test=withdrawal-consent]').checked,
      ).toBe(false);
    },
  );
  it('ignores an earlier offer if the selected show changes while it is loading', async () => {
    let release!: (value: SingleShowQuote) => void;
    api.quote.mockReturnValueOnce(
      new Promise((resolve) => {
        release = resolve;
      }),
    );
    const f = setup(true);
    f.detectChanges();
    await Promise.resolve();
    const other = { ...show, id: 'other' };
    api.quote.mockResolvedValueOnce({
      ...offer,
      showID: other.id,
      channel: { platform: 'youtube', handle: '@other' },
    });
    f.componentRef.setInput('show', other);
    await settle(f);
    release(offer);
    const text = await settle(f);
    expect(text).toContain('@other');
    expect(text).not.toContain('@studio');
  });
  it.each([
    { terms: undefined },
    { terms: { ...offer.terms, text: '' } },
    { currency: 'USD' },
    { spaceID: 'someone-else' },
    { showID: 'other' },
    { quoteRevision: '' },
  ])(
    'fails closed for an incomplete or mismatched quote: %j',
    async (change) => {
      api.quote.mockResolvedValueOnce({ ...offer, ...change });
      const f = setup(true);
      expect(await settle(f)).toContain('current offer is unavailable');
      expect(f.nativeElement.querySelector('ion-checkbox')).toBeNull();
      expect(api.open).not.toHaveBeenCalled();
    },
  );
  it('shows a retry after fresh eligibility fails and discards the old consent', async () => {
    const f = setup(true);
    await settle(f);
    consent(f);
    api.quote.mockRejectedValueOnce(new Error('membership removed'));
    click(f, 'open-single-show-checkout');
    expect(await settle(f)).toContain('Checkout could not be opened');
    expect(api.open).not.toHaveBeenCalled();
    click(f, 'refresh-single-show-offer');
    await settle(f);
    expect(f.nativeElement.querySelector('ion-checkbox').checked).toBe(false);
  });
  it('blocks duplicate opening while checking the offer', async () => {
    const f = setup(true);
    await settle(f);
    consent(f);
    let release!: (value: SingleShowQuote) => void;
    api.quote.mockReturnValueOnce(
      new Promise((resolve) => {
        release = resolve;
      }),
    );
    click(f, 'open-single-show-checkout');
    click(f, 'open-single-show-checkout');
    release(offer);
    await settle(f);
    expect(api.open).toHaveBeenCalledTimes(1);
  });
  it.each([
    'https://checkout.stripe.com/c/pay/cs_live_1',
    'https://example.com/c/pay/cs_test_1',
  ])('rejects a non-TEST or foreign hosted payment URL: %s', async (url) => {
    api.open.mockResolvedValueOnce({
      spaceID: offer.spaceID,
      showID: offer.showID,
      chargeID: 'charge1',
      state: 'awaiting_payment',
      terms: offer.terms,
      url,
    });
    const f = setup(true);
    await settle(f);
    consent(f);
    click(f, 'open-single-show-checkout');
    expect(await settle(f)).toContain('Checkout could not be opened');
    expect(navigate).not.toHaveBeenCalled();
  });
  it('keeps a pending response on this show and allows a safe refresh', async () => {
    api.open.mockResolvedValueOnce({
      spaceID: offer.spaceID,
      showID: offer.showID,
      chargeID: 'charge1',
      state: 'opening',
      retryAfter: 5,
      terms: offer.terms,
    });
    const f = setup(true);
    await settle(f);
    consent(f);
    click(f, 'open-single-show-checkout');
    expect(await settle(f)).toContain('no payment link available yet');
    expect(navigate).not.toHaveBeenCalled();
    click(f, 'refresh-single-show-offer');
    await settle(f);
    expect(f.nativeElement.querySelector('ion-checkbox').checked).toBe(false);
  });
});

describe('single-show authenticated transport and URL boundaries', () => {
  it('uses the normal signed-in transport for both POST routes', async () => {
    const post = vi.fn().mockReturnValue(of(offer));
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
    const source = TestBed.inject(SneatSingleShowCheckoutApi);
    const ref = { spaceID: offer.spaceID, showID: offer.showID };
    await source.quote(ref);
    const body = {
      ...ref,
      channel: offer.channel,
      tier: offer.tier,
      currency: offer.currency,
      priceCents: offer.priceCents,
      quoteRevision: offer.quoteRevision,
      terms: {
        accepted: true as const,
        version: offer.terms.version,
        refundTerms: offer.terms.refundTerms,
        withdrawal: withdrawalConsentBody(),
      },
    };
    await source.open(body);
    expect(post.mock.calls).toEqual([
      ['qnastage/single_show_offer', ref],
      ['qnastage/open_single_show_checkout', body],
    ]);
  });
  it.each([
    'javascript:alert(1)',
    'http://example.test/terms',
    'https://u:p@example.test/terms',
    '/terms',
  ])('does not link unsafe policy URL %s', (url) => {
    expect(singleShowPolicyURL(url)).toBeUndefined();
  });
  it.each([
    'http://checkout.stripe.com/c/pay/cs_test_a',
    'https://u:p@checkout.stripe.com/c/pay/cs_test_a',
    'https://checkout.stripe.com:444/c/pay/cs_test_a',
    'https://checkout.stripe.com/c/pay/cs_live_a',
    'https://checkout.stripe.com/g/pay/cs_live_a',
    'https://checkout.stripe.com/g/pay/cs_test_',
    'https://checkout.stripe.com/pay/cs_test_a',
    'https://checkout.stripe.com/c/x/pay/cs_test_a',
    'https://checkout.stripe.com/g/pay/cs_test_/',
    'https://checkout.stripe.com/g/pay/cs_test_a/x',
    'https://checkout.stripe.com/g/pay/cs_test_%2F..%2Fcs_live_a',
    'https://checkout.stripe.com/g/pay/cs_test_a%2F..%2Fcs_live_a',
    'https://checkout.stripe.com/g/pay/cs_test_a/../cs_live_a',
  ])('rejects unsafe checkout URL %s', (url) => {
    expect(() => singleShowTestCheckoutURL(url)).toThrow();
  });
  it.each([
    'https://checkout.stripe.com/c/pay/cs_test_a',
    'https://checkout.stripe.com/g/pay/cs_test_a#fragment',
  ])('accepts a Stripe-hosted TEST checkout URL %s', (url) => {
    expect(singleShowTestCheckoutURL(url)).toBe(url);
  });
});

describe('single-show checkout first-purchase discount', () => {
  const held = {
    voucher: 'V7K2QX9MPA',
    code: 'ASK7QX2P',
    at: '2026-11-20T10:00:00.000Z',
  };
  beforeEach(() =>
    localStorage.setItem(DISCOUNT_LINKS_KEY, JSON.stringify(held)),
  );
  afterEach(() => localStorage.removeItem(DISCOUNT_LINKS_KEY));

  it('sends the held IDs and shows list, discount and paid', async () => {
    api.quote.mockResolvedValue({
      ...offer,
      discount: {
        kind: 'voucher',
        codeID: held.voucher,
        listCents: 3900,
        discountCents: 1500,
        paidCents: 2400,
      },
    });
    const f = setup(true);
    const text = await settle(f);
    expect(api.quote).toHaveBeenCalledWith({
      spaceID: show.spaceID,
      showID: show.id,
      discountCodes: [held.voucher, held.code],
    });
    expect(text).toContain('39.00'); // the list price
    const line = f.nativeElement.querySelector(
      '[data-test="single-show-discount"]',
    );
    expect(line.textContent).toContain('15.00');
    expect(line.textContent).toContain('you pay €24.00');
    expect(text).toContain('for this show at €24.00 EUR');
    consent(f);
    click(f, 'open-single-show-checkout');
    await settle(f);
    expect(api.open).toHaveBeenCalledWith(
      expect.objectContaining({
        discountCodes: [held.voucher, held.code],
        priceCents: 3900,
      }),
    );
  });

  it('says why a presented discount does not apply', async () => {
    api.quote.mockResolvedValue({
      ...offer,
      discount: {
        listCents: 3900,
        discountCents: 0,
        paidCents: 3900,
        reason: 'link_channel',
      },
    });
    const f = setup(true);
    const text = await settle(f);
    expect(
      f.nativeElement
        .querySelector('[data-test="single-show-no-discount"]')
        .textContent.trim(),
    ).toBe(LINK_CHANNEL_TEXT);
    expect(
      f.nativeElement.querySelector('[data-test="single-show-discount"]'),
    ).toBeNull();
    expect(text).toContain('for this show at €39.00 EUR');
  });

  it('forgets, once its checkout opens, a discount that can never apply', async () => {
    localStorage.setItem(
      DISCOUNT_LINKS_KEY,
      JSON.stringify({ code: held.code, codeAt: held.at }),
    );
    api.quote.mockResolvedValue({
      ...offer,
      discount: {
        listCents: 3900,
        discountCents: 0,
        paidCents: 3900,
        reason: 'expired',
      },
    });
    const f = setup(true);
    await settle(f);
    expect(localStorage.getItem(DISCOUNT_LINKS_KEY)).not.toBeNull(); // still this checkout's
    consent(f);
    click(f, 'open-single-show-checkout');
    await settle(f);
    expect(api.open).toHaveBeenCalledWith(
      expect.objectContaining({ discountCodes: [held.code] }),
    );
    expect(localStorage.getItem(DISCOUNT_LINKS_KEY)).toBeNull();
  });

  it('shows no discount line for another list price than the offer’s', async () => {
    api.quote.mockResolvedValue({
      ...offer,
      discount: {
        kind: 'voucher',
        codeID: held.voucher,
        listCents: 2900,
        discountCents: 1500,
        paidCents: 1400,
      },
    });
    const f = setup(true);
    const text = await settle(f);
    expect(
      f.nativeElement.querySelector('[data-test="single-show-discount"]'),
    ).toBeNull();
    expect(text).toContain('for this show at €39.00 EUR');
  });

  it('never sends a discount for the demo', async () => {
    api.quote.mockResolvedValue({
      ...offer,
      tier: '',
      priceCents: 500,
      channel: { platform: '', handle: '' },
      demo: true,
    });
    const f = setup(true);
    f.componentRef.setInput('show', {
      ...show,
      level: { kind: 'video' as const, demo: true },
      demo: true,
    });
    await settle(f);
    expect(api.quote).toHaveBeenLastCalledWith({
      spaceID: show.spaceID,
      showID: show.id,
      demo: true,
    });
  });
});
