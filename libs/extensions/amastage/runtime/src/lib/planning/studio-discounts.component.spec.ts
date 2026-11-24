import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { BehaviorSubject, of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { settle } from './planning-fakes.testing';
import {
  AMASTAGE_STUDIO_DISCOUNTS_API,
  SneatStudioDiscountsApi,
  StudioDiscountsComponent,
  type StudioDiscounts,
  type StudioDiscountsApi,
} from './studio-discounts.component';

const CONTRACT = join(
  __dirname,
  '../../../../../../../backend/api4amastage/testdata/contract',
);
const golden = (name: string) =>
  JSON.parse(readFileSync(join(CONTRACT, `${name}.json`), 'utf8')).body;

const CODE = {
  id: 'ASK7QX2P',
  source: 'youtube',
  status: 'pending',
  reservedCount: 1,
  acceptedCount: 3,
  createdAt: '2026-11-20T09:30:00Z',
};

function discounts(over: Partial<StudioDiscounts> = {}): StudioDiscounts {
  return {
    voucher: { month: '2026-11', state: 'none' },
    codes: [CODE],
    ...over,
  };
}

function fakeApi(list: () => Promise<StudioDiscounts>) {
  return {
    list: vi.fn(list),
    createVoucher: vi.fn(async () => ({
      month: '2026-11',
      state: 'left' as const,
      id: 'V7K2QX9MPA',
    })),
    createCode: vi.fn(async (source: string) => ({
      ...CODE,
      id: 'BSK7QX2P',
      source,
      reservedCount: 0,
      acceptedCount: 0,
    })),
    revoke: vi.fn<(id: string) => Promise<void>>(async () => undefined),
  } satisfies StudioDiscountsApi;
}

async function mount(api: StudioDiscountsApi) {
  TestBed.configureTestingModule({
    imports: [StudioDiscountsComponent],
    providers: [{ provide: AMASTAGE_STUDIO_DISCOUNTS_API, useValue: api }],
  });
  const fixture = TestBed.createComponent(StudioDiscountsComponent);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const q = (test: string) =>
    root.querySelector(`[data-test="${test}"]`) as
      (HTMLElement & { disabled?: boolean }) | null;
  const text = () => root.textContent?.replace(/\s+/g, ' ') ?? '';
  return { fixture, root, q, text };
}

afterEach(() => TestBed.resetTestingModule());

describe('StudioDiscountsComponent', () => {
  it('lists the voucher and codes under a light card header', async () => {
    const { root, q, text } = await mount(fakeApi(async () => discounts()));
    const card = q('studio-discounts');
    expect(card).not.toBeNull();
    expect(card?.querySelector('ion-card')).toBeNull(); // never a card in a card
    const header = card?.querySelector('ion-item-divider');
    expect(header?.getAttribute('color')).toBe('light');
    expect(q('voucher-state')?.textContent?.trim()).toBe('1 left this month');
    expect(q('create-voucher')).not.toBeNull();
    expect(text()).toContain('youtube · ASK7QX2P');
    expect(text()).toContain('3 used · 1 pending');
    expect(root.querySelectorAll('[data-test="code"]')).toHaveLength(1);
  });

  it('creates the voucher and shows its /studio?voucher= link', async () => {
    const api = fakeApi(async () => discounts());
    const { fixture, root, q } = await mount(api);
    q('create-voucher')?.click();
    await settle(fixture);
    expect(api.createVoucher).toHaveBeenCalledTimes(1);
    expect(q('create-voucher')).toBeNull();
    const link = root.querySelector(
      'amastage-copy-link input',
    ) as HTMLInputElement;
    expect(new URL(link.value).pathname).toBe('/studio');
    expect(new URL(link.value).searchParams.get('voucher')).toBe('V7K2QX9MPA');
    // Revoking it marks it revoked.
    q('revoke-voucher')?.click();
    await settle(fixture);
    expect(api.revoke).toHaveBeenCalledWith('V7K2QX9MPA');
    expect(q('voucher-state')?.textContent?.trim()).toBe('Revoked');
    expect(q('revoke-voucher')).toBeNull();
  });

  it('shows a used voucher without a link', async () => {
    const { q, root } = await mount(
      fakeApi(async () =>
        discounts({
          voucher: { month: '2026-11', state: 'used', id: 'V7K2QX9MPA' },
          codes: [],
        }),
      ),
    );
    expect(q('voucher-state')?.textContent?.trim()).toBe('Used');
    expect(q('voucher-state')?.getAttribute('color')).toBe('medium');
    expect(root.querySelector('amastage-copy-link')).toBeNull();
  });

  it('creates a code with a valid source tag, then links it as /studio?code=', async () => {
    const api = fakeApi(async () => discounts());
    const { fixture, root, q } = await mount(api);
    const source = q('code-source') as HTMLElement;
    const type = async (value: string) => {
      source.dispatchEvent(new CustomEvent('ionInput', { detail: { value } }));
      await settle(fixture);
    };
    expect(q('create-code')?.disabled).toBe(true);
    await type('Bad Tag');
    expect(q('source-hint')).not.toBeNull();
    expect(q('create-code')?.disabled).toBe(true);
    await type('newsletter');
    expect(q('source-hint')).toBeNull();
    q('create-code')?.click();
    await settle(fixture);
    expect(api.createCode).toHaveBeenCalledWith('newsletter');
    const rows = root.querySelectorAll('[data-test="code"]');
    expect(rows).toHaveLength(2);
    expect(rows[0].textContent).toContain('newsletter · BSK7QX2P');
    const component = fixture.componentInstance as unknown as {
      linkOf(kind: string, id: string): string;
      createCode(): Promise<void>;
    };
    expect(component.linkOf('code', 'BSK7QX2P')).toMatch(
      /\/studio\?code=BSK7QX2P$/,
    );
    // An invalid source never reaches the server.
    await type('');
    await component.createCode();
    expect(api.createCode).toHaveBeenCalledTimes(1);
  });

  it('revokes a code', async () => {
    const api = fakeApi(async () => discounts());
    const { fixture, q, text } = await mount(api);
    q('revoke-code')?.click();
    await settle(fixture);
    expect(api.revoke).toHaveBeenCalledWith('ASK7QX2P');
    expect(q('revoke-code')).toBeNull();
    expect(text()).toContain('Revoked');
  });

  it('says why an action failed, and blocks a second one meanwhile', async () => {
    const api = fakeApi(async () => discounts());
    api.revoke.mockRejectedValueOnce(new HttpErrorResponse({ status: 409 }));
    const { fixture, q } = await mount(api);
    q('revoke-code')?.click();
    await settle(fixture);
    // A code's conflict is not the voucher's.
    expect(q('discounts-error')?.textContent).toContain(
      'The code could not be revoked. Try again.',
    );
    api.createVoucher.mockRejectedValueOnce(new Error('offline'));
    q('create-voucher')?.click();
    await settle(fixture);
    expect(q('discounts-error')?.textContent).toContain(
      'The voucher could not be created. Try again.',
    );
    let release!: () => void;
    api.revoke.mockImplementationOnce(
      () => new Promise<void>((r) => (release = r)),
    );
    const c = fixture.componentInstance as unknown as {
      revoke(id: string): Promise<void>;
      revokeVoucher(v: { id?: string }): Promise<void>;
    };
    const first = c.revoke('ASK7QX2P');
    await c.revoke('ASK7QX2P'); // busy: ignored
    expect(api.revoke).toHaveBeenCalledTimes(2);
    release();
    await first;
    await c.revokeVoucher({}); // no voucher ID: nothing to revoke
    expect(api.revoke).toHaveBeenCalledTimes(2);
  });

  it('reloads the voucher a conflicting revoke left as it was', async () => {
    let state: 'left' | 'used' = 'left';
    const api = fakeApi(async () =>
      discounts({ voucher: { month: '2026-11', state, id: 'V7K2QX9MPA' } }),
    );
    api.revoke.mockImplementationOnce(async () => {
      state = 'used';
      throw new HttpErrorResponse({ status: 409 });
    });
    const { fixture, q } = await mount(api);
    q('revoke-voucher')?.click();
    await settle(fixture);
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(q('discounts-error')?.textContent).toContain(
      'This voucher is used or held by a checkout.',
    );
    expect(q('revoke-voucher')).toBeNull(); // a used voucher can not be revoked
  });

  it('loads for the signed-in account, again when it changes', async () => {
    const user = new BehaviorSubject<
      { uid: string; isAnonymous?: boolean } | null | undefined
    >(undefined);
    const api = fakeApi(async () => discounts());
    TestBed.configureTestingModule({
      imports: [StudioDiscountsComponent],
      providers: [
        { provide: AMASTAGE_STUDIO_DISCOUNTS_API, useValue: api },
        { provide: SneatAuthStateService, useValue: { authUser: user } },
      ],
    });
    const fixture = TestBed.createComponent(StudioDiscountsComponent);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    expect(api.list).not.toHaveBeenCalled(); // restoring sign-in: nothing yet
    expect(root.querySelector('[data-test="studio-discounts"]')).toBeNull();
    user.next({ uid: 'uA' });
    await settle(fixture);
    expect(api.list).toHaveBeenCalledTimes(1);
    expect(root.querySelectorAll('[data-test="code"]')).toHaveLength(1);
    user.next({ uid: 'uA' }); // the same account: no reload
    user.next({ uid: 'uB' });
    await settle(fixture);
    expect(api.list).toHaveBeenCalledTimes(2);
    // An older account's late answer is dropped.
    let answer!: (d: StudioDiscounts) => void;
    api.list.mockImplementationOnce(
      () => new Promise<StudioDiscounts>((r) => (answer = r)),
    );
    user.next({ uid: 'uC' });
    user.next({ uid: 'guest', isAnonymous: true });
    answer(discounts({ codes: [] }));
    await settle(fixture);
    expect(root.querySelector('[data-test="studio-discounts"]')).toBeNull();
    // A late failure of an older load is dropped too.
    let fail!: (e: unknown) => void;
    api.list.mockImplementationOnce(
      () => new Promise<StudioDiscounts>((_, r) => (fail = r)),
    );
    user.next({ uid: 'uD' });
    user.next(null);
    fail(new HttpErrorResponse({ status: 500 }));
    await settle(fixture);
    expect(root.querySelector('[data-test="discounts-failed"]')).toBeNull();
  });

  it('hides itself when the server has no discounts, and retries a failure', async () => {
    const off = await mount(
      fakeApi(async () => {
        throw new HttpErrorResponse({ status: 404 });
      }),
    );
    expect(off.q('studio-discounts')).toBeNull();
    TestBed.resetTestingModule();
    let fail = true;
    const api = fakeApi(async () => {
      if (fail) throw new HttpErrorResponse({ status: 500 });
      return discounts();
    });
    const { fixture, q, root } = await mount(api);
    expect(q('discounts-failed')).not.toBeNull();
    fail = false;
    (q('discounts-failed')?.querySelector('ion-button') as HTMLElement).click();
    await settle(fixture);
    expect(root.querySelectorAll('[data-test="code"]')).toHaveLength(1);
  });
});

describe('SneatStudioDiscountsApi (contract goldens)', () => {
  it('calls the four Studio routes', async () => {
    const calls: { method: string; path: string; body?: unknown }[] = [];
    const answers: Record<string, unknown> = {
      'amastage/list_discounts': golden('list_discounts'),
      'amastage/create_voucher': golden('create_voucher'),
      'amastage/create_discount_code': golden('create_discount_code'),
      'amastage/revoke_discount': golden('revoke_discount'),
    };
    TestBed.configureTestingModule({
      providers: [
        {
          provide: SneatApiService,
          useValue: {
            get: (path: string) => {
              calls.push({ method: 'get', path });
              return of(answers[path]);
            },
            post: (path: string, body: unknown) => {
              calls.push({ method: 'post', path, body });
              return of(answers[path]);
            },
          },
        },
      ],
    });
    const api = TestBed.inject(AMASTAGE_STUDIO_DISCOUNTS_API);
    expect(api).toBeInstanceOf(SneatStudioDiscountsApi);
    const list = await api.list();
    expect(list.voucher.state).toBe('left');
    expect(list.codes[0]).toEqual(
      expect.objectContaining({
        source: 'youtube',
        acceptedCount: 3,
        reservedCount: 1,
      }),
    );
    expect((await api.createVoucher()).month).toBeTruthy();
    expect((await api.createCode('youtube')).source).toBe('youtube');
    await api.revoke('ABCDEFGH');
    expect(calls).toEqual([
      { method: 'get', path: 'amastage/list_discounts' },
      { method: 'post', path: 'amastage/create_voucher', body: {} },
      {
        method: 'post',
        path: 'amastage/create_discount_code',
        body: { source: 'youtube' },
      },
      {
        method: 'post',
        path: 'amastage/revoke_discount',
        body: { id: 'ABCDEFGH' },
      },
    ]);
  });
});
