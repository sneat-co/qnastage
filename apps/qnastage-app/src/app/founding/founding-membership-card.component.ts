import { HttpErrorResponse } from '@angular/common/http';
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
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { SneatAuthStateService } from '@sneat/auth-core';
import { distinctUntilChanged, map } from 'rxjs';
import {
  formatMinor,
  QNASTAGE_FOUNDING_API,
  QNASTAGE_FOUNDING_REDIRECT,
  type FoundingCurrency,
  type FoundingMeResponse,
  type FoundingTierID,
} from './founding-api';
import { hostedCheckoutURL } from '../purchases/purchase-api';

const tierNames: Readonly<Record<string, string>> = {
  backer: 'AskStage Backer',
  believer: 'AskStage Believer',
  champion: 'AskStage Champion',
};

const upgradePaths: Readonly<Record<string, readonly FoundingTierID[]>> = {
  backer: ['believer', 'champion'],
  believer: ['champion'],
  champion: [],
};

function toMajorUnitsMinor(inputValue: string): number {
  const match = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(inputValue.trim());
  if (!match) return 0;
  return Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'));
}

@Component({
  selector: 'qnastage-founding-membership-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonBadge,
    IonCard,
    IonCardContent,
    IonItemDivider,
    IonLabel,
    RouterLink,
  ],
  styles: `
    .founding-grid {
      display: grid;
      gap: 0.75rem;
    }
    .founding-summary {
      display: flex;
      flex-wrap: wrap;
      gap: 0.75rem;
      align-items: baseline;
    }
    .founding-section {
      border-top: 1px solid rgba(0, 0, 0, 0.08);
      padding-top: 0.75rem;
    }
    .founding-row {
      display: flex;
      flex-wrap: wrap;
      gap: 0.5rem;
      align-items: center;
    }
    .founding-consent {
      display: flex;
      gap: 0.5rem;
      align-items: flex-start;
      margin: 0.5rem 0;
    }
    .founding-actions {
      display: flex;
      flex-wrap: wrap;
      gap: 0.5rem;
    }
    .founding-error {
      color: var(--ion-color-danger, #c5000f);
    }
  `,
  template: `
    <ion-card data-test="founding-membership-card">
      <ion-item-divider color="light">
        <ion-label><h2>Founding Membership</h2></ion-label>
        @if (membership(); as m) {
          <ion-badge
            slot="end"
            data-test="founding-tier-badge"
            [color]="m.status === 'active' ? 'success' : 'medium'"
          >
            {{ tierLabel(m.tier) }} · {{ m.discountBp / 100 }}% lifetime
            discount
          </ion-badge>
        }
      </ion-item-divider>
      <ion-card-content>
        @if (loading()) {
          <p role="status">Loading Founding Membership…</p>
        } @else if (loadError()) {
          <p role="alert" class="founding-error">{{ loadError() }}</p>
        } @else if (me(); as data) {
          @if (data.membership; as m) {
            <div class="founding-grid">
              <div class="founding-summary">
                <strong>{{ tierLabel(m.tier) }}</strong>
                <span>Status: {{ m.status }}</span>
                @if (m.payingSpaceId) {
                  <span data-test="founding-balance">
                    Available founding credits:
                    <strong>{{
                      formatMinor(
                        data.balanceMinor,
                        data.currency || m.currency || 'EUR'
                      )
                    }}</strong>
                  </span>
                } @else {
                  <span data-test="founding-balance-owner-only">
                    Founding credits are held in the original payer's Personal
                    Space wallet.
                  </span>
                }
                <span>Entitled Space: {{ data.foundingSpaceId || spaceId() }}</span>
              </div>

              @if (m.status !== 'active') {
                <p role="status" data-test="founding-inactive-notice">
                  @if (
                    m.status === 'terminated_by_voluntary_refund' ||
                    m.status === 'terminated_dispute_lost' ||
                    m.status === 'withdrawn_statutory'
                  ) {
                    This Founding Membership is terminated ({{ m.status }}).
                    Lifetime preferential pricing no longer applies.
                  } @else {
                    This Founding Membership is currently suspended ({{
                      m.status
                    }}) pending review or resolution.
                  }
                </p>
              } @else {
                @if (availableUpgrades().length) {
                  <section
                    class="founding-section"
                    aria-label="Upgrade Founding Membership"
                  >
                    <h3>Upgrade within offer {{ m.offerVersion }}</h3>
                    <div class="founding-actions">
                      @for (target of availableUpgrades(); track target) {
                        <button
                          type="button"
                          [attr.data-test]="'founding-upgrade-' + target"
                          [disabled]="busy()"
                          (click)="upgrade(target)"
                        >
                          Upgrade to {{ tierLabel(target) }}
                        </button>
                      }
                    </div>
                  </section>
                }

                <section
                  class="founding-section"
                  aria-label="Public Founding Directory"
                >
                  <h3>Public Founding Member Directory</h3>
                  <form (submit)="$event.preventDefault(); saveDirectory()">
                    <label class="founding-consent">
                      <input
                        type="checkbox"
                        data-test="founding-directory-optin"
                        [checked]="directoryOptIn()"
                        (change)="directoryOptIn.set($any($event.target).checked)"
                      />
                      <span>List me in the public AskStage Founding Members Directory</span>
                    </label>
                    <div class="founding-row">
                      <label>
                        Display name
                        <input
                          type="text"
                          data-test="founding-directory-name"
                          [value]="directoryName()"
                          (input)="directoryName.set($any($event.target).value)"
                        />
                      </label>
                      <label>
                        Channel handle (optional)
                        <input
                          type="text"
                          data-test="founding-directory-handle"
                          [value]="directoryHandle()"
                          (input)="directoryHandle.set($any($event.target).value)"
                        />
                      </label>
                      <button
                        type="submit"
                        data-test="founding-directory-save"
                        [disabled]="busy()"
                      >
                        Save directory preference
                      </button>
                    </div>
                  </form>
                </section>

                <section
                  class="founding-section"
                  aria-label="Transfer Founding Membership"
                >
                  <h3>Transfer to a Business Space</h3>
                  <p>
                    Your Founding credits stay in your Personal Space wallet;
                    your lifetime discount entitlement applies to one Space at
                    a time and can be transferred once to a Business Space you
                    own.
                  </p>
                  <form
                    class="founding-row"
                    (submit)="$event.preventDefault(); transferSpace()"
                  >
                    <label>
                      Target Business Space ID
                      <input
                        type="text"
                        data-test="founding-transfer-target"
                        placeholder="business-space-id"
                        [value]="transferTarget()"
                        (input)="transferTarget.set($any($event.target).value)"
                      />
                    </label>
                    <button
                      type="submit"
                      data-test="founding-transfer-submit"
                      [disabled]="busy() || !transferTarget().trim()"
                    >
                      Transfer membership
                    </button>
                  </form>
                </section>

                @if (m.payingSpaceId) {
                  <section
                    class="founding-section"
                    aria-label="Refund unused founding credits"
                  >
                    <h3>Request refund of unused founding credits</h3>
                    <p data-test="founding-refundable-balance">
                      Remaining refundable Founding balance:
                      <strong>{{
                        formatMinor(
                          data.balanceMinor,
                          data.currency || m.currency || 'EUR'
                        )
                      }}</strong>
                    </p>
                    <form (submit)="$event.preventDefault(); submitRefund()">
                      <div class="founding-row">
                        <label>
                          Amount ({{ data.currency || m.currency || 'EUR' }})
                          <input
                            type="text"
                            data-test="founding-refund-amount"
                            [value]="refundAmountText()"
                            (input)="
                              refundAmountText.set($any($event.target).value)
                            "
                          />
                        </label>
                        <label>
                          Reason
                          <select
                            data-test="founding-refund-reason"
                            [value]="refundReason()"
                            (change)="
                              refundReason.set($any($event.target).value)
                            "
                          >
                            <option value="voluntary_founding_refund">
                              Voluntary refund of unused Founding credits
                            </option>
                            <option value="withdrawn_statutory">
                              EU 14-day statutory withdrawal (before any credits
                              are used)
                            </option>
                          </select>
                        </label>
                      </div>
                      <label class="founding-consent">
                        <input
                          type="checkbox"
                          data-test="founding-refund-consent"
                          [checked]="refundConsent()"
                          (change)="
                            refundConsent.set($any($event.target).checked)
                          "
                        />
                        <span>
                          I understand that requesting a voluntary refund of
                          unused Founding Membership credits permanently
                          terminates my Founding Membership and lifetime
                          discount, and I cannot rejoin the Founding programme
                          after a voluntary refund.
                        </span>
                      </label>
                      <button
                        type="submit"
                        data-test="founding-refund-submit"
                        [disabled]="!canRefund()"
                      >
                        Confirm refund and terminate membership
                      </button>
                    </form>
                  </section>
                } @else {
                  <p data-test="founding-refund-payer-only">
                    Only the original payer can request a voluntary refund of
                    unused Founding credits from their Personal Space.
                  </p>
                }
              }
            </div>
          } @else if (hasTerminatedHistory()) {
            <p role="status" data-test="founding-terminated-notice">
              Your previous Founding Membership was terminated or withdrawn, so
              lifetime preferential pricing no longer applies on this account.
            </p>
          } @else {
            <p data-test="founding-nonmember-cta">
              Every euro you contribute becomes prepaid AskStage credits, paired
              with permanent lifetime savings of 20%, 30%, or 50% on standard
              hosting plans.
            </p>
            <div class="founding-actions">
              <a
                routerLink="/checkout"
                [queryParams]="{ founding: 'champion', space: spaceId() || null }"
                >Become a Founding Member</a
              >
              <a href="/founding-membership/">Compare Backer, Believer & Champion</a>
            </div>
          }

          @if (actionNotice()) {
            <p role="status" data-test="founding-notice">{{ actionNotice() }}</p>
          }
          @if (actionError()) {
            <p role="alert" class="founding-error" data-test="founding-error">
              {{ actionError() }}
            </p>
          }
        } @else {
          <p data-test="founding-nonmember-cta">
            Sign in or select a team to view your Founding Membership status, or
            <a routerLink="/checkout" [queryParams]="{ founding: 'champion' }"
              >explore Founding Membership tiers</a
            >.
          </p>
        }
      </ion-card-content>
    </ion-card>
  `,
})
export class FoundingMembershipCardComponent {
  readonly spaceId = input<string | undefined>(undefined);

