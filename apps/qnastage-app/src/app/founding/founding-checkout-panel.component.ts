import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import {
  FOUNDING_TIERS,
  type HostingOfferVersion,
} from '../checkout/checkout-selection';
import { hostedCheckoutURL } from '../purchases/purchase-api';
import {
  formatMinor,
  QNASTAGE_FOUNDING_API,
  QNASTAGE_FOUNDING_REDIRECT,
  type FoundingCurrency,
  type FoundingTierID,
} from './founding-api';

const BILLING_COUNTRIES: readonly {
  code: string;
  label: string;
  currency: FoundingCurrency;
}[] = [
  { code: 'IE', label: 'Ireland (EUR)', currency: 'EUR' },
  { code: 'DE', label: 'Germany (EUR)', currency: 'EUR' },
  { code: 'FR', label: 'France (EUR)', currency: 'EUR' },
  { code: 'ES', label: 'Spain (EUR)', currency: 'EUR' },
  { code: 'GB', label: 'United Kingdom (EUR)', currency: 'EUR' },
  { code: 'US', label: 'United States (USD)', currency: 'USD' },
  { code: 'CA', label: 'Canada (EUR)', currency: 'EUR' },
];

@Component({
  selector: 'qnastage-founding-checkout-panel',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonCard, IonCardContent, IonItemDivider, IonLabel],
  styles: `
    .fc-grid {
      display: grid;
      gap: 0.75rem;
    }
    .fc-row {
      display: flex;
      flex-wrap: wrap;
      gap: 0.75rem;
      align-items: center;
    }
    .fc-error {
      color: var(--ion-color-danger, #c5000f);
    }
  `,
  template: `
    <ion-card data-test="founding-checkout-panel">
      <ion-item-divider color="light">
        <ion-label><h2>Complete Founding Membership Checkout</h2></ion-label>
      </ion-item-divider>
      <ion-card-content>
        <div class="fc-grid">
          <p>
            Tier: <strong>{{ tierSpec().name }}</strong> ({{
              tierSpec().discountBp / 100
            }}% lifetime hosting discount) · Amount &amp; credits:
            <strong data-test="founding-panel-amount">{{
              formatMinor(contributionMinor(), effectiveCurrency())
            }}</strong>
          </p>
          @if (offerVersion(); as offer) {
            <p data-test="founding-panel-combined">
              Step 1: Complete your Founding contribution (100% issued as
              AskStage credits in your Personal Space wallet). Step 2: Return
              directly to activate {{ offer }} ({{ plan() || 'monthly' }}) at
              your {{ tierSpec().discountBp / 100 }}% lifetime discount.
            </p>
          }
          <form
            class="fc-row"
            (submit)="$event.preventDefault(); startCheckout()"
          >
            <label>
              Billing country
              <select
                data-test="founding-billing-country"
                [value]="billingCountry()"
                (change)="billingCountry.set($any($event.target).value)"
              >
                @for (c of countries; track c.code) {
                  <option [value]="c.code">{{ c.label }}</option>
                }
              </select>
            </label>
            <button
              type="submit"
              class="confirm"
              data-test="founding-start-checkout"
              [disabled]="busy()"
            >
              {{
                busy()
                  ? 'Opening Stripe Checkout…'
                  : 'Continue to Stripe Checkout'
              }}
            </button>
          </form>
          @if (notice()) {
            <p role="status" data-test="founding-panel-notice">{{ notice() }}</p>
          }
          @if (error()) {
            <p role="alert" class="fc-error" data-test="founding-panel-error">
              {{ error() }}
            </p>
          }
        </div>
      </ion-card-content>
    </ion-card>
  `,
})
export class FoundingCheckoutPanelComponent {
  readonly spaceId = input.required<string>();
  readonly tierId = input.required<FoundingTierID>();
  readonly currency = input<FoundingCurrency>('EUR');
  readonly offerVersion = input<HostingOfferVersion | undefined>(undefined);
  readonly plan = input<string | undefined>(undefined);

  private readonly api = inject(QNASTAGE_FOUNDING_API);
  private readonly redirect = inject(QNASTAGE_FOUNDING_REDIRECT);

  protected readonly countries = BILLING_COUNTRIES;
  protected readonly billingCountry = signal<string>('IE');
  protected readonly busy = signal(false);
  protected readonly notice = signal('');
  protected readonly error = signal('');
  protected readonly formatMinor = formatMinor;

  protected readonly tierSpec = computed(
    () => FOUNDING_TIERS.find((t) => t.id === this.tierId()) ?? FOUNDING_TIERS[0],
  );
  protected readonly effectiveCurrency = computed<FoundingCurrency>(() => {
    const match = BILLING_COUNTRIES.find((c) => c.code === this.billingCountry());
    return match?.currency ?? this.currency();
  });
  protected readonly contributionMinor = computed(
    () => this.tierSpec().contributionMinor[this.effectiveCurrency()],
  );

  constructor() {
    effect(() => {
      const cur = this.currency();
      untracked(() => {
        const current = BILLING_COUNTRIES.find(
          (c) => c.code === this.billingCountry(),
        );
        if (current?.currency !== cur) {
          this.billingCountry.set(cur === 'USD' ? 'US' : 'IE');
        }
      });
    });
  }

  protected async startCheckout(): Promise<void> {
    const space = this.spaceId().trim();
    if (!space || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.notice.set('');
    try {
      const origin =
        typeof window !== 'undefined'
          ? window.location.origin
          : 'https://askstage.tv';
      const cur = this.effectiveCurrency();
      const offer = this.offerVersion();
      const selectedPlan = this.plan() || 'monthly';
      const successUrl = offer
        ? `${origin}/app/purchases?space=${encodeURIComponent(space)}&offer=${encodeURIComponent(offer)}&plan=${encodeURIComponent(selectedPlan)}&currency=${encodeURIComponent(cur)}&foundingCheckout=success`
        : `${origin}/app/purchases?space=${encodeURIComponent(space)}&foundingCheckout=success`;
      const res = await this.api.checkout({
        spaceId: space,
        campaignId: 'founding-v1',
        tier: this.tierId(),
        billingCountry: this.billingCountry(),
        currency: cur,
        upgrade: false,
        successUrl,
        cancelUrl: `${origin}/app/purchases?space=${encodeURIComponent(space)}&foundingCheckout=cancel`,
        combinedPlan: offer
          ? { offerVersion: offer, plan: selectedPlan }
          : undefined,
      });
      if (res.checkoutUrl) {
        const safeUrl = hostedCheckoutURL(res.checkoutUrl);
        this.notice.set('Redirecting to Stripe Checkout…');
        this.redirect(safeUrl);
      } else {
        this.notice.set(`Reserved Founding order ${res.order.orderId}.`);
      }
    } catch {
      this.error.set('Could not start Founding Membership checkout. Try again.');
    } finally {
      this.busy.set(false);
    }
  }
}
