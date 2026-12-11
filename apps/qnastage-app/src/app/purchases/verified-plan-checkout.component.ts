import { CurrencyPipe, DecimalPipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  computed,
  inject,
  input,
  signal,
  resource,
} from '@angular/core';
import {
  QNASTAGE_PLANNING_API,
  QnastageDiscountLinks,
  WithdrawalConsentComponent,
  withdrawalConsentBody,
  appliedDiscount,
  discountReasonText,
  paidCentsOf,
  paidShowAudienceBracket,
} from '@sneat/extension-qnastage';
import { hostingPack, showsPerPlan } from '../checkout/checkout-selection';
import {
  hostedCheckoutURL,
  planNames,
  needsAudienceVerification,
  purchaseErrorCode,
  PurchaseApi,
  type PurchaseChannel,
  type PurchasePlan,
  type VerifiedPurchaseQuote,
} from './purchase-api';

@Component({
  selector: 'qnastage-verified-plan-checkout',
  imports: [CurrencyPipe, DecimalPipe, WithdrawalConsentComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './verified-plan-checkout.component.html',
  styles: `
    section {
      border-block-start: 1px solid var(--ion-color-light-shade);
      padding-block: 0.75rem;
    }
    label,
    input,
    select {
      display: block;
    }
    input,
    select {
      box-sizing: border-box;
      width: 100%;
      max-width: 26rem;
    }
    input,
    select,
    button {
      min-height: 44px;
      font: inherit;
      padding: 0.45rem 0.7rem;
      margin: 0.3rem 0 0.8rem;
    }
    button {
      border-radius: 0.45rem;
    }
    .confirm {
      background: var(--ion-color-primary);
      color: var(--ion-color-primary-contrast);
    }
    .confirm:disabled {
      opacity: 0.5;
      cursor: not-allowed;
    }
    dd {
      margin-inline-start: 0;
      margin-block-end: 0.6rem;
      font-weight: 600;
      overflow-wrap: anywhere;
    }
  `,
})
export class VerifiedPlanCheckoutComponent {
  readonly scope = input.required<{
    spaceID: string;
    userID: string;
    plan: PurchasePlan;
    packOffer?: string;
    current: () => boolean;
  }>();
  readonly observeOnly = input(false);
  private readonly api = inject(PurchaseApi);
  private readonly destroy = inject(DestroyRef);
  protected readonly names = planNames;
  protected readonly pack = computed(() => hostingPack(this.scope().plan));
  protected readonly units = computed(
    () =>
      this.pack()?.units ??
      showsPerPlan[this.scope().plan as keyof typeof showsPerPlan],
  );
  private readonly planning = inject(QNASTAGE_PLANNING_API);
  private readonly discountLinks = inject(QnastageDiscountLinks);
  protected readonly applied = appliedDiscount;
  protected readonly reasonText = discountReasonText;
  /** The pack's paid amount: its list price less an applied discount. */
  protected readonly paidOf = (q: VerifiedPurchaseQuote) =>
    q.privatePackOffer?.paidMinor ?? paidCentsOf(q.discount, q.amountMinor);
  protected readonly showDrafts = signal(false);
  protected readonly drafts = resource({
    params: () => (this.showDrafts() ? this.scope() : undefined),
    loader: async ({ params }) =>
      (await this.planning.planningShows(params.spaceID)).filter(
        (show) =>
          show.spaceID === params.spaceID &&
          show.state === 'planning' &&
          show.level.kind === 'video' &&
          show.channel?.platform.trim() &&
          show.channel.handle.trim(),
      ),
  });
  protected chooseDraft(id: string) {
    const draft = this.drafts.hasValue()
      ? this.drafts.value().find((d) => d.id === id)
      : undefined;
    const channel = draft?.channel;
    if (!channel) return;
    this.edit(
      'platform',
      channel.platform.toLowerCase() === 'youtube' ? 'youtube' : 'other',
    );
    this.edit('otherPlatform', channel.platform);
    this.edit('handle', channel.handle);
    this.showDrafts.set(false);
  }
  protected readonly platform = signal('youtube');
  protected readonly otherPlatform = signal('');
  protected readonly handle = signal('');
  protected readonly busy = signal(false);
  protected readonly verified = signal<VerifiedPurchaseQuote | undefined>(
    undefined,
  );
  /** The withdrawal-right line; cleared whenever the reviewed quote changes. */
  protected readonly withdrawal = signal(false);
  protected readonly manual = signal(false);
  protected readonly message = signal('');
  private generation = 0;
  private reviewedRequestID?: string;
  protected readonly locator = computed<PurchaseChannel>(() => ({
    platform: (this.platform() === 'other'
      ? this.otherPlatform()
      : this.platform()
    )
      .trim()
      .toLowerCase(),
    handle: this.handle().trim(),
  }));
  protected edit(
    field: 'platform' | 'otherPlatform' | 'handle',
    value: string,
  ) {
    this[field].set(value);
    this.generation++;
    this.verified.set(undefined);
    this.withdrawal.set(false);
    this.manual.set(false);
    this.message.set('');
    this.busy.set(false);
  }
  protected readonly audienceBracket = paidShowAudienceBracket;
  private current(generation: number) {
    return (
      !this.destroy.destroyed &&
      generation === this.generation &&
      this.scope().current()
    );
  }
  private accept(q: VerifiedPurchaseQuote): boolean {
    const pack = this.pack();
    return (
      !!q &&
      q.platform === this.locator().platform &&
      typeof q.handle === 'string' &&
      !!q.handle.trim() &&
      Number.isSafeInteger(q.subscribers) &&
      q.subscribers >= 0 &&
      (pack
        ? q.tier === '' &&
          q.amountMinor === pack.offer.pricesMinor.EUR[pack.plan]
        : !!this.audienceBracket(q.tier)) &&
      Number.isSafeInteger(q.amountMinor) &&
      q.amountMinor > 0 &&
      q.currency === 'EUR' &&
      q.plan === this.scope().plan &&
      typeof q.revision === 'string' &&
      !!q.revision.trim() &&
      this.acceptPrivatePackOffer(q)
    );
  }
  private acceptPrivatePackOffer(q: VerifiedPurchaseQuote): boolean {
    const expected = this.scope().packOffer;
    const offer = q.privatePackOffer;
    if (!expected) return !offer;
    return (
      !!offer &&
      offer.id === expected &&
      offer.plan === q.plan &&
      typeof q.requestID === 'string' &&
      /^[0-9a-f-]{36}$/.test(q.requestID) &&
      !q.discount &&
      Number.isSafeInteger(offer.paidMinor) &&
      offer.paidMinor >= 50 &&
      offer.paidMinor < q.amountMinor
    );
  }

  private async attemptKey(
    userID: string,
    spaceID: string,
    plan: PurchasePlan,
    channel: PurchaseChannel,
  ) {
    const fingerprint = JSON.stringify([
      userID,
      spaceID,
      plan,
      channel.platform,
      channel.handle,
      ...(this.scope().packOffer ? [this.scope().packOffer] : []),
    ]);
    const digest = await crypto.subtle.digest(
      'SHA-256',
      new TextEncoder().encode(fingerprint),
    );
    return (
      'qnastage.plan-checkout.' +
      Array.from(new Uint8Array(digest), (b) =>
        b.toString(16).padStart(2, '0'),
      ).join('')
    );
  }
  private readAttempt(
    key: string,
  ): { id: string; quote: VerifiedPurchaseQuote } | undefined {
    const saved = sessionStorage.getItem(key);
    if (!saved) return undefined;
    const attempt = JSON.parse(saved);
    if (
      !attempt ||
      typeof attempt.id !== 'string' ||
      !attempt.id ||
      !this.accept(attempt.quote)
    ) {
      throw new Error('Unresolved checkout');
    }
    return attempt;
  }
  private showOriginal(id: string, q: VerifiedPurchaseQuote) {
    this.reviewedRequestID = id;
    this.verified.set(q);
    this.withdrawal.set(false);
    this.message.set(
      'Your previous checkout may still be open. Continue to resume the original price and payment.',
    );
  }
  protected async check() {
    const { spaceID, plan } = this.scope();
    const channel = this.locator();
    if (
      this.busy() ||
      !channel.platform ||
      !channel.handle ||
      !this.scope().current()
    )
      return;
    const generation = ++this.generation;
    this.busy.set(true);
    this.message.set('');
    this.manual.set(false);
    this.verified.set(undefined);
    this.withdrawal.set(false);
    try {
      const key = await this.attemptKey(
        this.scope().userID,
        spaceID,
        plan,
        channel,
      );
      if (!this.current(generation)) return;
      const saved = this.readAttempt(key);
      if (this.observeOnly()) {
        const prior = saved;
        if (!prior) {
          this.message.set(
            'No earlier checkout for this plan and channel was saved in this tab.',
          );
          return;
        }
        const result = await this.api.observeCheckout(
          spaceID,
          prior.id,
          channel,
          plan,
          prior.quote.revision,
        );
        if (!this.current(generation)) return;
        const states: Record<string, string> = {
          open: 'The original checkout is still open.',
          pending:
            'The outcome of the original checkout is still unknown. Check again later.',
          completed:
            'Checkout completed. Your purchases show any confirmed payment and available shows.',
          expired: 'The original checkout expired without completion.',
        };
        if (typeof states[result.state] !== 'string')
          throw new Error('Unknown checkout outcome');
        this.message.set(states[result.state]);
        return;
      }
      const original = saved;
      if (original) {
        this.showOriginal(original.id, original.quote);
        return;
      }
      const requestID = crypto.randomUUID();
      // Any plan presents the discount the device holds: the server
      // decides, and says why a plan (a subscription) takes none.
      const packOffer = this.scope().packOffer;
      const codes = packOffer ? [] : this.discountLinks.codes();
      const q = await this.api.quoteCheckout(
        spaceID,
        channel,
        plan,
        requestID,
        codes,
        ...(packOffer ? [packOffer] : []),
      );
      if (!this.current(generation)) return;
      if (!this.accept(q)) throw new Error('Incomplete purchase quote');
      this.reviewedRequestID = q.requestID ?? requestID;
      this.verified.set(q);
      this.withdrawal.set(false);
      // The quote is signed: a discount it proved can never apply is forgotten.
      if (!packOffer) this.discountLinks.settle(codes, q.discount?.reason);
    } catch (err) {
      if (!this.current(generation)) return;
      if (this.observeOnly()) {
        this.message.set(
          'The original checkout could not be checked. You can try again.',
        );
        return;
      }
      if (needsAudienceVerification(err)) this.manual.set(true);
      else if (
        this.scope().packOffer &&
        purchaseErrorCode(err, 'pack_offer_unavailable')
      )
        this.message.set(
          'This offer is unavailable to this account or has already been used.',
        );
      else if (err instanceof HttpErrorResponse && err.status === 400)
        this.message.set(
          'Check the platform and enter a channel handle or channel ID.',
        );
      else
        this.message.set(
          'Your channel and price could not be verified. Please try again.',
        );
    } finally {
      if (this.current(generation)) this.busy.set(false);
    }
  }
  protected async buy() {
    const q = this.verified();
    const reviewedID = this.reviewedRequestID;
    if (
      this.observeOnly() ||
      !q ||
      !reviewedID ||
      !this.withdrawal() ||
      this.busy() ||
      !this.scope().current()
    )
      return;
    const generation = this.generation;
    const { userID, spaceID, plan } = this.scope();
    const channel = this.locator();
    this.busy.set(true);
    this.message.set('');
    try {
      const key = await this.attemptKey(userID, spaceID, plan, channel);
      if (!this.current(generation)) return;
      const original = this.readAttempt(key);
      if (original && original.quote.revision !== q.revision) {
        this.showOriginal(original.id, original.quote);
        return;
      }
      const id = original?.id ?? reviewedID;
      sessionStorage.setItem(key, JSON.stringify({ id, quote: q }));
      try {
        const response = await this.api.checkout(
          spaceID,
          id,
          channel,
          plan,
          q.revision,
          withdrawalConsentBody(),
        );
        if (!this.current(generation)) return;
        window.location.assign(hostedCheckoutURL(response.checkoutURL));
        sessionStorage.removeItem(key);
      } catch (err) {
        if (!this.current(generation)) return;
        const expired = purchaseErrorCode(err, 'checkout_expired_unpaid');
        const needsVerification = needsAudienceVerification(err);
        if (
          expired ||
          purchaseErrorCode(err, 'purchase_quote_changed') ||
          purchaseErrorCode(err, 'purchase_audience_unverified')
        ) {
          sessionStorage.removeItem(key);
          this.verified.set(undefined);
          this.withdrawal.set(false);
          this.manual.set(needsVerification);
          if (!this.manual())
            this.message.set(
              expired
                ? 'Your checkout expired without payment. Verify the price again to start a new checkout.'
                : 'The verified audience or price changed. Verify the price again before continuing.',
            );
          return;
        }
        throw err;
      }
    } catch {
      if (this.current(generation))
        this.message.set(
          'Checkout could not be confirmed. Retry with the same verified price.',
        );
    } finally {
      if (this.current(generation)) this.busy.set(false);
    }
  }
}
