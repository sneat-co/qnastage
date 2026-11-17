import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonRadio } from '@ionic/angular/ion-radio';
import { IonRadioGroup } from '@ionic/angular/ion-radio-group';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { checkoutSelection, isCheckoutPlan } from './checkout-selection';

// Entry is the selected audience row on the public pricing site. The Back
// link is a document navigation because the marketing site owns /pricing/.
@Component({
  selector: 'askstage-checkout-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonCard,
    IonContent,
    IonHeader,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonRadio,
    IonRadioGroup,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-title>Checkout</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <main class="checkout">
        <a href="/pricing/">Back to pricing</a>
        <h1>Review your plan</h1>
        @if ($selection(); as selection) {
          <p>{{ selection.audience }} subscribers or followers</p>
          <ion-card>
            <ion-list lines="full">
              <ion-radio-group
                [value]="selection.plan"
                (ionChange)="selectPlan($event)"
              >
                <ion-item-divider color="light">
                  <ion-label><h2>Choose a plan</h2></ion-label>
                </ion-item-divider>
                <ion-item
                  ><ion-radio value="single">Single show</ion-radio></ion-item
                >
                <ion-item-divider color="light"
                  ><ion-label>Show packs</ion-label></ion-item-divider
                >
                <ion-item
                  ><ion-radio value="pack4"
                    >Pack of 4 shows</ion-radio
                  ></ion-item
                >
                <ion-item
                  ><ion-radio value="pack10"
                    >Pack of 10 shows</ion-radio
                  ></ion-item
                >
                <ion-item-divider color="light"
                  ><ion-label>Recurring plans</ion-label></ion-item-divider
                >
                <ion-item
                  ><ion-radio value="weekly"
                    >Weekly · 4 shows every 4 weeks</ion-radio
                  ></ion-item
                >
                <ion-item
                  ><ion-radio value="monthly"
                    >Monthly · 12 shows a year</ion-radio
                  ></ion-item
                >
              </ion-radio-group>
            </ion-list>
          </ion-card>
          <section
            aria-labelledby="checkout-total"
            aria-live="polite"
            aria-atomic="true"
          >
            <h2 id="checkout-total">Total to pay</h2>
            <p class="total">
              <strong>€{{ selection.total }}</strong>
              @switch (selection.plan) {
                @case ('weekly') {
                  <span>every 4 weeks</span>
                }
                @case ('monthly') {
                  <span>billed yearly</span>
                }
                @default {
                  <span>one-time payment</span>
                }
              }
            </p>
          </section>
          <p>Payment is currently unavailable.</p>
        } @else {
          <p role="alert">
            This link has an invalid audience level or plan. Choose a level on
            the pricing page.
          </p>
        }
      </main>
    </ion-content>
  `,
  styles: `
    .checkout {
      max-width: 38rem;
      margin-inline: auto;
      padding: 1.25rem 1rem 2rem;
    }
    ion-card {
      margin-inline: 0;
    }
    ion-radio {
      width: 100%;
      min-height: 2.75rem;
      white-space: normal;
    }
    .total {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: 0.5rem;
    }
    .total strong {
      font-size: 1.5rem;
    }
  `,
})
export class CheckoutPageComponent {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly $query = toSignal(this.route.queryParamMap, {
    initialValue: this.route.snapshot.queryParamMap,
  });
  protected readonly $selection = computed(() =>
    checkoutSelection(this.$query()),
  );

  protected selectPlan(event: Event): void {
    const plan: unknown = (event as CustomEvent<{ value: unknown }>).detail
      ?.value;
    const selection = this.$selection();
    if (!selection || !isCheckoutPlan(plan) || plan === selection.plan) return;
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { tier: selection.tier, plan },
      replaceUrl: true,
    });
  }
}
