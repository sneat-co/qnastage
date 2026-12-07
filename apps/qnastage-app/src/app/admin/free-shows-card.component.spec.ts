import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { AlertController } from '@ionic/angular/alert-controller';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { AdminApi, QNASTAGE_ADMIN_API, FreeShowsCode } from './admin-api';
import {
  AdminFreeShowsCardComponent,
  freeShowsLink,
} from './free-shows-card.component';

const pending: FreeShowsCode = {
  id: 'FREECODE22',
  targetKind: 'email',
  target: 'ann@example.com',
  units: 1,
  band: '0',
  status: 'pending',
  createdAt: '2026-11-20T10:00:00Z',
  expires: '2027-01-19T10:00:00Z',
};
const claimed: FreeShowsCode = {
  id: 'CLAIMEDBOB',
  targetKind: 'youtube',
  target: 'UCbob',
  units: 3,
  band: '2',
  status: 'accepted',
  createdAt: '2026-11-19T10:00:00Z',
  expires: '2027-01-18T10:00:00Z',
  claimedBy: 'u-bob',
  claimEmail: 'bob@example.com',
  claimedAt: '2026-11-20T09:00:00Z',
};

function fakeApi(over: Partial<AdminApi> = {}) {
  return {
    freeShows: vi.fn(async () => [pending, claimed]),
    createFreeShows: vi.fn(async (req) => ({
      ...pending,
      id: 'NEWCODE333',
      units: req.units,
      band: req.band,
      targetKind: 'email' in req ? 'email' : req.platform,
      target: 'email' in req ? req.email : req.channelID,
    })),
    revokeFreeShows: vi.fn(async () => undefined),
    assignPrivatePackOffer: vi.fn(async () => ({
      id: 'offer-1',
      plan: 'pack5' as const,
      paidMinor: 100,
    })),
    ...over,
  } as unknown as AdminApi & {
    freeShows: ReturnType<typeof vi.fn>;
    createFreeShows: ReturnType<typeof vi.fn>;
    revokeFreeShows: ReturnType<typeof vi.fn>;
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

async function render(api: AdminApi, role = 'destructive') {
  TestBed.configureTestingModule({
    imports: [AdminFreeShowsCardComponent],
    providers: [
      { provide: QNASTAGE_ADMIN_API, useValue: api },
      { provide: AlertController, useValue: fakeAlerts(role) },
    ],
  });
  const fixture = TestBed.createComponent(AdminFreeShowsCardComponent);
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

type Card = {
  kind: { set(k: string): void };
  email: string;
  channelID: string;
  units: number;
  band: string;
  create(): Promise<void>;
  revoke(id: string): Promise<void>;
};

const q = (el: HTMLElement, sel: string) =>
  el.querySelectorAll(`[data-test="${sel}"]`);

describe('AdminFreeShowsCardComponent', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('lists codes with their status, target and claimant', async () => {
    const fixture = await render(fakeApi());
    const el: HTMLElement = fixture.nativeElement;
    expect(
      el
        .querySelector('[data-test="free-shows"] > ion-item-divider')
        ?.getAttribute('color'),
    ).toBe('light');
    const rows = q(el, 'free-code');
    expect(rows).toHaveLength(2);
    expect(rows[0].textContent).toContain('pending');
    expect(rows[0].textContent).toContain('Email ann@example.com');
    expect(rows[0].textContent).toContain('1 show ·');
    expect(rows[1].textContent).toContain('claimed');
    expect(rows[1].textContent).toContain('YouTube UCbob');
    expect(rows[1].textContent).toContain('3 shows');
    expect(rows[1].textContent).toContain('10,000+');
    expect(rows[1].textContent).toContain('bob@example.com');
    expect(q(el, 'free-revoke')).toHaveLength(1);
    expect(freeShowsLink('https://askstage.tv', 'AB CD')).toBe(
      'https://askstage.tv/free/AB%20CD',
    );
  });

  it('creates an email code and a channel code', async () => {
    const api = fakeApi();
    const fixture = await render(api);
    const card = fixture.componentInstance as unknown as Card;
    await card.create(); // nothing typed: no call
    expect(api.createFreeShows).not.toHaveBeenCalled();
    card.email = ' ann@example.com ';
    card.units = 2;
    card.band = '1';
    await card.create();
    await settle(fixture);
    expect(api.createFreeShows).toHaveBeenCalledWith({
      units: 2,
      band: '1',
      email: 'ann@example.com',
    });
    const el: HTMLElement = fixture.nativeElement;
    expect(q(el, 'free-created')[0].textContent).toContain('NEWCODE333');
    expect(q(el, 'free-created')[0].textContent).toContain(
      'Send the link to ann@example.com',
    );
    expect(q(el, 'free-code')[0].textContent).toContain('NEWCODE333');
    expect(card.email).toBe('');

    card.kind.set('twitch');
    card.channelID = '4455';
    await card.create();
    expect(api.createFreeShows).toHaveBeenLastCalledWith({
      units: 2,
      band: '1',
      platform: 'twitch',
      channelID: '4455',
    });
    await settle(fixture);
    expect(q(el, 'free-created')[0].textContent).toContain(
      'the verified owner of Twitch 4455',
    );
  });

  it('says why a create failed', async () => {
    const api = fakeApi({
      createFreeShows: vi
        .fn()
        .mockRejectedValueOnce(new HttpErrorResponse({ status: 400 }))
        .mockRejectedValueOnce(new Error('down')),
    });
    const fixture = await render(api);
    const card = fixture.componentInstance as unknown as Card;
    card.email = 'a@b.c';
    await card.create();
    await settle(fixture);
    const el: HTMLElement = fixture.nativeElement;
    expect(q(el, 'free-error')[0].textContent).toContain('valid email');
    await card.create();
    await settle(fixture);
    expect(q(el, 'free-error')[0].textContent).toContain('Try again');
  });

  it('revokes after confirming, and not when cancelled', async () => {
    const api = fakeApi();
    const fixture = await render(api);
    const card = fixture.componentInstance as unknown as Card;
    await card.revoke('FREECODE22');
    expect(api.revokeFreeShows).toHaveBeenCalledWith('FREECODE22');
    expect(api.freeShows).toHaveBeenCalledTimes(2);

    api.revokeFreeShows.mockRejectedValueOnce(
      new HttpErrorResponse({ status: 409 }),
    );
    await card.revoke('CLAIMEDBOB');
    await settle(fixture);
    const el: HTMLElement = fixture.nativeElement;
    expect(q(el, 'free-error')[0].textContent).toContain('already claimed');
    api.revokeFreeShows.mockRejectedValueOnce(new Error('down'));
    await card.revoke('FREECODE22');
    await settle(fixture);
    expect(q(el, 'free-error')[0].textContent).toContain('Could not revoke');

    TestBed.resetTestingModule();
    const api2 = fakeApi();
    const f2 = await render(api2, 'cancel');
    await (f2.componentInstance as unknown as Card).revoke('FREECODE22');
    expect(api2.revokeFreeShows).not.toHaveBeenCalled();
  });

  it('retries a failed list, and shows it after a create', async () => {
    const api = fakeApi({
      freeShows: vi
        .fn()
        .mockRejectedValueOnce(new Error('down'))
        .mockResolvedValue([pending]),
    });
    const fixture = await render(api);
    const el: HTMLElement = fixture.nativeElement;
    expect(q(el, 'failed')).toHaveLength(1);
    (q(el, 'free-retry')[0] as HTMLElement).click();
    await settle(fixture);
    expect(q(el, 'failed')).toHaveLength(0);
    expect(q(el, 'free-code')).toHaveLength(1);

    TestBed.resetTestingModule();
    const api2 = fakeApi({
      freeShows: vi
        .fn()
        .mockRejectedValueOnce(new Error('down'))
        .mockResolvedValue([]),
    });
    const f2 = await render(api2);
    const card = f2.componentInstance as unknown as Card;
    card.email = 'a@b.c';
    await card.create();
    await settle(f2);
    expect(api2.freeShows).toHaveBeenCalledTimes(2);
    expect(q(f2.nativeElement, 'failed')).toHaveLength(0);
  });

  it('revokes one code at a time', async () => {
    const api = fakeApi();
    let answer: (v: { role: string }) => void = () => undefined;
    const alerts = {
      create: vi.fn(async () => ({
        present: async () => undefined,
        onDidDismiss: () => new Promise<{ role: string }>((r) => (answer = r)),
      })),
    };
    TestBed.configureTestingModule({
      imports: [AdminFreeShowsCardComponent],
      providers: [
        { provide: QNASTAGE_ADMIN_API, useValue: api },
        { provide: AlertController, useValue: alerts },
      ],
    });
    const fixture = TestBed.createComponent(AdminFreeShowsCardComponent);
    await settle(fixture);
    const card = fixture.componentInstance as unknown as Card;
    const first = card.revoke('FREECODE22');
    await card.revoke('FREECODE22'); // a second click while the dialog is open
    await new Promise((r) => setTimeout(r));
    expect(alerts.create).toHaveBeenCalledTimes(1);
    answer({ role: 'destructive' });
    await first;
    expect(api.revokeFreeShows).toHaveBeenCalledTimes(1);
  });

  it('passes a refusal of the admin area to the page', async () => {
    const api = fakeApi({
      freeShows: vi.fn(async () => {
        throw new HttpErrorResponse({ status: 403 });
      }),
      createFreeShows: vi.fn(async () => {
        throw new HttpErrorResponse({
          status: 404,
          error: { error: { code: 'not_found' } },
        });
      }),
      revokeFreeShows: vi.fn(async () => {
        throw new HttpErrorResponse({ status: 401 });
      }),
    });
    const fixture = await render(api);
    const refused = vi.fn();
    fixture.componentInstance.refused.subscribe(refused);
    const card = fixture.componentInstance as unknown as Card;
    await (
      fixture.componentInstance as unknown as { reload(): Promise<void> }
    ).reload();
    card.email = 'a@b.c';
    await card.create();
    await card.revoke('FREECODE22');
    await settle(fixture);
    expect(refused).toHaveBeenCalledTimes(3);
    expect(q(fixture.nativeElement, 'failed')).toHaveLength(1);
    expect(q(fixture.nativeElement, 'free-error')).toHaveLength(0);
  });
});
