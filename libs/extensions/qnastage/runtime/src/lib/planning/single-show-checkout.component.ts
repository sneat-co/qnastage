import { DecimalPipe } from '@angular/common';
import { paidShowAudienceBracket } from './paid-show-audience-brackets';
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
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { combineLatest, distinctUntilChanged } from 'rxjs';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import {
  QNASTAGE_SINGLE_SHOW_RETURN_STORE,
  matchingSingleShowReturnPath,
} from './single-show-checkout-return';
import type { PlannedShow } from './planning-api';
import {
  QNASTAGE_SINGLE_SHOW_CHECKOUT_API,
  QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE,
  QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
  singleShowPolicyURL,
  singleShowQuoteIdentity,
  singleShowTestCheckoutURL,
  type SingleShowRef,
  singleShowPaidCents,
  validSingleShowQuote,
  type SingleShowQuote,
} from './single-show-checkout-api';
import {
  QnastageDiscountLinks,
  appliedDiscount,
  discountReasonText,
} from './discount-links';
import {
  WithdrawalConsentComponent,
  withdrawalConsentBody,
} from './withdrawal-consent';

// Entry: the existing organizer's single-show handoff on /:code. Checkout returns
// to that same server-derived show address; a cold reload reads a fresh offer.
// No payer, return URL, policy copy, or eligibility is supplied by the browser.
@Component({
  selector: 'qnastage-single-show-checkout',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DecimalPipe,
    IonButton,
    IonCheckbox,
    IonItem,
    IonLabel,
    IonList,
    IonSpinner,
    WithdrawalConsentComponent,
  ],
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
    ion-checkbox::part(label) {
      white-space: normal;
      overflow-wrap: anywhere;
    }
  `,
  template: `
    @if (enabled && active()) {
      <p>TEST checkout · No real payment</p>
      @if (!principal()) {
        <p>Sign in to review this show’s current offer.</p>
      } @else if (show().level.kind !== 'video') {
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
          @let bracket = audienceBracket(offer.tier ?? '');
          <ion-list lines="none">
            @if (!isDemo(offer) && channelOf(offer); as channel) {
              <ion-item
                ><ion-label class="ion-text-wrap"
                  >Verified channel: {{ channel.platform }} ·
                  {{ channel.handle }}</ion-label
                ></ion-item
              >
              <ion-item
                ><ion-label class="ion-text-wrap"
                  >{{ bracket?.label }} subscribers or followers</ion-label
                ></ion-item
              >
              <ion-item
                ><ion-label class="ion-text-wrap"
                  >This show includes
                  {{ bracket?.roomPersonMinutes | number }} person-minutes of
                  room time.</ion-label
                ></ion-item
              >
            }
            <ion-item
              ><ion-label class="ion-text-wrap">
                @if (offer.demo || show().level.demo) {
                  Demo · a 10-minute video show ·
                } @else {
                  One video show ·
                }
                {{ price(offer.priceCents) }} EUR, including VAT</ion-label
              ></ion-item
            >
            @if (offer.discount; as d) {
              @if (applied(d, offer.priceCents)) {
                <ion-item data-test="single-show-discount"
                  ><ion-label class="ion-text-wrap"
                    >First-purchase discount: −{{ price(d.discountCents) }} ·
                    you pay {{ price(d.paidCents) }} EUR</ion-label
                  ></ion-item
                >
              } @else {
                <ion-item data-test="single-show-no-discount"
                  ><ion-label class="ion-text-wrap">{{
                    reasonText(d.reason)
                  }}</ion-label></ion-item
                >
              }
            }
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
                {{ price(paidOf(offer)) }} EUR.
              </ion-checkbox>
            </ion-item>
          </ion-list>
          <qnastage-withdrawal-consent
            [units]="1"
            [disabled]="busy()"
            [(accepted)]="withdrawal"
          />
          <ion-button
            expand="block"
            data-test="open-single-show-checkout"
            [disabled]="busy() || !accepted() || !withdrawal()"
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
  /** Ionic can cache this page after leaving it; destruction alone is insufficient. */
  readonly active = input(true);
  protected readonly enabled = inject(
    QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
  );
  private readonly api = inject(QNASTAGE_SINGLE_SHOW_CHECKOUT_API);
  private readonly navigate = inject(QNASTAGE_SINGLE_SHOW_CHECKOUT_NAVIGATE);
  private readonly viewer = inject(QNASTAGE_AUDIENCE_VIEWER);
  private readonly returnStore = inject(QNASTAGE_SINGLE_SHOW_RETURN_STORE);
  protected readonly principal = signal<string | undefined>(undefined);
  protected readonly audienceBracket = paidShowAudienceBracket;
  protected readonly policyURL = singleShowPolicyURL;
  private readonly discountLinks = inject(QnastageDiscountLinks);
  protected readonly applied = appliedDiscount;
  protected readonly reasonText = discountReasonText;
  protected readonly paidOf = singleShowPaidCents;
  /** A demo has no channel or audience tier, even if the answer carries an empty channel. */
  protected readonly isDemo = (offer: SingleShowQuote) =>
    !!offer.demo || !!this.show().level.demo;
  protected readonly channelOf = (offer: SingleShowQuote) =>
    offer.channel?.platform?.trim() && offer.channel.handle?.trim()
      ? offer.channel
      : undefined;
  protected readonly price = (cents: number) =>
    new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency: 'EUR',
    }).format(cents / 100);
  protected readonly start = (value: string) =>
    new Date(value).toLocaleString();
  protected readonly quote = signal<SingleShowQuote | undefined>(undefined);
  protected readonly accepted = signal(false);
  /** The separate withdrawal-right line; reset with `accepted`. */
  protected readonly withdrawal = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<string | undefined>(undefined);
  protected readonly message = signal<string | undefined>(undefined);
  private generation = 0;

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.generation++;
    });
    combineLatest([this.viewer.signedIn, this.viewer.userID])
      .pipe(
        distinctUntilChanged(([a, u], [b, v]) => a === b && u === v),
        takeUntilDestroyed(),
      )
      .subscribe(([signedIn, userID]) => {
        // Invalidate synchronously on auth emission, before a queued effect
        // or an in-flight checkout continuation can act for the previous user.
        this.invalidate();
        this.principal.set(signedIn ? userID : undefined);
      });
    effect(() => {
      const show = this.show();
      const active = this.active();
      const principal = this.principal();
      untracked(() => {
        this.invalidate();
        if (
          this.enabled &&
          active &&
          principal &&
          show.state === 'planning' &&
          show.level.kind === 'video' &&
          show.start
        )
          void this.refresh();
      });
    });
  }

  private refOf(show: PlannedShow): SingleShowRef {
    // The demo never takes a discount.
    const codes = show.level.demo ? [] : this.discountLinks.codes();
    return {
      spaceID: show.spaceID,
      showID: show.id,
      ...(show.level.demo ? { demo: true as const } : {}),
      ...(codes.length ? { discountCodes: codes } : {}),
    };
  }

  private clearConsent(): void {
    this.accepted.set(false);
    this.withdrawal.set(false);
  }

  private invalidate(): void {
    this.generation++;
    this.quote.set(undefined);
    this.clearConsent();
    this.busy.set(false);
    this.error.set(undefined);
    this.message.set(undefined);
  }

  private current(generation: number, show: PlannedShow): boolean {
    return (
      generation === this.generation &&
      this.show() === show &&
      this.active() &&
      !!this.principal()
    );
  }

  protected async refresh(): Promise<void> {
    if (!this.enabled || !this.active() || !this.principal() || this.busy())
      return;
    const show = this.show();
    const generation = ++this.generation;
    this.clearConsent();
    this.quote.set(undefined);
    this.error.set(undefined);
    this.message.set(undefined);
    this.busy.set(true);
    try {
      const ref = this.refOf(show);
      const offer = await this.api.quote(ref);
      if (!this.current(generation, show)) return;
      if (!validSingleShowQuote(offer, ref))
        throw new Error('Incomplete offer');
      this.quote.set(offer);
    } catch {
      if (this.current(generation, show))
        this.error.set(
          'The current offer is unavailable. Check the show’s date and channel, then refresh to retry.',
        );
    } finally {
      if (this.current(generation, show)) this.busy.set(false);
    }
  }

  protected async open(): Promise<void> {
    const offer = this.quote();
    const show = this.show();
    if (
      !this.enabled ||
      !this.active() ||
      !this.principal() ||
      this.busy() ||
      !this.accepted() ||
      !this.withdrawal() ||
      !offer ||
      offer.spaceID !== show.spaceID ||
      offer.showID !== show.id
    )
      return;
    const generation = this.generation;
    this.busy.set(true);
    this.error.set(undefined);
    this.message.set(undefined);
    try {
      const ref = this.refOf(show);
      // Recheck membership, calendar and audience immediately before opening.
      const fresh = await this.api.quote(ref);
      if (!this.current(generation, show)) return;
      if (!validSingleShowQuote(fresh, ref))
        throw new Error('Incomplete offer');
      if (singleShowQuoteIdentity(fresh) !== singleShowQuoteIdentity(offer)) {
        this.quote.set(fresh);
        this.clearConsent();
        this.message.set(
          'The offer changed. Review the current details and agree again.',
        );
        return;
      }
      const checkout = await this.api.open({
        ...ref,
        ...(this.channelOf(fresh) ? { channel: fresh.channel } : {}),
        ...(fresh.tier ? { tier: fresh.tier } : {}),
        priceCents: fresh.priceCents,
        currency: fresh.currency,
        quoteRevision: fresh.quoteRevision,
        terms: {
          accepted: true,
          version: fresh.terms.version,
          refundTerms: fresh.terms.refundTerms,
          withdrawal: withdrawalConsentBody(),
        },
      });
      if (!this.current(generation, show)) return;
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
        if (!matchingSingleShowReturnPath(checkout.returnPath, show, fresh))
          throw new Error('Invalid return context');
        const userID = this.principal();
        if (!userID) return;
        const url = singleShowTestCheckoutURL(checkout.url);
        const returnHandle =
          show.askHandle ||
          /^\/studio\/p\/([^/]+)\//.exec(checkout.returnPath ?? '')?.[1];
        this.returnStore.save({
          userID,
          spaceID: fresh.spaceID,
          showID: fresh.showID,
          code: show.code,
          ...(returnHandle ? { handle: returnHandle } : {}),
          tier: fresh.tier ?? '0',
          chargeID: checkout.chargeID,
          createdAt: Date.now(),
        });
        // A discount this checkout proved can never apply is forgotten.
        this.discountLinks.settle(
          ref.discountCodes ?? [],
          fresh.discount?.reason,
        );
        this.navigate(url);
      } else {
        this.clearConsent();
        this.quote.set(undefined);
        this.message.set(
          'Checkout has no payment link available yet. Refresh to check its current status.',
        );
      }
    } catch {
      if (this.current(generation, show)) {
        this.clearConsent();
        this.quote.set(undefined);
        this.error.set(
          'Checkout could not be opened. Refresh to check the current offer and retry safely.',
        );
      }
    } finally {
      if (this.current(generation, show)) this.busy.set(false);
    }
  }
}
