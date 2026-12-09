import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  inject,
  output,
  signal,
} from '@angular/core';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import {
  euros,
  QNASTAGE_ADMIN_API,
  type AdminFoundingSummary,
} from './admin-api';

@Component({
  selector: 'qnastage-founding-admin-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonBadge, IonCard, IonCardContent, IonItemDivider, IonLabel],
  styles: `
    .admin-founding-grid {
      display: grid;
      gap: 0.75rem;
    }
    .admin-founding-row {
      display: flex;
      flex-wrap: wrap;
      gap: 0.5rem;
      align-items: center;
    }
    .admin-founding-section {
      border-top: 1px solid rgba(0, 0, 0, 0.08);
      padding-top: 0.75rem;
    }
    .admin-founding-error {
      color: var(--ion-color-danger, #c5000f);
    }
  `,
  template: `
    <ion-card data-test="admin-founding">
      <ion-item-divider color="light">
        <ion-label><h2>Founding Membership campaign</h2></ion-label>
        @if (summary(); as s) {
          <ion-badge
            slot="end"
            data-test="admin-founding-status"
            [color]="s.status === 'active' ? 'success' : 'medium'"
          >
            {{ s.status }}
          </ion-badge>
        }
      </ion-item-divider>
      <ion-card-content>
        @if (loading()) {
          <p role="status">Loading Founding Membership campaign…</p>
        } @else if (error()) {
          <p role="alert" class="admin-founding-error">{{ error() }}</p>
        } @else if (summary(); as s) {
          <div class="admin-founding-grid">
            <p data-test="admin-founding-progress">
              Net progress: <strong>{{ euros(s.netProgressEurCents) }}</strong>
              / {{ euros(s.milestoneEurCents) }}
              @if (s.milestoneReached) {
                <span>(milestone reached)</span>
              }
            </p>
            <div class="admin-founding-row">
              @for (tier of s.tiers; track tier.id) {
                <span data-test="admin-founding-tier">
                  {{ tier.name }}: {{ tier.sold }}/{{ tier.allocated }} sold ({{
                    tier.reserved
                  }}
                  reserved, {{ tier.remaining }} open)
                </span>
              }
            </div>

            <section class="admin-founding-section">
              <h3>Campaign controls</h3>
              <form
                class="admin-founding-row"
                (submit)="$event.preventDefault(); setStatus()"
              >
                <label>
                  Campaign status
                  <select
                    data-test="admin-founding-status-select"
                    [value]="nextStatus()"
                    (change)="nextStatus.set($any($event.target).value)"
                  >
                    <option value="draft">draft</option>
                    <option value="active">active</option>
                    <option value="paused">paused</option>
                    <option value="closed">closed</option>
                  </select>
                </label>
                <button
                  type="submit"
                  data-test="admin-founding-status-submit"
                  [disabled]="busy()"
                >
                  Update status
                </button>
              </form>

              <form
                class="admin-founding-row"
                (submit)="$event.preventDefault(); releaseAllocation()"
              >
                <label>
                  Tier
                  <select
                    data-test="admin-release-tier"
                    [value]="releaseTier()"
                    (change)="releaseTier.set($any($event.target).value)"
                  >
                    <option value="backer">Backer</option>
                    <option value="believer">Believer</option>
                    <option value="champion">Champion</option>
                  </select>
                </label>
                <label>
                  Additional places
                  <input
                    type="number"
                    min="1"
                    data-test="admin-release-places"
                    [value]="releasePlaces()"
                    (input)="releasePlaces.set($any($event.target).value)"
                  />
                </label>
                <button
                  type="submit"
                  data-test="admin-release-submit"
                  [disabled]="busy()"
                >
                  Release allocation
                </button>
              </form>
            </section>

            <section class="admin-founding-section">
              <h3>Out-of-band refund (four-eyes approval)</h3>
              <p>
                A different operator must approve any proposed out-of-band
                refund (enforced server-side from Firebase Auth).
              </p>
              <form
                class="admin-founding-row"
                (submit)="$event.preventDefault(); proposeOOB()"
              >
                <input
                  type="text"
                  placeholder="Entitle Space ID"
                  data-test="admin-oob-space"
                  [value]="oobSpaceId()"
                  (input)="oobSpaceId.set($any($event.target).value)"
                />
                <input
                  type="text"
                  placeholder="Proposal ID"
                  data-test="admin-oob-proposal-id"
                  [value]="oobProposalId()"
                  (input)="oobProposalId.set($any($event.target).value)"
                />
                <input
                  type="text"
                  placeholder="PaymentIntent ID"
                  data-test="admin-oob-pi"
                  [value]="oobPi()"
                  (input)="oobPi.set($any($event.target).value)"
                />
                <input
                  type="number"
                  placeholder="Minor cents"
                  data-test="admin-oob-amount"
                  [value]="oobAmount()"
                  (input)="oobAmount.set($any($event.target).value)"
                />
                <select
                  data-test="admin-oob-currency"
                  [value]="oobCurrency()"
                  (change)="oobCurrency.set($any($event.target).value)"
                >
                  <option value="EUR">EUR</option>
                  <option value="USD">USD</option>
                </select>
                <input
                  type="text"
                  placeholder="Bank reference"
                  data-test="admin-oob-ref"
                  [value]="oobRef()"
                  (input)="oobRef.set($any($event.target).value)"
                />
                <button
                  type="submit"
                  data-test="admin-oob-propose"
                  [disabled]="busy()"
                >
                  Propose OOB refund
                </button>
              </form>

              <form
                class="admin-founding-row"
                (submit)="$event.preventDefault(); approveOOB()"
              >
                <input
                  type="text"
                  placeholder="Entitle Space ID"
                  data-test="admin-oob-approve-space"
                  [value]="approveSpaceId()"
                  (input)="approveSpaceId.set($any($event.target).value)"
                />
                <input
                  type="text"
                  placeholder="PaymentIntent ID"
                  data-test="admin-oob-approve-pi"
                  [value]="approvePi()"
                  (input)="approvePi.set($any($event.target).value)"
                />
                <input
                  type="text"
                  placeholder="Proposal ID"
                  data-test="admin-oob-approve-proposal-id"
                  [value]="approveProposalId()"
                  (input)="approveProposalId.set($any($event.target).value)"
                />
                <button
                  type="submit"
                  data-test="admin-oob-approve"
                  [disabled]="busy()"
                >
                  Approve OOB refund
                </button>
              </form>
            </section>
          </div>
          @if (notice()) {
            <p role="status" data-test="admin-founding-notice">{{ notice() }}</p>
          }
        } @else {
          <p>Founding Membership campaign API is not enabled on this server.</p>
        }
      </ion-card-content>
    </ion-card>
  `,
})
export class FoundingAdminCardComponent {
  readonly refused = output<unknown>();

