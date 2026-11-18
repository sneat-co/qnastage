import { HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import type { CheckoutPlan } from '../checkout/checkout-selection';

export type PurchasePlan = Exclude<CheckoutPlan, 'single'>;
export const planNames: Record<PurchasePlan, string> = {
  pack5: 'Five-show pack',
  pack10: 'Ten-show pack',
  weekly: 'Weekly plan',
  monthly: 'Monthly plan',
};

export interface ShowPurchase {
  purchaseID: string;
  plan: PurchasePlan;
  tier: string;
  available: number;
  reserved: number;
  delivered: number;
  renewing: boolean;
  periodEnd: string;
  closed: boolean;
  expired: boolean;
  restricted?: boolean;
  refundEstimateCents?: number;
  pendingReturn?: ReturnQuote;
  scheduledGrants?: readonly string[];
}

export type BillingSubscription = Pick<
  ShowPurchase,
  'purchaseID' | 'plan' | 'renewing' | 'periodEnd'
>;

export interface ReturnQuote {
  refundCents: number;
  remaining: number;
  revision: string;
}

export function hostedCheckoutURL(value: string): string {
  const url = new URL(value);
  if (
    url.origin !== 'https://checkout.stripe.com' ||
    url.username ||
    url.password
  ) {
    throw new Error('Invalid hosted checkout');
  }
  return url.href;
}

@Injectable({ providedIn: 'root' })
export class PurchaseApi {
  private readonly api = inject(SneatApiService);

  list(spaceID: string) {
    return firstValueFrom(
      this.api.get<{ purchases: ShowPurchase[] }>(
        'askstage/show_purchases',
        new HttpParams({ fromObject: { spaceID } }),
      ),
    );
  }

  subscriptions(spaceID: string) {
    return firstValueFrom(
      this.api.get<{ subscriptions: BillingSubscription[] }>(
        'askstage/show_billing_subscriptions',
        new HttpParams({ fromObject: { spaceID } }),
      ),
    );
  }

  checkout(
    spaceID: string,
    requestID: string,
    tier: string,
    plan: PurchasePlan,
  ) {
    return firstValueFrom(
      this.api.post<{ checkoutURL: string }>('askstage/purchase_checkout', {
        spaceID,
        requestID,
        tier,
        plan,
      }),
    );
  }

  quote(spaceID: string, purchaseID: string) {
    return firstValueFrom(
      this.api.post<ReturnQuote>('askstage/quote_show_return', {
        spaceID,
        purchaseID,
      }),
    );
  }

  confirm(
    spaceID: string,
    purchaseID: string,
    requestID: string,
    revision: string,
  ) {
    return firstValueFrom(
      this.api.post<ReturnQuote>('askstage/return_show_purchase', {
        spaceID,
        purchaseID,
        requestID,
        revision,
      }),
    );
  }

  stop(spaceID: string, purchaseID: string, requestID: string) {
    return firstValueFrom(
      this.api.post<{ renewing: false }>('askstage/stop_show_renewal', {
        spaceID,
        purchaseID,
        requestID,
      }),
    );
  }
}