  private readonly api = inject(QNASTAGE_FOUNDING_API);
  private readonly redirect = inject(QNASTAGE_FOUNDING_REDIRECT);
  private readonly auth = inject(SneatAuthStateService, { optional: true });

  private readonly uid = signal<string | undefined>(undefined);
  protected readonly loading = signal(false);
  protected readonly busy = signal(false);
  protected readonly loadError = signal('');
  protected readonly actionNotice = signal('');
  protected readonly actionError = signal('');
  protected readonly me = signal<FoundingMeResponse | undefined>(undefined);

  protected readonly directoryOptIn = signal(false);
  protected readonly directoryName = signal('');
  protected readonly directoryHandle = signal('');
  protected readonly transferTarget = signal('');
  protected readonly refundAmountText = signal('');
  protected readonly refundReason = signal('voluntary_founding_refund');
  protected readonly refundConsent = signal(false);

  protected readonly membership = computed(() => this.me()?.membership);
  protected readonly availableUpgrades = computed<readonly FoundingTierID[]>(
    () => upgradePaths[this.membership()?.tier ?? ''] ?? [],
  );
  protected readonly hasTerminatedHistory = computed(() => {
    const terminated = this.me()?.terminated;
    return !!terminated && Object.keys(terminated).length > 0;
  });
  protected readonly canRefund = computed(() => {
    const m = this.membership();
    if (
      !m ||
      m.status !== 'active' ||
      !m.payingSpaceId ||
      this.busy() ||
      !this.refundConsent()
    ) {
      return false;
    }
    const minor = toMajorUnitsMinor(this.refundAmountText());
    return minor > 0 && minor <= (this.me()?.balanceMinor ?? 0);
  });

