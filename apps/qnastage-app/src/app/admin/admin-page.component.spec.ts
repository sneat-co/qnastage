import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AlertController } from '@ionic/angular/alert-controller';
import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  AdminApi,
  QNASTAGE_ADMIN_API,
  DiscountsView,
  euros,
  Switches,
} from './admin-api';
import { AdminPageComponent } from './admin-page.component';

const switches: Switches = {
  liveVideo: true,
  liveVideoAllSpaces: false,
  liveVideoSpaceIDs: ['spbob'],
  unpaidVideoSpaceIDs: [],
  livePayments: false,
  packMode: 'test',
  singleShowMode: 'test',
  checkoutAdmissionStopped: false,
  discounts: true,
};

const discounts: DiscountsView = {
  codes: [
    {
      id: 'ASK7QX2P',
      kind: 'code',
      creatorUserID: 'u-cara',
      creatorEmail: 'cara@example.com',
      source: 'youtube',
      status: 'pending',
      reserved: 1,
      used: 2,
      createdAt: '2026-11-20T10:00:00Z',
      claims: [
        {
          payerUserID: 'u-dan',
          channel: { platform: 'youtube', channelID: 'UCdan' },
          spaceID: 'spdan',
          status: 'reserved',
          expired: true,
          amountOffCents: 1000,
          paidCents: 900,
          reservedAt: '2026-11-20T10:00:00Z',
          expiresAt: '2026-11-20T10:30:00Z',
        },
      ],
    },
    {
      id: 'V7K2QX9MPA',
      kind: 'voucher',
      creatorUserID: 'u-ann',
      status: 'revoked',
      reserved: 0,
      used: 0,
      createdAt: '2026-11-19T10:00:00Z',
      claims: [],
    },
  ],
  channels: [
    {
      payerUserID: 'u-bob',
      payerEmail: 'bob@example.com',
      channel: { platform: 'youtube', channelID: 'UCbob' },
      spaceID: 'spbob',
      status: 'consumed',
      amountOffCents: 1500,
      paidCents: 1400,
      reservedAt: '2026-11-20T10:00:00Z',
      expiresAt: '2026-11-20T10:30:00Z',
    },
  ],
};

function fakeApi(over: Partial<AdminApi> = {}): AdminApi {
  return {
    switches: vi.fn(async () => switches),
    problems: vi.fn(async () => [
      {
        kind: 'stuck_checkout',
        spaceID: 'spbob',
        showID: 's2',
        code: 'k7f2xm',
        detail: 'checkout ch-1 still open',
        at: '2026-11-20T10:00:00Z',
      },
    ]),
    creators: vi.fn(async () => [
      {
        user: {
          userID: 'u-bob',
          email: 'bob@example.com',
          emailVerified: false,
        },
        spaceID: 'spbob',
        showsCreated: 2,
        lastShowAt: '2026-11-20T10:00:00Z',
        shows: [],
        channels: [
          {
            platform: 'youtube',
            channelID: 'UCbob',
            title: 'Bob TV',
            verified: true,
          },
          { platform: 'twitch', channelID: '123', verified: false },
        ],
        purchases: [],
      },
    ]),
    purchases: vi.fn(async () => [
      {
        kind: 'single' as const,
        spaceID: 'spbob',
        id: 'ch-1',
        payerUserID: 'u-bob',
        payerEmail: 'bob@example.com',
        listCents: 2900,
        discountCents: 1500,
        discountCode: 'V7K2QX9MPA',
        paidCents: 1400,
        status: 'paid',
        mode: 'test',
        at: '2026-11-20T10:00:00Z',
      },
      {
        kind: 'pack' as const,
        spaceID: 'spbob',
        id: 'inv1',
        payerUserID: 'u-dan',
        plan: 'pack5',
        units: 5,
        listCents: 9900,
        paidCents: 9900,
        refundCents: 500,
        status: 'refunded',
        mode: 'live',
        at: '2026-11-19T10:00:00Z',
      },
    ]),
    discounts: vi.fn(async () => discounts),
    lookup: vi.fn(async () => ({
      channel: {
        platform: 'youtube',
        channelID: 'UCbob',
        verified: true,
        ownerUserIDs: ['u-bob'],
      },
      users: [
        {
          user: {
            userID: 'u-bob',
            email: 'bob@example.com',
            emailVerified: true,
          },
          firstPurchaseAt: '2026-11-20T10:00:00Z',
          discountCode: 'V7K2QX9MPA',
          discountClaim: discounts.channels[0],
          spaces: [
            {
              spaceID: 'spbob',
              shows: [
                {
                  spaceID: 'spbob',
                  showID: 's1',
                  code: 'k7f2xm',
                  title: 'Ask me',
                  state: 'scheduled',
                  level: 'video',
                  createdBy: 'u-bob',
                  createdAt: '',
                },
              ],
              channels: [],
              purchases: [],
            },
          ],
        },
      ],
    })),
    disableDiscount: vi.fn(async () => undefined),
    freeShows: vi.fn(async () => []),
    createFreeShows: vi.fn(async () => {
      throw new Error('not in this spec');
    }),
    revokeFreeShows: vi.fn(async () => undefined),
    assignPrivatePackOffer: vi.fn(async () => ({
      id: 'offer-1',
      plan: 'pack5' as const,
      paidMinor: 100,
    })),
    ...over,
  };
}