  private readonly api = inject(QNASTAGE_ADMIN_API);
  protected readonly euros = euros;

  protected readonly loading = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly notice = signal('');
  protected readonly summary = signal<AdminFoundingSummary | undefined>(
    undefined,
  );

  protected readonly nextStatus = signal<'draft' | 'active' | 'paused' | 'closed'>('active');
  protected readonly releaseTier = signal<'backer' | 'believer' | 'champion'>('champion');
  protected readonly releasePlaces = signal('25');

  protected readonly oobSpaceId = signal('');
  protected readonly oobProposalId = signal('');
  protected readonly oobPi = signal('');
  protected readonly oobAmount = signal('');
  protected readonly oobCurrency = signal<'EUR' | 'USD'>('EUR');
  protected readonly oobRef = signal('');

  protected readonly approveSpaceId = signal('');
  protected readonly approvePi = signal('');
  protected readonly approveProposalId = signal('');

  constructor() {
    void this.load();
  }

  async load(): Promise<void> {
    if (!this.api.foundingStatus) return;
    this.loading.set(true);
    this.error.set('');
    try {
      const s = await this.api.foundingStatus('founding-v1');
      this.summary.set(s);
      if (
        s.status === 'draft' ||
        s.status === 'active' ||
        s.status === 'paused' ||
        s.status === 'closed'
      ) {
        this.nextStatus.set(s.status);
      }
    } catch (err) {
      if (
        err instanceof HttpErrorResponse &&
        (err.status === 401 || err.status === 403 || err.status === 404)
      ) {
        this.refused.emit(err);
      } else {
        this.error.set('Could not load Founding Membership campaign status.');
      }
    } finally {
      this.loading.set(false);
    }
  }

