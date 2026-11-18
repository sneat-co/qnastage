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
import { ASKSTAGE_PLANNING_API } from '@sneat/extension-askstage';
import { checkoutTiers, showsPerPlan } from '../checkout/checkout-selection';
import {
  hostedCheckoutURL,
  planNames,
  PurchaseApi,
  type PurchaseChannel,
  type PurchasePlan,
  type VerifiedPurchaseQuote,
} from './purchase-api';

function businessCode(err: unknown, code: string, status = 409) {
  return (
    err instanceof HttpErrorResponse &&
    err.status === status &&
    err.error?.error?.code === code
  );
}

@Component({
  selector: 'askstage-verified-plan-checkout',
  imports: [CurrencyPipe, DecimalPipe],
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
    current: () => boolean;
  }>();
  private readonly api = inject(PurchaseApi);
  private readonly destroy = inject(DestroyRef);
  protected readonly names = planNames;
  protected readonly units = showsPerPlan;
  private readonly planning = inject(ASKSTAGE_PLANNING_API);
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
  protected readonly manual = signal(false);
  protected readonly message = signal('');
  private generation = 0;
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
    this.manual.set(false);
    this.message.set('');
    this.busy.set(false);
  }
  protected audience(tier: string) {
    return checkoutTiers.find((t) => t.id === tier)?.label;
  }
  private current(generation: number) {
    return (
      !this.destroy.destroyed &&
      generation === this.generation &&
      this.scope().current()
    );
  }
  private accept(q: VerifiedPurchaseQuote): boolean {
    return (
      !!q &&
      q.platform === this.locator().platform &&
      typeof q.handle === 'string' &&
      !!q.handle.trim() &&
      Number.isSafeInteger(q.subscribers) &&
      q.subscribers >= 0 &&
      !!this.audience(q.tier) &&
      Number.isSafeInteger(q.amountMinor) &&
      q.amountMinor > 0 &&
      q.currency === 'EUR' &&
      q.plan === this.scope().plan &&
      typeof q.revision === 'string' &&
      !!q.revision.trim()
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
    try {
      const q = await this.api.quoteCheckout(spaceID, channel, plan);
      if (!this.current(generation)) return;
      if (!this.accept(q)) throw new Error('Incomplete purchase quote');
      this.verified.set(q);
    } catch (err) {
      if (!this.current(generation)) return;
      if (
        businessCode(err, 'purchase_audience_unverified') ||
        businessCode(err, 'purchase_audience_unavailable', 503)
      )
        this.manual.set(true);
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
    if (!q || this.busy() || !this.scope().current()) return;
    const generation = this.generation;
    const { userID, spaceID, plan } = this.scope();
    const channel = this.locator();
    const fingerprint = JSON.stringify([
      userID,
      spaceID,
      plan,
      channel.platform,
      channel.handle,
      q.revision,
    ]);
    this.busy.set(true);
    this.message.set('');
    try {
      const digest = await crypto.subtle.digest(
        'SHA-256',
        new TextEncoder().encode(fingerprint),
      );
      if (!this.current(generation)) return;
      const key =
        'askstage.plan-checkout.' +
        Array.from(new Uint8Array(digest), (b) =>
          b.toString(16).padStart(2, '0'),
        ).join('');
      const id = sessionStorage.getItem(key) || crypto.randomUUID();
      sessionStorage.setItem(key, id);
      try {
        const response = await this.api.checkout(
          spaceID,
          id,
          channel,
          plan,
          q.revision,
        );
        if (!this.current(generation)) return;
        window.location.assign(hostedCheckoutURL(response.checkoutURL));
        sessionStorage.removeItem(key);
      } catch (err) {
        if (!this.current(generation)) return;
        const expired = businessCode(err, 'checkout_expired_unpaid');
        const needsVerification =
          businessCode(err, 'purchase_audience_unverified') ||
          businessCode(err, 'purchase_audience_unavailable', 503);
        if (
          expired ||
          businessCode(err, 'purchase_quote_changed') ||
          needsVerification
        ) {
          sessionStorage.removeItem(key);
          this.verified.set(undefined);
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
