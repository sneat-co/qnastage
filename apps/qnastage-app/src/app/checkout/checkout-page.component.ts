import { DecimalPipe } from '@angular/common';
import { ServedCheckoutPlans } from './checkout-admission';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonRadio } from '@ionic/angular/ion-radio';
import { IonRadioGroup } from '@ionic/angular/ion-radio-group';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  checkoutSelection,
  checkoutTiers,
  FOUNDING_TIERS,
  foundingCheckoutSelection,
  HOSTING_OFFERS,
  isCheckoutPlan,
  isFoundingTierID,
  isHostingOfferVersion,
  normalizeCurrency,
  studioCheckoutSelection,
  type CheckoutPlan,
  type FoundingCurrency,
  type HostingOfferVersion,
} from './checkout-selection';
import { formatMinor } from '../founding/founding-api';
import { landingPageHref, landingRootHref } from '../landing-root-href';

// Entry is the selected audience row on the public pricing site. The Back
// link is a document navigation because the marketing site owns /pricing/.
@Component({
  selector: 'qnastage-checkout-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DecimalPipe,
    RouterLink,
    IonCard,
    IonContent,
    IonHeader,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonRadio,
    IonRadioGroup,
    IonSelect,
    IonSelectOption,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-title>
          <a class="brand-link" [href]="landingHref()">AskStage.TV</a>
          <span aria-hidden="true"> · </span>
          <span>Checkout</span>
        </ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <main class="checkout">
        <a [href]="pricingHref()">Back to pricing</a>
        <h1>
          {{
            $founding()
              ? 'Become an AskStage Founding Member'
              : $studioOffer()
                ? 'Review your AskStage hosting plan'
                : $selection()
                  ? 'Review your plan'
                  : 'Choose your audience size'
          }}
        </h1>
        @if ($founding(); as founding) {
          <section data-test="founding-checkout">
            <p class="audience-intro">
              Every euro you contribute is yours to spend. The savings are yours
              for life. Unused purchased credits remain refundable and never
              expire.
            </p>
            <div class="audience-size">
              @for (cur of currencies; track cur) {
                <button
                  type="button"
                  [attr.data-test]="'founding-currency-' + cur"
                  [attr.aria-pressed]="founding.currency === cur"
                  (click)="selectCurrency(cur)"
                >
                  {{ cur }}
                </button>
              }
            </div>
            <ion-card>
              <ion-list class="plan-list" lines="full">
                <ion-radio-group
                  [value]="founding.tierId"
                  (ionChange)="selectFoundingTier($event)"
                >
                  <ion-item-divider class="plan-card-header" color="light">
                    <ion-label><h2>Founding Membership tiers</h2></ion-label>
                  </ion-item-divider>
                  @for (t of foundingTiers; track t.id; let last = $last) {
                    <ion-item
                      class="plan-row"
                      [class.plan-row--selected]="founding.tierId === t.id"
                      [lines]="last ? 'none' : 'full'"
                    >
                      <ion-radio
                        [value]="t.id"
                        labelPlacement="end"
                        justify="space-between"
                      >
                        <span class="plan-option">
                          <span>
                            {{ t.name }}
                            <small class="plan-sub"
                              >{{ t.discountBp / 100 }}% lifetime hosting
                              discount · {{ t.initialAllocation }} initial
                              places</small
                            >
                          </span>
                          <span class="per-show">{{
                            formatMinor(
                              t.contributionMinor[founding.currency],
                              founding.currency
                            )
                          }}</span>
                        </span>
                      </ion-radio>
                    </ion-item>
                  }
                </ion-radio-group>
              </ion-list>
            </ion-card>

            <ion-card class="checkout-summary-card">
              <section class="checkout-summary" aria-live="polite">
                <h2>{{ founding.tier.name }}</h2>
                <p class="total" data-test="founding-total">
                  <strong>{{
                    formatMinor(founding.contributionMinor, founding.currency)
                  }}</strong>
                  <span>Prepaid AskStage credits included: {{
                    formatMinor(founding.creditsMinor, founding.currency)
                  }}</span>
                  <span>Regular-price hosting equivalent: {{
                    formatMinor(founding.effectivePowerMinor, founding.currency)
                  }}</span>
                </p>
              </section>
              @if (founding.combined; as combined) {
                <p data-test="founding-combined-summary">
                  Step 1: Complete your {{ founding.tier.name }} contribution
                  (100% issued as credits). Step 2: Return to activate
                  {{ combined.offer.label }} ({{ combined.plan }}) at
                  <strong>{{
                    formatMinor(combined.memberMinor, founding.currency)
                  }}</strong>
                  with your {{ founding.tier.discountBp / 100 }}% lifetime
                  discount (regular
                  {{ formatMinor(combined.regularMinor, founding.currency) }}),
                  leaving
                  {{
                    formatMinor(
                      combined.creditsRemainingMinor,
                      founding.currency
                    )
                  }}
                  in credits after your first discounted charge.
                </p>
              }
              <div class="checkout-cta-row">
                <a
                  class="checkout-cta"
                  data-test="founding-checkout-cta"
                  routerLink="/purchases"
                  [queryParams]="{
                    founding: founding.tierId,
                    currency: founding.currency,
                    offer: founding.combined?.offer?.version ?? null,
                    plan: founding.combined?.plan ?? null,
                    space: $query().get('space'),
                  }"
                  >Continue with {{ founding.tier.name }} —
                  {{
                    formatMinor(founding.contributionMinor, founding.currency)
                  }}</a
                >
              </div>
            </ion-card>
          </section>
        } @else if ($studioOffer(); as studio) {
          <section data-test="studio-checkout">
            <p class="audience-intro">
              {{ studio.offer.label }}: up to {{ studio.offer.maxOnScreen }}
              on-screen participants ({{ studio.offer.maxGuests }} guests).
            </p>
            <div class="audience-size">
              @for (o of hostingOffers; track o.version) {
                <button
                  type="button"
                  [attr.data-test]="'studio-offer-' + o.version"
                  [attr.aria-pressed]="studio.offerVersion === o.version"
                  (click)="selectStudioOffer(o.version)"
                >
                  {{ o.label }}
                </button>
              }
              @for (cur of currencies; track cur) {
                <button
                  type="button"
                  [attr.data-test]="'studio-currency-' + cur"
                  [attr.aria-pressed]="studio.currency === cur"
                  (click)="selectCurrency(cur)"
                >
                  {{ cur }}
                </button>
              }
            </div>

            <ion-card class="checkout-summary-card">
              <section class="checkout-summary" aria-live="polite">
                <h2>{{ studio.offer.label }} ({{ studio.plan }})</h2>
                <p class="total" data-test="studio-total">
                  <strong>{{
                    formatMinor(studio.regularMinor, studio.currency)
                  }}</strong>
                  <span>Standard price ({{ studio.currency }})</span>
                </p>
              </section>
              <div data-test="founding-upsell">
                <p>
                  Save for life with AskStage Founding Membership (100% of your
                  upfront contribution becomes spendable credits):
                </p>
                <ul>
                  @for (row of studio.withTier; track row.tier.id) {
                    <li>
                      {{ row.tier.name }} ({{ row.tier.discountBp / 100 }}%
                      off): pay
                      {{
                        formatMinor(
                          row.tier.contributionMinor[studio.currency],
                          studio.currency
                        )
                      }}
                      upfront for
                      {{
                        formatMinor(
                          row.tier.contributionMinor[studio.currency],
                          studio.currency
                        )
                      }}
                      in credits — this plan costs
                      <strong>{{
                        formatMinor(row.memberMinor, studio.currency)
                      }}</strong>
                      (saves {{ formatMinor(row.savedMinor, studio.currency) }})
                      <a
                        routerLink="/checkout"
                        [queryParams]="{
                          founding: row.tier.id,
                          offer: studio.offerVersion,
                          plan: studio.plan,
                          currency: studio.currency,
                          space: $query().get('space'),
                        }"
                        >Select {{ row.tier.name }}</a
                      >
                    </li>
                  }
                </ul>
                <p class="founding-guarantee-note">
                  Your unused credits are refundable at any time. Any voluntary
                  refund of Founding credits permanently ends your Founding
                  Membership and lifetime discount.
                </p>
              </div>
              @if (
                studio.checkoutPlan && openPlans.isOpen(studio.checkoutPlan)
              ) {
                <div class="checkout-cta-row">
                  <a
                    class="checkout-cta"
                    data-test="studio-checkout-cta"
                    routerLink="/purchases"
                    [queryParams]="{
                      offer: studio.offerVersion,
                      plan: studio.plan,
                      currency: studio.currency,
                      space: $query().get('space'),
                    }"
                    >Continue to checkout —
                    {{ formatMinor(studio.regularMinor, studio.currency) }}</a
                  >
                </div>
              } @else {
                <p role="status">Paid checkout has not opened for this plan.</p>
              }
            </ion-card>
          </section>
        } @else if ($selection(); as selection) {
          @if (!canContinue()) {
            <p role="status">Paid checkout has not opened for this plan.</p>
          }
          <ion-select
            class="audience-size"
            label="Audience size"
            labelPlacement="stacked"
            fill="outline"
            interface="popover"
            placeholder="Choose an audience size"
            [value]="selection.tier"
            (ionChange)="selectTier($event)"
          >
            @for (tier of tiers; track tier.id) {
              <ion-select-option [value]="tier.id">
                {{ tier.label }} subscribers or followers
              </ion-select-option>
            }
          </ion-select>
          <p class="room-time-note">
            Each show in this audience bracket includes
            {{ selection.roomPersonMinutes | number }} person-minutes of room
            time.
          </p>
          <ion-card>
            <ion-list class="plan-list" lines="full">
              <ion-radio-group
                [value]="selection.plan"
                (ionChange)="selectPlan($event)"
              >
                <ion-item-divider class="plan-card-header" color="light">
                  <ion-label><h2>Choose your plan</h2></ion-label>
                </ion-item-divider>
                <ion-item
                  class="plan-row"
                  [class.plan-row--selected]="
                    selection.plan === 'pack1' || selection.plan === 'single'
                  "
                >
                  <ion-radio
                    [value]="selection.plan === 'single' ? 'single' : 'pack1'"
                    [attr.value]="
                      selection.plan === 'single' ? 'single' : 'pack1'
                    "
                    labelPlacement="end"
                    justify="space-between"
                  >
                    <span class="plan-option">
                      <span>
                        One show
                        <small class="plan-sub"
                          >Pay once, no subscription</small
                        >
                      </span>
                      <span class="per-show">{{
                        formatPerShow(selection.perShow.pack1)
                      }}</span>
                    </span>
                  </ion-radio>
                </ion-item>
                <ion-item-divider class="plan-group-divider" color="light">
                  <ion-label>Show packs</ion-label>
                </ion-item-divider>
                <ion-item
                  class="plan-row"
                  [class.plan-row--selected]="selection.plan === 'pack5'"
                >
                  <ion-radio
                    value="pack5"
                    labelPlacement="end"
                    justify="space-between"
                  >
                    <span class="plan-option">
                      <span>
                        5-show pack
                        <small class="plan-sub"
                          >€{{ selection.perShow.pack5 * 5 }} total · pay
                          once</small
                        >
                      </span>
                      <span class="per-show">{{
                        formatPerShow(selection.perShow.pack5)
                      }}</span>
                    </span>
                  </ion-radio>
                </ion-item>
                <ion-item
                  class="plan-row"
                  [class.plan-row--selected]="selection.plan === 'pack10'"
                >
                  <ion-radio
                    value="pack10"
                    labelPlacement="end"
                    justify="space-between"
                  >
                    <span class="plan-option">
                      <span>
                        10-show pack
                        <small class="plan-sub"
                          >€{{ selection.perShow.pack10 * 10 }} total · pay
                          once</small
                        >
                      </span>
                      <span class="per-show">{{
                        formatPerShow(selection.perShow.pack10)
                      }}</span>
                    </span>
                  </ion-radio>
                </ion-item>
                <ion-item-divider class="plan-group-divider" color="light">
                  <ion-label>Subscriptions</ion-label>
                </ion-item-divider>
                <ion-item
                  class="plan-row"
                  [class.plan-row--selected]="selection.plan === 'weekly'"
                >
                  <ion-radio
                    value="weekly"
                    labelPlacement="end"
                    justify="space-between"
                  >
                    <span class="plan-option">
                      <span>
                        Weekly host
                        <small class="plan-sub"
                          >4 shows every 4 weeks, €{{
                            selection.perShow.weekly * 4
                          }}
                          billed every 4 weeks</small
                        >
                      </span>
                      <span class="per-show">{{
                        formatPerShow(selection.perShow.weekly)
                      }}</span>
                    </span>
                  </ion-radio>
                </ion-item>
                <ion-item
                  class="plan-row"
                  [class.plan-row--selected]="selection.plan === 'monthly'"
                  lines="none"
                >
                  <ion-radio
                    value="monthly"
                    labelPlacement="end"
                    justify="space-between"
                  >
                    <span class="plan-option">
                      <span>
                        Monthly host
                        <small class="plan-sub"
                          >12 shows a year, €{{
                            selection.perShow.monthly * 12
                          }}
                          billed once a year</small
                        >
                      </span>
                      <span class="per-show">{{
                        formatPerShow(selection.perShow.monthly)
                      }}</span>
                    </span>
                  </ion-radio>
                </ion-item>
              </ion-radio-group>
            </ion-list>
          </ion-card>
          <ion-card class="checkout-summary-card">
            <section
              class="checkout-summary"
              aria-labelledby="checkout-total"
              aria-live="polite"
              aria-atomic="true"
            >
              <h2 id="checkout-total">
                {{ canContinue() ? 'Total to pay' : 'Plan price' }}
              </h2>
              <p class="total">
                <strong>€{{ selection.total }}</strong>
                @switch (selection.plan) {
                  @case ('weekly') {
                    <span>billed every 4 weeks · includes VAT</span>
                  }
                  @case ('monthly') {
                    <span>billed once a year · includes VAT</span>
                  }
                  @default {
                    <span>one-time payment · includes VAT</span>
                  }
                }
              </p>
            </section>
            <div class="checkout-cta-row">
              @if (canContinue()) {
                <a
                  class="checkout-cta"
                  routerLink="/purchases"
                  [queryParams]="{
                    tier: selection.tier,
                    plan: effectivePlan(),
                    space: $query().get('space'),
                    show: effectivePlan() === 'single' ? scopedShow() : null,
                  }"
                  >{{
                    effectivePlan() === 'single'
                      ? scopedShow()
                        ? 'Continue with this show'
                        : 'Choose a show'
                      : 'Continue to checkout — €' + selection.total
                  }}</a
                >
              } @else {
                <a class="checkout-manage-link" routerLink="/purchases"
                  >Manage existing purchases</a
                >
              }
            </div>
          </ion-card>
          @if (selection.packReturnExample; as example) {
            <section aria-labelledby="return-terms">
              <h2 id="return-terms">Returning unused shows</h2>
              <p>
                Your pack lasts 12 months. You can keep your remaining shows or
                return them together. For a voluntary return, we deduct the
                original single-show price of €{{ selection.perShow.single }}
                for each show used from the amount paid for this pack.
              </p>
              <p>
                After {{ example.used }} shows, you can keep the remaining
                {{ example.remaining }} or return them for €{{ example.refund }}
                to your balance. If the refund reaches €0, you keep every
                remaining show until the pack expires.
              </p>
            </section>
          } @else if (
            selection.plan === 'weekly' || selection.plan === 'monthly'
          ) {
            <section aria-labelledby="renewal-terms">
              <h2 id="renewal-terms">Stopping renewal</h2>
              <p>
                One show becomes available each
                {{ selection.plan === 'weekly' ? 'week' : 'month' }}. If you
                stop renewal, shows continue to become available through the end
                of the period you paid for. There is no next charge.
              </p>
              <p>
                You can also end the current paid period early and return its
                remaining shows together. We deduct the period’s original
                single-show price for each show used.
                @if (selection.plan === 'weekly') {
                  After one show, the return to your balance would be €{{
                    selection.total - selection.perShow.single
                  }}.
                } @else {
                  After three shows, the return to your balance would be €{{
                    selection.total - 3 * selection.perShow.single
                  }}.
                }
                Confirming a positive refund ends the plan immediately.
              </p>
            </section>
          }
          <p>
            <a href="/payment-and-refund-policy/"
              >Payment and refund policy and FAQ</a
            >
          </p>
        } @else {
          @if (hasInvalidSelection()) {
            <p role="alert">
              This link has an invalid audience level or plan. Choose your
              audience size below to continue.
            </p>
          } @else {
            <p class="audience-intro">
              Pick the row for your biggest channel to see plans and prices
              (prices include VAT).
            </p>
          }
          <ion-card>
            <ion-list class="plan-list" lines="full">
              <ion-radio-group
                aria-label="Audience size"
                (ionChange)="selectTier($event)"
              >
                <ion-item-divider color="light">
                  <ion-label><h2>Subscribers or followers</h2></ion-label>
                </ion-item-divider>
                @for (tier of tiers; track tier.id; let last = $last) {
                  <ion-item class="plan-row" [lines]="last ? 'none' : 'full'">
                    <ion-radio
                      [value]="tier.id"
                      labelPlacement="end"
                      justify="space-between"
                    >
                      <span class="plan-option">
                        <span>{{ tier.label }} subscribers or followers</span>
                        <span class="per-show"
                          >from €{{ tier.monthly }}/show</span
                        >
                      </span>
                    </ion-radio>
                  </ion-item>
                }
              </ion-radio-group>
            </ion-list>
          </ion-card>
        }
        <p class="support-note">
          Questions or running into an issue? Email
          <a href="mailto:support@askstage.tv">support&#64;askstage.tv</a>.
        </p>
      </main>
    </ion-content>
  `,
  styles: `
    .brand-link {
      color: inherit;
      font-weight: 700;
      text-decoration: none;
    }
    .brand-link:hover,
    .brand-link:focus-visible {
      text-decoration: underline;
    }
    .checkout {
      --plan-end-padding: 1rem;
      max-width: 38rem;
      margin-inline: auto;
      padding: 1.25rem 1rem 2rem;
    }
    .audience-size {
      margin-block: 1rem 0.5rem;
    }
    .room-time-note,
    .audience-intro {
      margin: 0.25rem 0 1rem;
      color: var(--ion-color-medium-shade, #5f5f5f);
      font-size: 0.92rem;
    }
    ion-card {
      margin-inline: 0;
    }
    .plan-list {
      padding-block: 0;
    }
    .plan-card-header {
      --border-color: var(--ion-color-step-200, #d8d8d8);
    }
    .plan-group-divider {
      --min-height: 2rem;
      --padding-top: 0.35rem;
      --padding-bottom: 0.35rem;
      --color: var(--ion-color-medium-shade, #5f5f5f);
      --border-color: var(--ion-color-step-200, #d8d8d8);
      font-size: 0.75rem;
      font-weight: 700;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    .plan-row {
      --inner-padding-end: var(--plan-end-padding);
    }
    .plan-row--selected {
      --background: rgba(var(--ion-color-primary-rgb, 56, 128, 255), 0.16);
      --border-color: rgba(var(--ion-color-primary-rgb, 56, 128, 255), 0.4);
      box-shadow: inset 4px 0 0 var(--ion-color-primary, #3880ff);
    }
    .plan-row--selected .plan-option > :first-child {
      font-weight: 700;
      color: var(--ion-color-primary-shade, var(--ion-color-primary, #3171e0));
    }
    .plan-row--selected .per-show {
      color: var(--ion-color-primary-shade, var(--ion-color-primary, #3171e0));
      font-weight: 700;
    }
    ion-radio {
      width: 100%;
      min-height: 2.75rem;
      white-space: normal;
    }
    ion-radio::part(label) {
      flex: 1;
      min-inline-size: 0;
    }
    .plan-option {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: baseline;
      gap: 0.125rem 0.75rem;
    }
    .plan-option > :first-child {
      min-inline-size: 0;
      white-space: normal;
    }
    .plan-sub {
      display: block;
      margin-top: 0.125rem;
      font-size: 0.82rem;
      font-weight: 400;
      color: var(--ion-color-medium-shade, #5f5f5f);
    }
    .per-show {
      margin-inline-start: auto;
      text-align: end;
      font-weight: 600;
      white-space: nowrap;
    }
    .checkout-summary-card {
      padding: 1.25rem 1.125rem;
      border: 1.5px solid rgba(var(--ion-color-primary-rgb), 0.3);
      background: rgba(var(--ion-color-primary-rgb), 0.05);
    }
    .checkout-summary {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      align-items: baseline;
      column-gap: 0.75rem;
    }
    .checkout-summary h2 {
      margin-block: 0;
      font-size: 1.15rem;
      font-weight: 700;
      color: #000000;
    }
    .total {
      margin-block: 0;
      display: flex;
      flex-direction: column;
      gap: 0.125rem;
      text-align: end;
    }
    .total strong {
      font-size: 2rem;
      line-height: 1.1;
      color: #000000;
    }
    .total span {
      font-size: 0.875rem;
      color: var(--ion-color-medium-shade, #5f5f5f);
    }
    .checkout-cta-row {
      margin-top: 1rem;
    }
    .checkout-cta {
      display: block;
      width: 100%;
      padding: 0.9rem 1.25rem;
      border-radius: 10px;
      background: var(--ion-color-primary, #3880ff);
      color: var(--ion-color-primary-contrast, #ffffff);
      font-size: 1.05rem;
      font-weight: 700;
      text-align: center;
      text-decoration: none;
    }
    .checkout-cta:hover,
    .checkout-cta:focus-visible {
      filter: brightness(0.94);
    }
    .checkout-manage-link {
      display: inline-block;
      font-weight: 600;
    }
    .support-note {
      margin: 1.25rem 0 0;
      font-size: 0.9rem;
      color: var(--ion-color-medium-shade, #5f5f5f);
    }
  `,
})
export class CheckoutPageComponent {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  protected readonly $query = toSignal(this.route.queryParamMap, {
    initialValue: this.route.snapshot.queryParamMap,
  });
  protected readonly $selection = computed(() =>
    checkoutSelection(this.$query()),
  );
  protected readonly $founding = computed(() =>
    foundingCheckoutSelection(this.$query()),
  );
  protected readonly $studioOffer = computed(() =>
    studioCheckoutSelection(this.$query()),
  );
  protected readonly foundingTiers = FOUNDING_TIERS;
  protected readonly hostingOffers = HOSTING_OFFERS;
  protected readonly currencies: readonly FoundingCurrency[] = ['EUR', 'USD'];
  protected readonly formatMinor = formatMinor;
  protected readonly landingHref = computed(() =>
    landingRootHref({ queryLang: this.$query().get('lang') }),
  );
  protected readonly pricingHref = computed(() =>
    landingPageHref('pricing/', { queryLang: this.$query().get('lang') }),
  );

  protected readonly scopedShow = computed(() => {
    const q = this.$query();
    return q.getAll('space').length === 1 &&
      q.get('space') &&
      q.getAll('show').length === 1
      ? q.get('show')
      : null;
  });
  // The server's answer opens the packs it sells; this build's own list stays open too.
  protected readonly openPlans = inject(ServedCheckoutPlans);
  protected readonly effectivePlan = computed<CheckoutPlan | undefined>(() => {
    const plan = this.$selection()?.plan;
    if (
      plan === 'single' &&
      !this.openPlans.isOpen('single') &&
      this.openPlans.isOpen('pack1')
    ) {
      return 'pack1';
    }
    return plan;
  });
  protected readonly canContinue = computed(() => {
    const plan = this.effectivePlan();
    return !!plan && this.openPlans.isOpen(plan);
  });
  protected readonly hasInvalidSelection = computed(
    () =>
      !this.$selection() &&
      !this.$founding() &&
      !this.$studioOffer() &&
      (this.$query().has('tier') ||
        this.$query().has('plan') ||
        this.$query().has('founding') ||
        this.$query().has('offer')),
  );
  protected readonly tiers = checkoutTiers;

  protected formatPerShow(price: number): string {
    const euros = Number.isInteger(price) ? price.toString() : price.toFixed(2);
    return `€${euros} per show`;
  }

  protected selectPlan(event: Event): void {
    const plan: unknown = (event as CustomEvent<{ value: unknown }>).detail
      ?.value;
    const selection = this.$selection();
    if (!selection || !isCheckoutPlan(plan) || plan === selection.plan) return;
    this.updateSelection(selection.tier, plan);
  }

  protected selectTier(event: Event): void {
    const tier: unknown = (event as CustomEvent<{ value: unknown }>).detail
      ?.value;
    if (typeof tier !== 'string' || !this.tiers.some(({ id }) => id === tier))
      return;
    const selection = this.$selection();
    if (selection?.tier === tier) return;
    this.updateSelection(
      tier,
      selection?.plan ?? (this.openPlans.isOpen('pack1') ? 'pack1' : 'single'),
    );
  }

  protected selectFoundingTier(event: Event): void {
    const tier: unknown = (event as CustomEvent<{ value: unknown }>).detail
      ?.value;
    if (!isFoundingTierID(tier)) return;
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { founding: tier },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }

  protected selectStudioOffer(offer: HostingOfferVersion): void {
    if (!isHostingOfferVersion(offer)) return;
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { offer },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }

  protected selectCurrency(currency: FoundingCurrency): void {
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { currency: normalizeCurrency(currency) },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }

  private updateSelection(tier: string, plan: CheckoutPlan): void {
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: {
        tier,
        plan,
        lang: this.$query().get('lang'),
        space: this.$query().get('space'),
        show: this.scopedShow(),
      },
      replaceUrl: true,
    });
  }
}