  protected readonly formatMinor = formatMinor;

  private loadSeq = 0;

  constructor() {
    if (this.auth?.authUser) {
      this.auth.authUser
        .pipe(
          map((u) => (u && !u.isAnonymous ? u.uid : undefined)),
          distinctUntilChanged(),
          takeUntilDestroyed(),
        )
        .subscribe((uid) => this.uid.set(uid));
    }

    effect(() => {
      const space = this.spaceId();
      const user = this.uid();
      if (!space && !user) {
        this.me.set(undefined);
        this.loadError.set('');
        return;
      }
      untracked(() => {
        void this.refresh(space);
      });
    });
  }

  protected tierLabel(tier: string): string {
    return tierNames[tier] ?? tier;
  }

  async refresh(space = this.spaceId()): Promise<void> {
    const seq = ++this.loadSeq;
    this.loading.set(true);
    this.loadError.set('');
    try {
      const res = await this.api.me(space);
      if (seq !== this.loadSeq) return;
      this.me.set(res);
      const m = res.membership;
      this.directoryOptIn.set(Boolean(m?.directoryOptIn));
      this.directoryName.set(m?.displayName ?? '');
      this.directoryHandle.set(m?.channelHandle ?? '');
      this.refundConsent.set(false);
    } catch (err) {
      if (seq !== this.loadSeq) return;
      this.loadError.set(
        err instanceof HttpErrorResponse && err.status === 401
          ? 'Sign in to view your Founding Membership.'
          : 'Could not load Founding Membership details.',
      );
    } finally {
      if (seq === this.loadSeq) this.loading.set(false);
    }
  }

