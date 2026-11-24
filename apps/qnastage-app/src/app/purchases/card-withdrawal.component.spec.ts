import { HttpErrorResponse } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { QNASTAGE_SUPPORT_EMAIL } from '@sneat/extension-qnastage';
import { CardWithdrawalComponent } from './card-withdrawal.component';
import {
  PurchaseApi,
  type CardWithdrawal,
  type WithdrawalQuote,
  type WithdrawalWallet,
} from './purchase-api';

import { cardFixture } from '../../../test/card-http-fixtures';

const enabledWallet = cardFixture('card_withdrawals').body as Extract<
  WithdrawalWallet,
  { enabled: true }
>;
const op = cardFixture('confirm_card_withdrawal').body as CardWithdrawal;
const quote = cardFixture('quote_card_withdrawal').body as WithdrawalQuote;
const card = quote.options[0];
const wallet = (
  operations: CardWithdrawal[] = [],
  availableMinor = enabledWallet.availableMinor,
): WithdrawalWallet => ({ ...enabledWallet, operations, availableMinor });

function withdrawalError({ status, body }: { status: number; body: unknown }) {
  return new HttpErrorResponse({ status, error: body });
}

function fixtureApi() {
  return {
    withdrawals: vi.fn<PurchaseApi['withdrawals']>(async () => wallet()),
    quoteWithdrawal: vi.fn<PurchaseApi['quoteWithdrawal']>(async () => quote),
    confirmWithdrawal: vi.fn<PurchaseApi['confirmWithdrawal']>(async () => op),
    resumeWithdrawal: vi.fn<PurchaseApi['resumeWithdrawal']>(async () => ({
      ...op,
      status: 'succeeded',
    })),
    withdrawalStatus: vi.fn<PurchaseApi['withdrawalStatus']>(
      async () => cardFixture('card_withdrawal_status').body as CardWithdrawal,
    ),
    cancelWithdrawal: vi.fn<PurchaseApi['cancelWithdrawal']>(
      async () => cardFixture('cancel_card_withdrawal').body as CardWithdrawal,
    ),
  };
}

