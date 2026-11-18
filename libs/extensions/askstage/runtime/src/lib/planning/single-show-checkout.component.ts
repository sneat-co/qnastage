import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCheckbox } from '@ionic/angular/ion-checkbox';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import type { PlannedShow } from './planning-api';
import {
  ASKSTAGE_SINGLE_SHOW_CHECKOUT_API,
  ASKSTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE,
  ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
  SINGLE_SHOW_AUDIENCE,
  singleShowPolicyURL,
  singleShowQuoteIdentity,
  singleShowTestCheckoutURL,
  validSingleShowQuote,
  type SingleShowQuote,
} from './single-show-checkout-api';

// Entry: the existing organizer's single-show handoff on /:code. Checkout returns
// to that same server-derived show address; a cold reload reads a fresh offer.
// No payer, return URL, policy copy, or eligibility is supplied by the browser.
@Component({
  selector: 'askstage-single-show-checkout',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton, IonCheckbox, IonItem, IonLabel, IonList, IonSpinner],
  styles: `
    :host {
      display: block;
      min-width: 0;
    }
    .policy {
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }
    ion-checkbox {
      white-space: normal;
      width: 100%;
      min-height: 44px;
    }
  `,
  template: `
    @if (enabled) {
      <p>TEST checkout · No real payment</p>
      @if (show().level.kind !== 'video') {
        <p>Text shows are free. Select Video above to prepare a paid show.</p>
      } @else if (!show().start) {
        <p>Set a date for this video show.</p>
      } @else {
        @if (busy()) {
          <p role="status">
            <ion-spinner name="dots" /> Checking the current offer…
          </p>
        }
        @if (quote(); as offer) {
          <ion-list lines="none">
            <ion-item
              ><ion-label class="ion-text-wrap"
                >Verified channel: {{ offer.channel.platform }} ·
                {{ offer.channel.handle }}</ion-label
              ></ion-item
            >
            <ion-item
              ><ion-label class="ion-text-wrap"
                >{{ audiences[+offer.tier] }} subscribers or
                followers</ion-label
              ></ion-item
            >
            <ion-item
              ><ion-label class="ion-text-wrap"
                >One video show · {{ price(offer.priceCents) }} EUR, including
                VAT</ion-label
              ></ion-item
            >
            <ion-item
              ><ion-label class="ion-text-wrap"
                >Scheduled start: {{ start(offer.scheduledStart) }}</ion-label
              ></ion-item
            >
            <ion-item
              ><ion-label class="ion-text-wrap"
                ><h3>Terms · {{ offer.terms.version }}</h3>
                <p class="policy">{{ offer.terms.text }}</p>
                @if (policyURL(offer.terms.termsURL); as url) {
                  <a [href]="url" target="_blank" rel="noopener noreferrer"
                    >Read these terms</a
                  >
                }
              </ion-label></ion-item
            >
            <ion-item
              ><ion-label class="ion-text-wrap"
                ><h3>Refund terms · {{ offer.terms.refundTerms }}</h3>
                <p class="policy">{{ offer.terms.refundText }}</p>
                @if (policyURL(offer.terms.refundTermsURL); as url) {
                  <a [href]="url" target="_blank" rel="noopener noreferrer"
                    >Read these refund terms</a
                  >
                }
              </ion-label></ion-item
            >
            <ion-item>
              <ion-checkbox
                data-test="single-show-consent"
                labelPlacement="end"
                [checked]="accepted()"
                [disabled]="busy()"
                (ionChange)="accepted.set($event.detail.checked)"
              >
                I agree to terms {{ offer.terms.version }} and refund terms
                {{ offer.terms.refundTerms }} for this show at
                {{ price(offer.priceCents) }} EUR.
              </ion-checkbox>
            </ion-item>
          </ion-list>
          <ion-button
            expand="block"
            data-test="open-single-show-checkout"
            [disabled]="busy() || !accepted()"
            (click)="open()"
            >Open TEST checkout</ion-button
          >
        }
        @if (message(); as text) {
          <p role="status">{{ text }}</p>
        }
        @if (error(); as text) {
          <p role="alert">{{ text }}</p>
        }
        <ion-button
          fill="outline"
          data-test="refresh-single-show-offer"
          [disabled]="busy()"
          (click)="refresh()"
          >Refresh offer / retry</ion-button
        >
      }
    }
  `,
})
export class SingleShowCheckoutComponent {
  readonly show = input.required<PlannedShow>();
  protected readonly enabled = inject(
    ASKSTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
  );
  private readonly api = inject(ASKSTAGE_SINGLE_SHOW_CHECKOUT_API);
  private readonly navigate = inject(ASKSTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE);
  protected readonly audiences = SINGLE_SHOW_AUDIENCE;
  protected readonly policyURL = singleShowPolicyURL;
  protected readonly price = (cents: number) =>
    new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency: 'EUR',
    }).format(cents / 100);
  protected readonly start = (value: string) =>
    new Date(value).toLocaleString();
  protected readonly quote = signal<SingleShowQuote | undefined>(undefined);
  protected readonly accepted = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<string | undefined>(undefined);
  protected readonly message = signal<string | undefined>(undefined);
  private generation = 0;

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.generation++;
    });
    effect(() => {
      const show = this.show();
      untracked(() => {
        this.generation++;
        this.quote.set(undefined);
        this.accepted.set(false);
        this.busy.set(false);
        this.error.set(undefined);
        this.message.set(undefined);
        if (
          this.enabled &&
          show.state === 'planning' &&
          show.level.kind === 'video' &&
          show.start
        )
          void this.refresh();
      });
    });
  }

  protected async refresh(): Promise<void> {
    if (!this.enabled || this.busy()) return;
    const show = this.show();
    const generation = ++this.generation;
    this.accepted.set(false);
    this.quote.set(undefined);
    this.error.set(undefined);
    this.message.set(undefined);
    this.busy.set(true);
    try {
      const offer = await this.api.quote({
        spaceID: show.spaceID,
        showID: show.id,
      });
      if (generation !== this.generation) return;
      if (
        !validSingleShowQuote(offer, { spaceID: show.spaceID, showID: show.id })
      )
        throw new Error('Incomplete offer');
      this.quote.set(offer);
    } catch {
      if (generation === this.generation)
        this.error.set(
          'The current offer is unavailable. Check the show’s date and channel, then refresh to retry.',
        );
    } finally {
      if (generation === this.generation) this.busy.set(false);
    }
  }

  protected async open(): Promise<void> {
    const offer = this.quote();
    if (!this.enabled || this.busy() || !this.accepted() || !offer) return;
    const generation = this.generation;
    this.busy.set(true);
    this.error.set(undefined);
    this.message.set(undefined);
    try {
      const ref = { spaceID: offer.spaceID, showID: offer.showID };
      // Recheck membership, calendar and audience immediately before opening.
      const fresh = await this.api.quote(ref);
      if (generation !== this.generation) return;
      if (!validSingleShowQuote(fresh, ref))
        throw new Error('Incomplete offer');
      if (singleShowQuoteIdentity(fresh) !== singleShowQuoteIdentity(offer)) {
        this.quote.set(fresh);
        this.accepted.set(false);
        this.message.set(
          'The offer changed. Review the current details and agree again.',
        );
        return;
      }
      const checkout = await this.api.open({
        ...ref,
        channel: fresh.channel,
        tier: fresh.tier,
        priceCents: fresh.priceCents,
        currency: fresh.currency,
        quoteRevision: fresh.quoteRevision,
        terms: {
          accepted: true,
          version: fresh.terms.version,
          refundTerms: fresh.terms.refundTerms,
        },
      });
      if (generation !== this.generation) return;
      if (
        checkout.spaceID !== ref.spaceID ||
        checkout.showID !== ref.showID ||
        !checkout.chargeID ||
        checkout.terms?.version !== fresh.terms.version ||
        checkout.terms?.refundTerms !== fresh.terms.refundTerms
      )
        throw new Error('Checkout does not match');
      if (checkout.url) {
        if (checkout.state !== 'awaiting_payment')
          throw new Error('Checkout is not payable');
        this.navigate(singleShowTestCheckoutURL(checkout.url));
      } else {
        this.accepted.set(false);
        this.quote.set(undefined);
        this.message.set(
          'Checkout has no payment link available yet. Refresh to check its current status.',
        );
      }
    } catch {
      if (generation === this.generation) {
        this.accepted.set(false);
        this.quote.set(undefined);
        this.error.set(
          'Checkout could not be opened. Refresh to check the current offer and retry safely.',
        );
      }
    } finally {
      if (generation === this.generation) this.busy.set(false);
    }
  }
}