  protected async upgrade(targetTier: FoundingTierID): Promise<void> {
    const m = this.membership();
    const entitleSpace = this.me()?.foundingSpaceId || this.spaceId() || '';
    if (!m || !entitleSpace || this.busy()) return;
    this.busy.set(true);
    this.actionError.set('');
    this.actionNotice.set('');
    try {
      const origin = typeof window !== 'undefined' ? window.location.origin : 'https://askstage.tv';
      const cur: FoundingCurrency =
        (m.currency || '').toUpperCase() === 'USD' ? 'USD' : 'EUR';
      const billingCountry = cur === 'USD' ? 'US' : 'IE';
      const res = await this.api.checkout({
        spaceId: entitleSpace,
        payingSpaceId: m.payingSpaceId || undefined,
        campaignId: m.campaignId || 'founding-v1',
        tier: targetTier,
        billingCountry,
        currency: cur,
        upgrade: true,
        successUrl: `${origin}/app/purchases?foundingUpgrade=success`,
        cancelUrl: `${origin}/app/purchases?foundingUpgrade=cancel`,
      });
      if (res.checkoutUrl) {
        const safeUrl = hostedCheckoutURL(res.checkoutUrl);
        this.actionNotice.set(`Redirecting to Stripe Checkout for ${this.tierLabel(targetTier)}…`);
        this.redirect(safeUrl);
      } else {
        this.actionNotice.set(
          `Upgrade order ${res.order.orderId} created.`,
        );
      }
    } catch {
      this.actionError.set('Could not start tier upgrade. Try again.');
    } finally {
      this.busy.set(false);
    }
  }

  protected async saveDirectory(): Promise<void> {
    const space = this.me()?.foundingSpaceId || this.spaceId() || '';
    if (!space || this.busy()) return;
    this.busy.set(true);
    this.actionError.set('');
    this.actionNotice.set('');
    try {
      const res = await this.api.directoryOptIn({
        spaceId: space,
        optIn: this.directoryOptIn(),
        displayName: this.directoryName().trim(),
        channelHandle: this.directoryHandle().trim(),
      });
      this.actionNotice.set(
        res.optIn
          ? 'Listed in the public Founding Members Directory.'
          : 'Removed from the public Founding Members Directory.',
      );
    } catch {
      this.actionError.set('Could not update directory listing.');
    } finally {
      this.busy.set(false);
    }
  }

  protected async transferSpace(): Promise<void> {
    const fromSpaceId = this.me()?.foundingSpaceId || this.spaceId() || '';
    const toSpaceId = this.transferTarget().trim();
    if (!fromSpaceId || !toSpaceId || this.busy()) return;
    this.busy.set(true);
    this.actionError.set('');
    this.actionNotice.set('');
    try {
      await this.api.transfer({ fromSpaceId, toSpaceId });
      this.transferTarget.set('');
      this.actionNotice.set(`Transferred Founding Membership to ${toSpaceId}.`);
      await this.refresh(toSpaceId);
    } catch {
      this.actionError.set(
        'Could not transfer membership. Verify ownership of the target Business Space.',
      );
    } finally {
      this.busy.set(false);
    }
  }

  protected async submitRefund(): Promise<void> {
    const m = this.membership();
    const entitleSpaceId = this.me()?.foundingSpaceId || this.spaceId() || '';
    if (!this.canRefund() || !m || !m.payingSpaceId || !entitleSpaceId) return;
    const amountMinor = toMajorUnitsMinor(this.refundAmountText());
    this.busy.set(true);
    this.actionError.set('');
    this.actionNotice.set('');
    try {
      const requestId = `req_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 10)}`;
      const res = await this.api.refund({
        payingSpaceId: m.payingSpaceId,
        entitleSpaceId,
        currency: this.me()?.currency || m.currency || 'EUR',
        amountMinor,
        foundingConsent: true,
        foundingReason: this.refundReason().trim() || 'voluntary_founding_refund',
        requestId,
      });
      this.refundAmountText.set('');
      this.refundConsent.set(false);
      this.actionNotice.set(`Refund request submitted (${res.outcome}).`);
      await this.refresh(entitleSpaceId);
    } catch {
      this.actionError.set(
        'Could not submit refund request. Check the amount, withdrawal eligibility, and that no active shows or pending obligations remain.',
      );
    } finally {
      this.busy.set(false);
    }
  }
}