describe('signed-in TEST card withdrawal', () => {
  let api: ReturnType<typeof fixtureApi>;
  let page: ComponentFixture<CardWithdrawalComponent>;

  async function open(user = 'payer') {
    page = TestBed.createComponent(CardWithdrawalComponent);
    page.componentRef.setInput('payer', user);
    await settle();
  }
  async function settle() {
    page.detectChanges();
    await page.whenStable();
    await new Promise((resolve) => setTimeout(resolve, 0));
    page.detectChanges();
  }
  const dom = () => page.nativeElement as HTMLElement;
  function click(name: string) {
    const button = Array.from(dom().querySelectorAll('button')).find(
      (b) => b.textContent.trim() === name,
    );
    if (!button) throw new Error('Missing button ' + name);
    button.click();
  }
  function amount(value: string) {
    const input = dom().querySelector('input');
    if (!input) throw new Error('Missing amount');
    input.value = value;
    input.dispatchEvent(new Event('input'));
    page.detectChanges();
  }
  async function review() {
    amount('18.00');
    click('Review withdrawal');
    await settle();
    await vi.waitFor(() => {
      page.detectChanges();
      expect(dom().textContent).not.toContain('Checking withdrawal…');
    });
  }

  beforeEach(() => {
    sessionStorage.clear();
    api = fixtureApi();
    TestBed.configureTestingModule({
      providers: [
        { provide: PurchaseApi, useValue: api },
        { provide: QNASTAGE_SUPPORT_EMAIL, useValue: 'support@example.test' },
      ],
    });
  });
  afterEach(() => TestBed.resetTestingModule());

  it('hides the panel on a disabled or unavailable backend', async () => {
    api.withdrawals
      .mockResolvedValueOnce(
        cardFixture('card_withdrawals_disabled').body as WithdrawalWallet,
      )
      .mockRejectedValueOnce(
        withdrawalError(cardFixture('card_withdrawal_unavailable')),
      );
    await open();
    expect(dom().querySelector('section')).toBeNull();
    page.destroy();
    await open();
    expect(dom().querySelector('section')).toBeNull();
  });

  it('renders the enabled wallet and dated operation returned by the authenticated route', async () => {
    api.withdrawals.mockResolvedValueOnce(enabledWallet);
    await open();
    expect(dom().textContent).toContain('€18.00');
    expect(dom().textContent).toContain('Processing');
    expect(dom().querySelector('time')?.dateTime).toBe(op.createdAt);
    expect(dom().querySelector('a[href^="mailto:"]')).toBeNull();
  });

  it('lets the payer contact support with the original unresolved withdrawal reference', async () => {
    api.withdrawals.mockResolvedValueOnce(
      wallet([{ ...op, needsReview: true }], 0),
    );
    await open();
    expect(dom().textContent).toContain('still needs confirmation');
    expect(dom().querySelector('details code')?.textContent).toBe(
      op.operationID,
    );
    expect(dom().querySelector('a')?.getAttribute('href')).toBe(
      'mailto:support@example.test?subject=Card%20withdrawal%20' +
        encodeURIComponent(op.operationID),
    );
    expect(dom().textContent).not.toContain('Cancel withdrawal');
  });

  it('requires an exact amount and verified masked original before confirming', async () => {
    await open();
    amount('18.001');
    click('Review withdrawal');
    await settle();
    expect(api.quoteWithdrawal).not.toHaveBeenCalled();
    api.quoteWithdrawal.mockResolvedValueOnce({
      ...quote,
      selected: { ...card, last4: '4242424242424242' },
    });
    await review();
    expect(dom().textContent).not.toContain('4242424242424242');
    expect(dom().textContent).not.toContain('Confirm withdrawal');
    await review();
    expect(dom().textContent).toContain('4242');
    api.withdrawals.mockResolvedValueOnce(wallet([op], 0));
    click('Confirm withdrawal');
    click('Confirm withdrawal');
    await vi.waitFor(() =>
      expect(api.confirmWithdrawal).toHaveBeenCalledTimes(1),
    );
    await settle();
    expect(api.confirmWithdrawal).toHaveBeenCalledTimes(1);
    expect(api.confirmWithdrawal).toHaveBeenCalledWith(
      expect.any(String),
      1800,
      'source_a',
    );
    expect(dom().textContent).toContain('Processing');
    expect(dom().querySelector('time')?.getAttribute('datetime')).toBe(
      op.createdAt,
    );
    expect(dom().textContent).not.toContain('Cancel withdrawal');
  });

  it('recovers a lost confirmation after reload without a duplicate debit', async () => {
    await open();
    await review();
    api.confirmWithdrawal.mockRejectedValueOnce(new Error('lost response'));
    click('Confirm withdrawal');
    await vi.waitFor(() =>
      expect(api.confirmWithdrawal).toHaveBeenCalledTimes(1),
    );
    await settle();
    const id = api.confirmWithdrawal.mock.calls[0][0];
    expect(dom().textContent).toContain('Check original request');
    page.destroy();
    api.withdrawals.mockResolvedValue(wallet([op], 0));
    await open();
    expect(api.withdrawalStatus).toHaveBeenCalledWith({ requestID: id });
    expect(api.confirmWithdrawal).toHaveBeenCalledTimes(1);
    expect(dom().textContent).toContain('Processing');
    expect(sessionStorage.getItem('qnastage:card-withdrawal:payer')).toBeNull();
  });

  it('reuses the original ID on a user-confirmed retry after an absent request', async () => {
    await open();
    await review();
    api.confirmWithdrawal.mockRejectedValueOnce(new Error());
    click('Confirm withdrawal');
    await vi.waitFor(() =>
      expect(api.confirmWithdrawal).toHaveBeenCalledTimes(1),
    );
    await settle();
    const id = api.confirmWithdrawal.mock.calls[0][0];
    api.withdrawalStatus.mockRejectedValueOnce(
      withdrawalError(cardFixture('card_withdrawal_not_found')),
    );
    click('Check original request');
    await settle();
    expect(dom().textContent).toContain('No withdrawal was recorded');
    await review();
    click('Confirm withdrawal');
    await vi.waitFor(() =>
      expect(api.confirmWithdrawal).toHaveBeenCalledTimes(2),
    );
    await settle();
    expect(api.confirmWithdrawal.mock.calls[1][0]).toBe(id);
  });

  it('refreshes reserved, canceled, successful and later reversed operations', async () => {
    const reserved: CardWithdrawal = { ...op, status: 'reserved' };
    const canceled: CardWithdrawal = { ...op, status: 'canceled' };
    api.withdrawals
      .mockResolvedValueOnce(wallet([reserved], 0))
      .mockResolvedValueOnce(wallet([canceled], 1800));
    await open();
    click('Cancel withdrawal');
    await settle();
    expect(api.cancelWithdrawal).toHaveBeenCalledWith('operation_a');
    expect(dom().textContent).toContain('Canceled before sending');
    expect(dom().textContent).toContain('€18.00');
    api.withdrawals.mockResolvedValueOnce(
      wallet([{ ...op, status: 'succeeded' }], 0),
    );
    click('Refresh balance');
    await settle();
    expect(dom().textContent).toContain('Sent to your card');
    api.withdrawalStatus.mockResolvedValueOnce({ ...op, status: 'failed' });
    api.withdrawals.mockResolvedValueOnce(
      wallet([{ ...op, status: 'failed' }], 1800),
    );
    click('Check status');
    await settle();
    expect(dom().textContent).toContain('Failed or reversed');
  });

  it('withdraws an old quote after a newer €5 balance and refuses €18', async () => {
    await open();
    await review();
    api.withdrawals.mockResolvedValueOnce(wallet([], 500));
    click('Refresh balance');
    await settle();
    expect(dom().textContent).not.toContain('Confirm withdrawal');
    expect(dom().textContent).toContain('€5.00');
    amount('18');
    click('Review withdrawal');
    await settle();
    expect(api.quoteWithdrawal).toHaveBeenCalledTimes(1);
    expect(api.confirmWithdrawal).not.toHaveBeenCalled();
  });

  it('ignores a quote which returns after the purchase page refreshes the wallet', async () => {
    await open();
    let finish!: (q: WithdrawalQuote) => void;
    api.quoteWithdrawal.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    amount('18');
    click('Review withdrawal');
    await settle();
    api.withdrawals.mockResolvedValueOnce(wallet([], 500));
    await page.componentInstance.refresh();
    finish(quote);
    await settle();
    expect(dom().textContent).toContain('€5.00');
    expect(dom().textContent).not.toContain('Confirm withdrawal');
  });

  it('keeps an ambiguous retry bound to the first source and amount after reload and 404', async () => {
    await open();
    await review();
    api.confirmWithdrawal.mockRejectedValueOnce(
      new Error('unacknowledged original'),
    );
    click('Confirm withdrawal');
    await vi.waitFor(() =>
      expect(api.confirmWithdrawal).toHaveBeenCalledTimes(1),
    );
    await settle();
    const id = api.confirmWithdrawal.mock.calls[0][0];
    page.destroy();
    api.withdrawalStatus.mockRejectedValueOnce(
      withdrawalError(cardFixture('card_withdrawal_not_found')),
    );
    await open();
    const other = { ...card, sourceID: 'second_source', last4: '4444' };
    api.quoteWithdrawal.mockResolvedValueOnce({
      ...quote,
      options: [other, card],
      selected: other,
    });
    await review();
    expect(dom().textContent).toContain('Only its original amount and card');
    expect(dom().textContent).not.toContain('Confirm withdrawal');
    click('Change amount');
    await settle();
    api.quoteWithdrawal.mockResolvedValueOnce({ ...quote, amountMinor: 1000 });
    amount('10');
    click('Review withdrawal');
    // The saved request is bound with WebCrypto, outside Angular's tracked
    // work. Wait for this quote's completed render before checking recovery.
    await vi.waitFor(() => {
      page.detectChanges();
      expect(dom().textContent).toContain('Withdraw €10.00');
      const recover = Array.from(dom().querySelectorAll('button')).find(
        (button) => button.textContent.trim() === 'Check original request',
      );
      expect(recover?.disabled).toBe(false);
    });
    expect(dom().textContent).not.toContain('Confirm withdrawal');
    // The original request arrives after the negative lookup.
    api.withdrawals.mockResolvedValueOnce(wallet([op], 0));
    click('Check original request');
    await settle();
    expect(api.withdrawalStatus).toHaveBeenLastCalledWith({ requestID: id });
    expect(api.confirmWithdrawal).toHaveBeenCalledTimes(1);
    expect(dom().textContent).toContain('Processing');
    expect(dom().textContent).toContain('€18.00');
  });

  it('does not read another payer’s pending operation after an account switch', async () => {
    sessionStorage.setItem('qnastage:card-withdrawal:other', 'original_other');
    await open();
    expect(api.withdrawalStatus).not.toHaveBeenCalled();
    expect(sessionStorage.getItem('qnastage:card-withdrawal:other')).toBe(
      'original_other',
    );
  });
  it('recovers the original standalone operation and explicitly retries it after reload', async () => {
    const processing: CardWithdrawal = { ...op, status: 'processing' };
    const key = 'qnastage:card-withdrawal:payer';
    sessionStorage.setItem(key, 'original_request.confirmed_proof');
    api.withdrawalStatus.mockResolvedValue(processing);
    api.withdrawals.mockResolvedValue(wallet([processing], 0));
    await open();
    expect(api.withdrawalStatus).toHaveBeenCalledWith({
      requestID: 'original_request',
    });
    expect(api.resumeWithdrawal).not.toHaveBeenCalled();
    page.destroy();
    await open();
    click('Retry original withdrawal');
    await settle();
    expect(api.resumeWithdrawal).toHaveBeenCalledWith(
      'original_request',
      processing.operationID,
    );
    expect(api.confirmWithdrawal).not.toHaveBeenCalled();
    expect(
      sessionStorage.getItem(key + '.' + processing.operationID),
    ).toBeNull();
  });
  it('offers only status or cancellation when the browser has no original standalone request', async () => {
    api.withdrawals.mockResolvedValue(
      wallet([{ ...op, status: 'processing' }], 0),
    );
    await open();
    expect(dom().textContent).not.toContain('Retry original withdrawal');
    expect(api.resumeWithdrawal).not.toHaveBeenCalled();
  });
});
