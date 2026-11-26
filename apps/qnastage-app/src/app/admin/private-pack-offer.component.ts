import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  inject,
  output,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonCardHeader } from '@ionic/angular/ion-card-header';
import { IonCardTitle } from '@ionic/angular/ion-card-title';
import { IonInput } from '@ionic/angular/ion-input';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { CopyLinkComponent } from '@sneat/extension-qnastage';
import {
  euros,
  privatePackPlans,
  QNASTAGE_ADMIN_API,
  type AssignPrivatePackOffer,
  type PrivatePackOffer,
  type PrivatePackPlan,
  type UserFacts,
} from './admin-api';

@Component({
  selector: 'qnastage-admin-private-pack-offer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    IonButton,
    IonCard,
    IonCardContent,
    IonCardHeader,
    IonCardTitle,
    IonInput,
    IonSelect,
    IonSelectOption,
    CopyLinkComponent,
  ],
  template: `
    <ion-card>
      <ion-card-header>
        <ion-card-title>Private pack offer</ion-card-title>
      </ion-card-header>
      <ion-card-content>
        <form (ngSubmit)="findAccount()">
          <ion-input
            name="email"
            type="email"
            label="QnAStage sign-in email"
            labelPlacement="stacked"
            [ngModel]="email()"
            (ngModelChange)="editEmail($event)"
            [disabled]="busy()"
            required
          />
          <ion-button type="submit" [disabled]="busy() || !email().trim()">
            Find account
          </ion-button>
        </form>
        @if (account(); as buyer) {
          <p>
            {{ buyer.name || buyer.email }} · {{ buyer.email || buyer.userID }}
          </p>
          <form (ngSubmit)="assign(buyer)">
            <ion-select
              name="plan"
              label="Show pack"
              labelPlacement="stacked"
              [(ngModel)]="plan"
              [disabled]="busy()"
            >
              @for (pack of packs; track pack.id) {
                <ion-select-option [value]="pack.id">{{
                  pack.label
                }}</ion-select-option>
              }
            </ion-select>
            <ion-input
              name="total"
              type="text"
              inputmode="decimal"
              label="Total to pay (EUR)"
              labelPlacement="stacked"
              [(ngModel)]="total"
              [disabled]="busy()"
              required
            />
            <ion-button type="submit" [disabled]="busy() || paidMinor() < 50">
              Assign one-use offer
            </ion-button>
          </form>
        }
        @if (busy()) {
          <p role="status">Working…</p>
        }
        @if (error()) {
          <p role="alert">{{ error() }}</p>
        }
        @if (created(); as offer) {
          <p role="status">
            Assigned {{ offerLabel(offer.plan) }} for
            {{ price(offer.paidMinor) }}. Send the checkout link to the account
            holder.
          </p>
          <qnastage-copy-link [url]="checkoutLink(offer)" />
        }
      </ion-card-content>
    </ion-card>
  `,
})
export class AdminPrivatePackOfferComponent {
  private readonly api = inject(QNASTAGE_ADMIN_API);
  readonly refused = output<HttpErrorResponse>();
  protected readonly packs = privatePackPlans;
  protected readonly price = euros;
  protected readonly email = signal('');
  protected readonly account = signal<UserFacts | undefined>(undefined);
  protected readonly created = signal<PrivatePackOffer | undefined>(undefined);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected plan: PrivatePackPlan = 'pack5';
  protected total = '1.00';
  private attempt?: AssignPrivatePackOffer;

  protected editEmail(email: string): void {
    this.email.set(email);
    this.account.set(undefined);
    this.created.set(undefined);
    this.error.set('');
    this.attempt = undefined;
  }

  protected paidMinor(): number {
    const text = this.total.trim();
    if (!/^\d{1,5}(?:[.,]\d{1,2})?$/.test(text)) return 0;
    const [whole, fraction = ''] = text.split(/[.,]/);
    return Number(whole) * 100 + Number(fraction.padEnd(2, '0'));
  }

  protected async findAccount(): Promise<void> {
    const email = this.email().trim();
    if (!email || this.busy()) return;
    this.account.set(undefined);
    this.created.set(undefined);
    this.error.set('');
    this.busy.set(true);
    try {
      const { users } = await this.api.lookup({ email });
      const buyer = users.length === 1 ? users[0].user : undefined;
      if (!buyer?.emailVerified) {
        this.error.set(
          'No account with that verified sign-in email was found.',
        );
        return;
      }
      this.account.set(buyer);
    } catch (error) {
      this.showError(error, 'Could not look up the account.');
    } finally {
      this.busy.set(false);
    }
  }

  protected async assign(buyer: UserFacts): Promise<void> {
    const email = this.email().trim();
    const paidMinor = this.paidMinor();
    if (this.busy() || this.account() !== buyer || paidMinor < 50) return;
    const previous = this.attempt;
    const requestID =
      previous?.email === email &&
      previous.userID === buyer.userID &&
      previous.plan === this.plan &&
      previous.paidMinor === paidMinor
        ? previous.requestID
        : globalThis.crypto.randomUUID();
    const request = {
      email,
      userID: buyer.userID,
      plan: this.plan,
      paidMinor,
      requestID,
    };
    this.attempt = request;
    this.busy.set(true);
    this.error.set('');
    try {
      this.created.set(await this.api.assignPrivatePackOffer(request));
      this.account.set(undefined);
    } catch (error) {
      this.showError(error, 'Could not assign the offer.');
    } finally {
      this.busy.set(false);
    }
  }

  protected offerLabel(plan: PrivatePackPlan): string | undefined {
    return this.packs.find((pack) => pack.id === plan)?.label;
  }

  protected checkoutLink(offer: PrivatePackOffer): string {
    const url = new URL('/purchases', globalThis.location.origin);
    url.searchParams.set('plan', offer.plan);
    url.searchParams.set('tier', '0');
    url.searchParams.set('packOffer', offer.id);
    return url.href;
  }

  private showError(error: unknown, fallback: string): void {
    if (
      error instanceof HttpErrorResponse &&
      [401, 403].includes(error.status)
    ) {
      this.refused.emit(error);
      return;
    }
    this.error.set(fallback);
  }
}