function fakeAlerts(role: string) {
  return {
    create: vi.fn(async () => ({
      present: async () => undefined,
      onDidDismiss: async () => ({ role }),
    })),
  };
}

async function render(api: AdminApi, alerts = fakeAlerts('destructive')) {
  TestBed.configureTestingModule({
    imports: [AdminPageComponent],
    providers: [
      provideRouter([]),
      { provide: QNASTAGE_ADMIN_API, useValue: api },
      { provide: AlertController, useValue: alerts },
    ],
  });
  const fixture = TestBed.createComponent(AdminPageComponent);
  await settle(fixture);
  return fixture;
}

async function settle(fixture: {
  detectChanges(): void;
  whenStable(): Promise<unknown>;
}) {
  for (let i = 0; i < 4; i++) {
    fixture.detectChanges();
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r));
  }
  fixture.detectChanges();
}

const q = (el: HTMLElement, sel: string) =>
  el.querySelectorAll(`[data-test="${sel}"]`);

describe('AdminPageComponent', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('shows every section with light card headers and no nested cards', async () => {
    const fixture = await render(fakeApi());
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelectorAll('ion-card ion-card')).toHaveLength(0);
    for (const card of [
      'switches',
      'creators',
      'purchases',
      'discounts',
      'free-shows',
      'lookup',
    ]) {
      const divider = el.querySelector(
        `[data-test="${card}"] > ion-item-divider`,
      );
      expect(divider?.getAttribute('color'), card).toBe('light');
    }
    expect(
      el
        .querySelector('[data-test="problems"] > ion-item-divider')
        ?.getAttribute('color'),
    ).toBe('warning');
    expect(q(el, 'live-video')[0].textContent).toContain('on: spbob');
    expect(q(el, 'live-payments')[0].textContent).toContain('off');
    expect(q(el, 'problem')[0].textContent).toContain('Stuck checkout');
    expect(q(el, 'creator')[0].textContent).toContain('bob@example.com');
    expect(q(el, 'creator')[0].textContent).toContain('unverified');
    expect(
      Array.from(q(el, 'channel-verified')).map((b) => b.textContent?.trim()),
    ).toEqual(['verified', 'not verified']);
    expect(q(el, 'purchase')).toHaveLength(2);
    expect(q(el, 'discount')[0].textContent).toContain('V7K2QX9MPA');
    expect(q(el, 'code')).toHaveLength(2);
    expect(q(el, 'disable')).toHaveLength(1);
    expect(q(el, 'claim')[0].textContent).toContain('reserved, expired');
    expect(q(el, 'discount-channel')[0].textContent).toContain('used');
  });

  it('shows one "Admin only" card to anyone else', async () => {
    const denied = () => Promise.reject(new HttpErrorResponse({ status: 403 }));
    const fixture = await render(
      fakeApi({
        switches: denied,
        problems: denied,
        creators: denied,
        purchases: denied,
        discounts: denied,
        freeShows: denied,
      }),
    );
    const el: HTMLElement = fixture.nativeElement;
    expect(q(el, 'denied')).toHaveLength(1);
    expect(q(el, 'switches')).toHaveLength(0);
  });

  it('shows a failure per section and empty states', async () => {
    const boom = () => Promise.reject(new Error('boom'));
    const fixture = await render(
      fakeApi({
        switches: boom,
        problems: async () => [],
        creators: async () => [],
        purchases: async () => [],
        discounts: async () => ({ codes: [], channels: [] }),
      }),
    );
    const el: HTMLElement = fixture.nativeElement;
    expect(q(el, 'failed')).toHaveLength(1);
    expect(q(el, 'empty')).toHaveLength(5); // free-show codes too
    expect(q(el, 'denied')).toHaveLength(0);
  });

  it('disables a code after confirming and reloads the codes', async () => {
    const api = fakeApi();
    const fixture = await render(api);
    await fixture.componentInstance.disable('ASK7QX2P');
    expect(api.disableDiscount).toHaveBeenCalledWith('ASK7QX2P');
    expect(api.discounts).toHaveBeenCalledTimes(2);

    (api.disableDiscount as ReturnType<typeof vi.fn>).mockRejectedValueOnce(
      new HttpErrorResponse({ status: 409 }),
    );
    await fixture.componentInstance.disable('V7K2QX9MPA');
    await settle(fixture);
    expect(q(fixture.nativeElement, 'discount-error')[0].textContent).toContain(
      'in use',
    );
  });

  it('does nothing when the admin cancels', async () => {
    const api = fakeApi();
    const fixture = await render(api, fakeAlerts('cancel'));
    await fixture.componentInstance.disable('ASK7QX2P');
    expect(api.disableDiscount).not.toHaveBeenCalled();
  });

  it('looks up by email and by channel', async () => {
    const api = fakeApi();
    const fixture = await render(api);
    const page = fixture.componentInstance as unknown as {
      email: string;
      channelID: string;
      lookupBy: { set(v: string): void };
    };
    await fixture.componentInstance.search();
    expect(api.lookup).not.toHaveBeenCalled();
    page.email = ' bob@example.com ';
    await fixture.componentInstance.search();
    expect(api.lookup).toHaveBeenCalledWith({ email: 'bob@example.com' });
    await settle(fixture);
    expect(q(fixture.nativeElement, 'lookup-user')[0].textContent).toContain(
      'V7K2QX9MPA',
    );
    expect(q(fixture.nativeElement, 'lookup-space')).toHaveLength(1);

    page.lookupBy.set('channel');
    page.channelID = 'UCbob';
    await fixture.componentInstance.search();
    expect(api.lookup).toHaveBeenLastCalledWith({
      platform: 'youtube',
      channelID: 'UCbob',
    });

    (api.lookup as ReturnType<typeof vi.fn>).mockRejectedValueOnce(
      new HttpErrorResponse({ status: 400 }),
    );
    await fixture.componentInstance.search();
    await settle(fixture);
    expect(q(fixture.nativeElement, 'lookup-error')[0].textContent).toContain(
      'not a valid',
    );
  });

  it('formats euros', () => {
    expect(euros(1400)).toBe('€14.00');
    expect(euros(undefined)).toBe('€0.00');
  });

  it('shows "Admin is off" when the server serves no admin routes', async () => {
    const off = () =>
      Promise.reject(
        new HttpErrorResponse({
          status: 404,
          error: { error: { code: 'not_found' } },
        }),
      );
    const fixture = await render(
      fakeApi({
        switches: off,
        problems: off,
        creators: off,
        purchases: off,
        discounts: off,
      }),
    );
    expect(q(fixture.nativeElement, 'denied')[0].textContent).toContain(
      'Admin is off',
    );
  });

  it('switches to "Admin only" when the session is refused mid-way', async () => {
    const api = fakeApi();
    const fixture = await render(api);
    (api.disableDiscount as ReturnType<typeof vi.fn>).mockRejectedValueOnce(
      new HttpErrorResponse({ status: 401 }),
    );
    await fixture.componentInstance.disable('ASK7QX2P');
    (api.lookup as ReturnType<typeof vi.fn>).mockRejectedValueOnce(
      new HttpErrorResponse({ status: 403 }),
    );
    (fixture.componentInstance as unknown as { email: string }).email =
      'bob@example.com';
    await fixture.componentInstance.search();
    await settle(fixture);
    expect(q(fixture.nativeElement, 'denied')[0].textContent).toContain(
      'Admin only',
    );
    expect(q(fixture.nativeElement, 'discount-error')).toHaveLength(0);
  });

  it('summarizes only paid purchases, net of refunds', async () => {
    const fixture = await render(fakeApi());
    const page = fixture.componentInstance as unknown as {
      purchasesSummary(rows: unknown): string;
      canDisable(c: { kind: string; status: string }): boolean;
      discountText(u: unknown): string;
    };
    const row = (
      status: string,
      paidCents: number,
      refundCents = 0,
      mode = 'test',
    ) => ({
      status,
      paidCents,
      refundCents,
      mode,
    });
    expect(page.purchasesSummary(null)).toBe('no purchases');
    expect(page.purchasesSummary([row('checkout', 0)])).toBe('no purchases');
    expect(
      page.purchasesSummary([
        row('active', 9900),
        row('refunded', 4900, 2450),
        row('expired', 0),
      ]),
    ).toBe('2 purchases · €123.50 test');
    expect(page.purchasesSummary([row('refund_requested', 1400)])).toBe(
      '1 purchase · €14.00 test',
    );
    expect(
      page.purchasesSummary([
        row('paid', 1400, 0, 'live'),
        row('active', 9900),
        { status: 'paid', mode: '' },
        { mode: 'live' },
      ]),
    ).toBe('3 purchases · €14.00 live · €99.00 test · €0.00 unknown');
    expect(page.canDisable({ kind: 'voucher', status: 'accepted' })).toBe(
      false,
    );
    expect(page.canDisable({ kind: 'code', status: 'accepted' })).toBe(true);
    expect(page.canDisable({ kind: 'code', status: 'expired' })).toBe(false);
    expect(page.discountText({ discountCode: 'X' })).toBe('X (unknown)');
    expect(
      page.discountText({ discountClaim: { status: 'consumed', channel: {} } }),
    ).toBe('unknown code (used)');
  });

  it('links YouTube by channel ID and Twitch only by its login', async () => {
    const fixture = await render(fakeApi());
    const url = (
      fixture.componentInstance as unknown as {
        channelUrl(c: object): string | undefined;
      }
    ).channelUrl;
    expect(url({ platform: 'youtube', channelID: 'UCx' })).toBe(
      'https://www.youtube.com/channel/UCx',
    );
    expect(
      url({ platform: 'twitch', channelID: '123', handle: '@bobplays' }),
    ).toBe('https://www.twitch.tv/bobplays');
    expect(url({ platform: 'twitch', channelID: '123' })).toBeUndefined();
    expect(url({ platform: 'kick', channelID: 'k' })).toBeUndefined();
  });
});
