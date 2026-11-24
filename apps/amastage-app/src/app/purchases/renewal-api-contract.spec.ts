import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of } from 'rxjs';
import { cardFixture } from '../../../test/card-http-fixtures';
import { PurchaseApi } from './purchase-api';

it('reviews a lower renewal price and accepts the exact revision returned by the native route', async () => {
  const post = vi.fn((route: string) =>
    of(cardFixture(route.replace(/^amastage\//, '')).body),
  );
  TestBed.configureTestingModule({
    providers: [PurchaseApi, { provide: SneatApiService, useValue: { post } }],
  });
  const api = TestBed.inject(PurchaseApi);
  const spaceID = 'spacezulu7q';
  const purchaseID = 'in_renewal';
  const quote = await api.reviewRenewal(spaceID, purchaseID);
  expect(post).toHaveBeenCalledExactlyOnceWith('amastage/review_show_renewal', {
    spaceID,
    purchaseID,
  });
  expect(quote.decision).toBe('awaiting_acceptance');
  expect(quote.amountMinor).toBeLessThan(quote.currentAmountMinor);
  const accepted = await api.acceptRenewal(
    spaceID,
    quote.purchaseID,
    quote.revision,
  );
  expect(post).toHaveBeenLastCalledWith('amastage/accept_show_renewal', {
    spaceID,
    purchaseID,
    revision: quote.revision,
  });
  expect(accepted).toEqual({ ...quote, decision: 'accepted' });
});
