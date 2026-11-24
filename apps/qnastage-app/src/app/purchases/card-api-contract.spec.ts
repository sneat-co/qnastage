import { HttpErrorResponse, HttpParams } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of, throwError } from 'rxjs';
import { cardExchanges } from '../../../test/card-http-fixtures';
import { PurchaseApi } from './purchase-api';

describe('signed-in card HTTP contract', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('sends the same methods, locators and JSON that the native Paymentus handler decoded', async () => {
    let name = '';
    function send(method: string, path: string, body?: unknown) {
      const native = cardExchanges().find((x) => x.Name === name);
      if (!native) throw new Error('Missing native exchange: ' + name);
      expect(method).toBe(native.Method);
      expect(path).toBe('qnastage/' + native.Route);
      expect(body).toEqual(native.Request);
      return native.Status === 200
        ? of(native.Response)
        : throwError(
            () =>
              new HttpErrorResponse({
                status: native.Status,
                error: native.Response,
              }),
          );
    }
    TestBed.configureTestingModule({
      providers: [
        {
          provide: SneatApiService,
          useValue: {
            get: (path: string, params?: HttpParams) =>
              send('GET', path + (params ? '?' + params.toString() : '')),
            post: (path: string, body: unknown) => send('POST', path, body),
          },
        },
      ],
    });
    const api = TestBed.inject(PurchaseApi);
    name = 'card_withdrawals';
    expect((await api.withdrawals()).enabled).toBe(true);
    name = 'quote_card_withdrawal_options';
    const options = await api.quoteWithdrawal(1800);
    expect(options.selected).toBeUndefined();
    name = 'quote_card_withdrawal';
    const quoted = await api.quoteWithdrawal(1800, options.options[0].sourceID);
    expect(quoted.selected?.last4).toBe('4242');
    name = 'confirm_card_withdrawal';
    const op = await api.confirmWithdrawal(
      'request_a',
      quoted.amountMinor,
      quoted.selected?.sourceID ?? '',
    );
    expect(op.status).toBe('processing');
    name = 'resume_card_withdrawal';
    expect(
      (await api.resumeWithdrawal('request_a', op.operationID)).status,
    ).toBe('succeeded');
    name = 'card_withdrawal_status';
    expect(
      (await api.withdrawalStatus({ requestID: 'request_a' })).status,
    ).toBe('succeeded');
    name = 'card_withdrawal_status_operation';
    expect(
      (await api.withdrawalStatus({ operationID: op.operationID })).operationID,
    ).toBe(op.operationID);
    name = 'cancel_card_withdrawal';
    expect((await api.cancelWithdrawal(op.operationID)).status).toBe(
      'canceled',
    );
    name = 'card_withdrawal_changed';
    await expect(
      api.confirmWithdrawal('request_a', 1800, 'source_a'),
    ).rejects.toMatchObject({
      status: 409,
      error: { code: 'card_withdrawal_changed' },
    });
    name = 'card_withdrawal_not_found';
    await expect(
      api.withdrawalStatus({ requestID: 'request_a' }),
    ).rejects.toMatchObject({
      status: 404,
      error: { code: 'not_found' },
    });
  });
});