  protected async setStatus(): Promise<void> {
    if (!this.api.setFoundingStatus || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.notice.set('');
    try {
      const res = await this.api.setFoundingStatus({
        campaignId: this.summary()?.campaignId || 'founding-v1',
        status: this.nextStatus(),
      });
      this.notice.set(`Campaign status updated to ${res.status}.`);
      await this.load();
    } catch (err) {
      this.refused.emit(err);
      this.error.set('Could not update campaign status.');
    } finally {
      this.busy.set(false);
    }
  }

  protected async releaseAllocation(): Promise<void> {
    if (!this.api.releaseFoundingAllocation || this.busy()) return;
    const places = Number.parseInt(this.releasePlaces(), 10);
    if (!Number.isSafeInteger(places) || places <= 0) {
      this.error.set('Enter a positive number of additional places.');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    this.notice.set('');
    try {
      const res = await this.api.releaseFoundingAllocation({
        campaignId: this.summary()?.campaignId || 'founding-v1',
        tier: this.releaseTier(),
        additionalPlaces: places,
      });
      this.notice.set(
        `Released ${places} places for ${res.tier} (new total ${res.allocated}).`,
      );
      await this.load();
    } catch (err) {
      this.refused.emit(err);
      this.error.set('Could not release allocation.');
    } finally {
      this.busy.set(false);
    }
  }

  protected async proposeOOB(): Promise<void> {
    if (!this.api.proposeFoundingOOBRefund || this.busy()) return;
    const amountMinor = Number.parseInt(this.oobAmount(), 10);
    if (
      !this.oobSpaceId().trim() ||
      !this.oobProposalId().trim() ||
      !this.oobPi().trim() ||
      !Number.isSafeInteger(amountMinor) ||
      amountMinor <= 0 ||
      !this.oobRef().trim()
    ) {
      this.error.set('All out-of-band refund proposal fields are required.');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    this.notice.set('');
    try {
      await this.api.proposeFoundingOOBRefund({
        entitleSpaceId: this.oobSpaceId().trim(),
        proposalId: this.oobProposalId().trim(),
        paymentIntentId: this.oobPi().trim(),
        amountMinor,
        currency: this.oobCurrency(),
        reason: 'voluntary_founding_refund',
        reference: this.oobRef().trim(),
      });
      this.notice.set(`Proposed OOB refund ${this.oobProposalId().trim()}.`);
    } catch (err) {
      this.refused.emit(err);
      this.error.set('Could not propose OOB refund.');
    } finally {
      this.busy.set(false);
    }
  }

  protected async approveOOB(): Promise<void> {
    if (!this.api.approveFoundingOOBRefund || this.busy()) return;
    if (
      !this.approveSpaceId().trim() ||
      !this.approvePi().trim() ||
      !this.approveProposalId().trim()
    ) {
      this.error.set('Enter Space ID, PaymentIntent ID, and Proposal ID.');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    this.notice.set('');
    try {
      const res = await this.api.approveFoundingOOBRefund({
        entitleSpaceId: this.approveSpaceId().trim(),
        paymentIntentId: this.approvePi().trim(),
        proposalId: this.approveProposalId().trim(),
        requestId: `oob_${Date.now().toString(36)}`,
      });
      this.notice.set(`Approved OOB refund (${res.outcome}).`);
    } catch (err) {
      this.refused.emit(err);
      this.error.set('Could not approve OOB refund.');
    } finally {
      this.busy.set(false);
    }
  }
}
