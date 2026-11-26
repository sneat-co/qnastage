import type {
  FirstDiscount,
  WithdrawalConsentBody,
} from '@sneat/extension-qnastage';
import { HttpErrorResponse, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import type { CheckoutPlan } from '../checkout/checkout-selection';

export function purchaseErrorCode(err: unknown, code: string, status = 409) {
  return (
    err instanceof HttpErrorResponse &&
    err.status === status &&
    err.error?.error?.code === code
  );
}

export function needsAudienceVerification(err: unknown) {
  return (
    purchaseErrorCode(err, 'purchase_audience_unverified') ||
    purchaseErrorCode(err, 'purchase_audience_unavailable', 503)
  );
}

export type PurchasePlan = Exclude<CheckoutPlan, 'single'>;
export const planNames: Record<PurchasePlan, string> = {
  pack5: 'Five-show pack',
  pack10: 'Ten-show pack',
  pack1: 'One show',
  weekly: 'Weekly host',
  monthly: 'Monthly host',
};

export interface PurchaseChannel {
  platform: string;
  handle: string;
}

export interface VerifiedPurchaseQuote extends PurchaseChannel {
  subscribers: number;
  tier: string;
  amountMinor: number;
  currency: 'EUR';
  plan: PurchasePlan;
  revision: string;
  privatePackOffer?: { id: string; plan: PurchasePlan; paidMinor: number };
  requestID?: string;
  /** The first-purchase discount (amountMinor is the list price), or why none applies. */
  discount?: FirstDiscount;
}

export interface ShowPurchase {
  purchaseID: string;
  plan: PurchasePlan;
  tier: string;
  available: number;
  reserved: number;
  delivered: number;
  renewing: boolean;
  renewalStopped?: boolean;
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
> & {
  renewalDecision?:
    | 'review_due'
    | 'review_unavailable'
    | 'payment_unconfirmed'
    | 'stopped'
    | RenewalQuote['decision'];
};

export interface RenewalQuote {
  purchaseID: string;
  periodStart: string;
  currentAmountMinor: number;
  amountMinor: number;
  currency: 'EUR';
  plan: 'weekly' | 'monthly';
  tier: string;
  decision: 'awaiting_acceptance' | 'unchanged' | 'accepted' | 'authorized';
  revision: string;
}

export interface ReturnQuote {
  refundCents: number;
  remaining: number;
  revision: string;
}

export type WithdrawalStatus =
  'reserved' | 'processing' | 'succeeded' | 'canceled' | 'failed';

export interface CardWithdrawal {
  operationID: string;
  needsReview?: boolean;
  createdAt?: string;
  status: WithdrawalStatus;
  amountMinor: number;
}

export interface WithdrawalSource {
  sourceID: string;
  last4: string;
  maxMinor: number;
}

export interface PurchaseCardQuote extends ReturnQuote {
  currency: 'EUR';
  options: WithdrawalSource[];
  selected?: WithdrawalSource;
  confirmation?: string;
  operationID?: string;
}

export interface WithdrawalQuote {
  amountMinor: number;
  availableMinor: number;
  currency: 'EUR';
  options: WithdrawalSource[];
  selected?: WithdrawalSource;
}

export type WithdrawalWallet =
  | { enabled: false }
  | {
      enabled: true;
      currency: 'EUR';
      availableMinor: number;
      operations: CardWithdrawal[];
    };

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

  withdrawals() {
    return firstValueFrom(
      this.api.get<WithdrawalWallet>('qnastage/card_withdrawals'),
    );
  }

  quoteWithdrawal(amountMinor: number, sourceID?: string) {
    return firstValueFrom(
      this.api.post<WithdrawalQuote>('qnastage/quote_card_withdrawal', {
        amountMinor,
        ...(sourceID ? { sourceID } : {}),
      }),
    );
  }

  confirmWithdrawal(requestID: string, amountMinor: number, sourceID: string) {
    return firstValueFrom(
      this.api.post<CardWithdrawal>('qnastage/confirm_card_withdrawal', {
        requestID,
        amountMinor,
        sourceID,
      }),
    );
  }

  resumeWithdrawal(requestID: string, operationID: string) {
    return firstValueFrom(
      this.api.post<CardWithdrawal>('qnastage/confirm_card_withdrawal', {
        requestID,
        operationID,
      }),
    );
  }

  withdrawalStatus(key: { operationID: string } | { requestID: string }) {
    return firstValueFrom(
      this.api.get<CardWithdrawal>(
        'qnastage/card_withdrawal_status',
        new HttpParams({ fromObject: key }),
      ),
    );
  }

  cancelWithdrawal(operationID: string) {
    return firstValueFrom(
      this.api.post<CardWithdrawal>('qnastage/cancel_card_withdrawal', {
        operationID,
      }),
    );
  }

  quoteCardReturn(spaceID: string, purchaseID: string, sourceID?: string) {
    return firstValueFrom(
      this.api.post<PurchaseCardQuote>('qnastage/quote_purchase_card_return', {
        spaceID,
        purchaseID,
        ...(sourceID ? { sourceID } : {}),
      }),
    );
  }

  confirmCardReturn(spaceID: string, purchaseID: string, confirmation: string) {
    return firstValueFrom(
      this.api.post<CardWithdrawal>('qnastage/confirm_purchase_card_return', {
        spaceID,
        purchaseID,
        confirmation,
      }),
    );
  }

  list(spaceID: string) {
    return firstValueFrom(
      this.api.get<{
        purchases: ShowPurchase[];
        immediateCardReturns?: boolean;
        checkoutObservation?: boolean;
      }>(
        'qnastage/show_purchases',
        new HttpParams({ fromObject: { spaceID } }),
      ),
    );
  }

  subscriptions(spaceID: string) {
    return firstValueFrom(
      this.api.get<{ subscriptions: BillingSubscription[] }>(
        'qnastage/show_billing_subscriptions',
        new HttpParams({ fromObject: { spaceID } }),
      ),
    );
  }

  quoteCheckout(
    spaceID: string,
    channel: PurchaseChannel,
    plan: PurchasePlan,
    requestID: string,
    discountCodes: readonly string[] = [],
    packOffer?: string,
  ) {
    return firstValueFrom(
      this.api.post<VerifiedPurchaseQuote>('qnastage/quote_purchase_checkout', {
        requestID,
        spaceID,
        channel,
        plan,
        ...(packOffer ? { packOffer } : {}),
        ...(discountCodes.length ? { discountCodes } : {}),
      }),
    );
  }

  observeCheckout(
    spaceID: string,
    requestID: string,
    channel: PurchaseChannel,
    plan: PurchasePlan,
    revision: string,
  ) {
    return firstValueFrom(
      this.api.post<{ state: string }>('qnastage/observe_purchase_checkout', {
        spaceID,
        requestID,
        channel,
        plan,
        revision,
      }),
    );
  }

  checkout(
    spaceID: string,
    requestID: string,
    channel: PurchaseChannel,
    plan: PurchasePlan,
    revision: string,
    /** The payer's ticked withdrawal-right line (verified-plan-checkout). */
    consent: WithdrawalConsentBody,
  ) {
    return firstValueFrom(
      this.api.post<{ checkoutURL: string }>('qnastage/purchase_checkout', {
        spaceID,
        requestID,
        channel,
        plan,
        revision,
        consent,
      }),
    );
  }

  reviewRenewal(spaceID: string, purchaseID: string) {
    return firstValueFrom(
      this.api.post<RenewalQuote>('qnastage/review_show_renewal', {
        spaceID,
        purchaseID,
      }),
    );
  }

  acceptRenewal(spaceID: string, purchaseID: string, revision: string) {
    return firstValueFrom(
      this.api.post<RenewalQuote>('qnastage/accept_show_renewal', {
        spaceID,
        purchaseID,
        revision,
      }),
    );
  }

  quote(spaceID: string, purchaseID: string) {
    return firstValueFrom(
      this.api.post<ReturnQuote>('qnastage/quote_show_return', {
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
      this.api.post<ReturnQuote>('qnastage/return_show_purchase', {
        spaceID,
        purchaseID,
        requestID,
        revision,
      }),
    );
  }

  stop(spaceID: string, purchaseID: string, requestID: string) {
    return firstValueFrom(
      this.api.post<{ renewing: false }>('qnastage/stop_show_renewal', {
        spaceID,
        purchaseID,
        requestID,
      }),
    );
  }
}
