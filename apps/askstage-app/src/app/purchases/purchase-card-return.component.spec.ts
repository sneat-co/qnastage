import { ComponentFixture, TestBed } from '@angular/core/testing';
import { PurchaseCardReturnComponent } from './purchase-card-return.component';
import {
  PurchaseApi,
  type PurchaseCardQuote,
  type ShowPurchase,
} from './purchase-api';

const pack: ShowPurchase = {
  purchaseID: 'in_pack',
  plan: 'pack5',
  tier: '0',
  available: 2,
  reserved: 0,
  delivered: 3,
  renewing: false,
  periodEnd: '2027-11-01',
  closed: false,
  expired: false,
};
const original = { sourceID: 'payment-a', last4: '4242', maxMinor: 7500 };
const alternate = { sourceID: 'payment-b', last4: '1234', maxMinor: 2800 };
const quote = { revision: '7', remaining: 2, refundCents: 1800 };
function options(source?: string): PurchaseCardQuote {
  const selected = source === alternate.sourceID ? alternate : original;
  return {
    ...quote,
    currency: 'EUR',
    options: [original, alternate],
    selected,
    confirmation: 'signed-' + selected.sourceID,
    operationID: 'return-op',
  };
}
function fixtureApi() {
  return {
    quoteCardReturn: vi.fn<PurchaseApi['quoteCardReturn']>(
      async (_space, _purchase, source) => options(source),
    ),
    confirmCardReturn: vi.fn<PurchaseApi['confirmCardReturn']>(async () => ({
      operationID: 'return-op',
      amountMinor: 1800,
      status: 'reserved',
    })),
    withdrawalStatus: vi.fn<PurchaseApi['withdrawalStatus']>(async () => ({
      operationID: 'return-op',
      amountMinor: 1800,
      status: 'succeeded',
    })),
  };
}
describe('return unused shows to a card', () => {
  let api: ReturnType<typeof fixtureApi>;
  let page: ComponentFixture<PurchaseCardReturnComponent>;
  let current: boolean;
  const text = () => page.nativeElement.textContent as string;
  const button = (label: string) =>
    Array.from(
      (page.nativeElement as HTMLElement).querySelectorAll('button'),
    ).find((b) => b.textContent?.trim() === label);
  function click(label: string) {
    const action = button(label);
    if (!action) throw Error('Missing action: ' + label);
    action.click();
  }
  async function settle() {
    page.detectChanges();
    await page.whenStable();
    page.detectChanges();
  }
  async function open(p: ShowPurchase = pack, user = 'payer') {
    page = TestBed.createComponent(PurchaseCardReturnComponent);
    page.componentRef.setInput('userID', user);
    page.componentRef.setInput('spaceID', 'space');
    page.componentRef.setInput('scopeCurrent', () => current);
    page.componentRef.setInput('purchase', p);
    page.componentRef.setInput('preview', quote);
    await settle();
  }
  beforeEach(() => {
    sessionStorage.clear();
    current = true;
    api = fixtureApi();
    TestBed.configureTestingModule({
      providers: [{ provide: PurchaseApi, useValue: api }],
    });
  });
  afterEach(() => {
    TestBed.resetTestingModule();
  });
  it('shows the exact surrender, amount and selected original card; only explicit confirmation sends', async () => {
    await open();
    expect(text()).toMatch(
      /Return 2 unused shows and refund\s+€18.00 to the card ending in\s+4242/,
    );
    const select = page.nativeElement.querySelector(
      'select',
    ) as HTMLSelectElement;
    select.value = alternate.sourceID;
    select.dispatchEvent(new Event('change'));
    await settle();
    expect(api.quoteCardReturn).toHaveBeenLastCalledWith(
      'space',
      'in_pack',
      alternate.sourceID,
    );
    expect(api.confirmCardReturn).not.toHaveBeenCalled();
    click('Confirm return and card refund');
    await vi.waitFor(() =>
      expect(api.confirmCardReturn).toHaveBeenCalledWith(
        'space',
        'in_pack',
        'signed-payment-b',
      ),
    );
  });
  it('keeps the visible selected option, signed quote and submitted destination together when reads race or fail', async () => {
    await open();
    const select = page.nativeElement.querySelector(
      'select',
    ) as HTMLSelectElement;
    const choose = (value: string) => {
      select.value = value;
      select.dispatchEvent(new Event('change'));
      page.detectChanges();
    };
    const current = () => ({
      source: select.value,
      last4: select.selectedOptions[0].dataset['last4'],
    });
    let finish: (q: PurchaseCardQuote) => void = () => {
      throw Error('Missing pending lookup');
    };
    api.quoteCardReturn.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    choose(alternate.sourceID);
    expect(button('Confirm return and card refund')?.disabled).toBe(true);
    choose(original.sourceID);
    await settle();
    finish(options(alternate.sourceID));
    await settle();
    expect(page.nativeElement.querySelector('select')).toBe(select);
    expect(current()).toEqual({
      source: original.sourceID,
      last4: original.last4,
    });
    expect(text()).toMatch(/to the card ending in\s+4242/);
    api.quoteCardReturn.mockRejectedValueOnce(Error('network'));
    choose(alternate.sourceID);
    await settle();
    expect(button('Confirm return and card refund')?.disabled).toBe(true);
    expect(api.confirmCardReturn).not.toHaveBeenCalled();
    click('Review card option again');
    await settle();
    expect(current()).toEqual({
      source: alternate.sourceID,
      last4: alternate.last4,
    });
    expect(text()).toMatch(/to the card ending in\s+1234/);
    // A stale DOM value cannot dispatch the verified other card.
    select.value = original.sourceID;
    click('Confirm return and card refund');
    await settle();
    expect(api.confirmCardReturn).not.toHaveBeenCalled();
    choose(original.sourceID);
    await settle();
    expect(current().source).toBe(original.sourceID);
    click('Confirm return and card refund');
    await vi.waitFor(() =>
      expect(api.confirmCardReturn).toHaveBeenCalledWith(
        'space',
        'in_pack',
        'signed-payment-a',
      ),
    );
  });
  it('offers a covering card even when another original payment can only cover €5', async () => {
    const small = { sourceID: 'small', last4: '0012', maxMinor: 500 };
    api.quoteCardReturn.mockResolvedValueOnce({
      ...options(),
      options: [small, original, alternate],
    });
    await open();
    const choices = Array.from(
      (page.nativeElement as HTMLElement).querySelectorAll('option'),
      (x) => x.value,
    );
    expect(choices).toEqual([original.sourceID, alternate.sourceID]);
    click('Confirm return and card refund');
    await vi.waitFor(() =>
      expect(api.confirmCardReturn).toHaveBeenCalledWith(
        'space',
        'in_pack',
        'signed-payment-a',
      ),
    );
  });
  it('requires affirmative stopped renewal for a paid period and rejects blocked pack states', async () => {
    for (const p of [
      { ...pack, plan: 'weekly' as const },
      { ...pack, reserved: 1 },
      { ...pack, restricted: true },
      { ...pack, expired: true },
      { ...pack, closed: true },
      { ...pack, pendingReturn: quote },
    ]) {
      await open(p);
      expect(button('Confirm return and card refund')).toBeUndefined();
      page.destroy();
    }
    expect(api.quoteCardReturn).not.toHaveBeenCalled();
    await open({ ...pack, plan: 'weekly', renewalStopped: true });
    expect(button('Confirm return and card refund')).toBeTruthy();
  });
  it('withholds the combined action if the full amount lacks an eligible card or the authoritative quote changed', async () => {
    api.quoteCardReturn.mockResolvedValueOnce({
      ...quote,
      currency: 'EUR',
      options: [],
    });
    await open();
    expect(button('Confirm return and card refund')).toBeUndefined();
    page.destroy();
    api.quoteCardReturn.mockResolvedValueOnce({
      ...options(),
      refundCents: 1700,
    });
    await open();
    expect(text()).toContain('could not be verified');
    expect(button('Confirm return and card refund')).toBeUndefined();
  });
  it('recovers original status after a lost confirmation and reload, including already closed purchases', async () => {
    api.confirmCardReturn.mockRejectedValueOnce(Error('lost response'));
    await open();
    click('Confirm return and card refund');
    await vi.waitFor(() =>
      expect(api.confirmCardReturn).toHaveBeenCalledTimes(1),
    );
    await settle();
    expect(text()).toContain('Check its status');
    page.destroy();
    await open({ ...pack, closed: true }, 'different');
    expect(api.withdrawalStatus).not.toHaveBeenCalled();
    page.destroy();
    await open({ ...pack, closed: true });
    expect(api.withdrawalStatus).toHaveBeenCalledWith({
      operationID: 'return-op',
    });
    expect(text()).toContain('Card refund completed');
    expect(api.confirmCardReturn).toHaveBeenCalledTimes(1);
  });
  it('binds an unconfirmed retry to the exact original amount and card on reload', async () => {
    api.confirmCardReturn.mockRejectedValueOnce(Error('lost'));
    api.withdrawalStatus.mockRejectedValueOnce(Error('unknown'));
    await open();
    const select = page.nativeElement.querySelector(
      'select',
    ) as HTMLSelectElement;
    select.value = alternate.sourceID;
    select.dispatchEvent(new Event('change'));
    await settle();
    click('Confirm return and card refund');
    await vi.waitFor(() =>
      expect(api.confirmCardReturn).toHaveBeenCalledTimes(1),
    );
    page.destroy();
    await open();
    click('Review card option again');
    await vi.waitFor(() =>
      expect(api.quoteCardReturn).toHaveBeenLastCalledWith(
        'space',
        'in_pack',
        alternate.sourceID,
      ),
    );
    await vi.waitFor(() => {
      page.detectChanges();
      expect(button('Confirm return and card refund')).toBeTruthy();
    });
    expect(text()).toContain('1234');
    expect(api.confirmCardReturn).toHaveBeenCalledTimes(1);
  });
  it('cannot submit from a stale signed-in scope', async () => {
    await open();
    current = false;
    click('Confirm return and card refund');
    await settle();
    expect(api.confirmCardReturn).not.toHaveBeenCalled();
  });
});
