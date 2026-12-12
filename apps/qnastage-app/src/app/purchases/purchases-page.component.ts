import { ServedCheckoutPlans } from '../checkout/checkout-admission';
import { CurrencyPipe, DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  afterNextRender,
  ChangeDetectionStrategy,
  ElementRef,
  Injector,
  NgZone,
  Component,
  computed,
  effect,
  inject,
  type OnDestroy,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { VerifiedPlanCheckoutComponent } from './verified-plan-checkout.component';
import { CardWithdrawalComponent } from './card-withdrawal.component';
import { FoundingMembershipCardComponent } from '../founding/founding-membership-card.component';
import { FoundingCheckoutPanelComponent } from '../founding/founding-checkout-panel.component';
import { SingleShowPickerComponent } from './single-show-picker.component';
import { QNASTAGE_PLANNER, OrganiserSpace } from '@sneat/extension-qnastage';
import { SingleShowCheckoutReturnComponent } from '@sneat/extension-qnastage';
import {
  checkoutTiers,
  hostingPack,
  HOSTING_OFFERS,
  checkoutSelection,
  foundingCheckoutSelection,
  studioCheckoutSelection,
} from '../checkout/checkout-selection';
import {
  planNames,
  needsAudienceVerification,
  PurchaseApi,
  type PurchasePlan,
  type ShowPurchase,
  type BillingSubscription,
  type ReturnQuote,
  type RenewalQuote,
} from './purchase-api';

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    SingleShowCheckoutReturnComponent,
    SingleShowPickerComponent,
    VerifiedPlanCheckoutComponent,
    CardWithdrawalComponent,
    FoundingMembershipCardComponent,
    FoundingCheckoutPanelComponent,
    CurrencyPipe,
    DatePipe,
    RouterLink,
    IonBadge,
    IonCard,
    IonCardContent,
    IonContent,
    IonHeader,
    IonItemDivider,
    IonLabel,
    IonTitle,
    IonToolbar,
  ],
  templateUrl: './purchases-page.component.html',
  styles: `
    main {
      max-width: 40rem;
      margin: auto;
      padding: 1.25rem;
    }
    section {
      border-block-start: 1px solid var(--ion-color-light-shade);
      padding-block: 0.75rem;
    }
    table {
      width: 100%;
      border-collapse: collapse;
    }
    th,
    td {
      text-align: start;
      padding: 0.4rem 0;
    }
    thead {
      border-block-end: 1px solid var(--ion-color-light-shade);
    }
    tbody th {
      font-weight: normal;
    }
    th:last-child,
    td {
      text-align: end;
      font-variant-numeric: tabular-nums;
    }
    label,
    select {
      display: block;
      margin-block: 0.5rem;
    }
    button,
    select {
      font: inherit;
      min-height: 44px;
      padding: 0.5rem 0.85rem;
    }
    button {
      margin: 0.25rem 0.5rem 0.25rem 0;
      border-radius: 0.45rem;
    }
    .return-confirmation {
      margin-block-start: 0.75rem;
      padding-block-start: 0.75rem;
      border-block-start: 1px solid var(--ion-color-light-shade);
    }
    .rights-notice {
      margin-block: 0.5rem;
      padding-inline-start: 0.75rem;
      border-inline-start: 3px solid var(--ion-color-warning);
      color: var(--ion-color-dark);
    }
    .rights-notice--ended {
      border-inline-start-color: var(--ion-color-medium);
    }
    .confirm {
      background: var(--ion-color-primary);
      color: var(--ion-color-primary-contrast);
    }
    [role='alert'] {
      color: var(--ion-color-danger-shade);
    }
  `,
})
export class PurchasesPageComponent implements OnDestroy {
  protected readonly planner = inject(QNASTAGE_PLANNER);
  private readonly api = inject(PurchaseApi);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly params = toSignal(this.route.queryParamMap, {
    initialValue: this.route.snapshot.queryParamMap,
  });
  private readonly uid = toSignal(this.planner.userID);
  private readonly signedIn = toSignal(this.planner.signedIn);
  protected readonly spaces = toSignal(this.planner.spaces);
  protected readonly account = toSignal(this.planner.account);
  private readonly memberSpaces = toSignal(this.planner.memberSpaces);
  private readonly active = signal(true);
  protected readonly singleShowReturn = computed<
    'success' | 'cancel' | undefined
  >(() => {
    const modes = this.params().getAll('singleShowCheckout');
    return modes.length === 1 &&
      (modes[0] === 'success' || modes[0] === 'cancel')
      ? modes[0]
      : undefined;
  });
  protected readonly returnActive = this.active.asReadonly();
  protected readonly billing = computed(
    () => this.params().get('billing') === '1',
  );
  protected readonly space = computed(() => {
    const choices = this.spaces();
    const requested = this.params().get('space');
    if (this.billing()) return requested || undefined;
    return (
      choices?.find((s) => s.id === requested)?.id ??
      (!requested && choices?.length === 1 ? choices[0].id : undefined)
    );
  });
  protected readonly scope = computed(() => {
    const userID = this.uid();
    const spaceID = this.space();
    return this.active() &&
      this.signedIn() &&
      (this.billing() || this.account() === 'ready') &&
      userID &&
      spaceID
      ? { userID, spaceID, billing: this.billing() }
      : undefined;
  });
  private readonly walletPanel = viewChild(CardWithdrawalComponent);
  protected readonly walletUsers = computed(() => {
    const userID = this.uid();
    return this.active() && this.signedIn() && userID && !this.single()
      ? [userID]
      : [];
  });
  protected readonly offer = computed(() => checkoutSelection(this.params()));
  protected readonly foundingSelection = computed(() =>
    foundingCheckoutSelection(this.params()),
  );
  protected readonly studioSelection = computed(() =>
    studioCheckoutSelection(this.params()),
  );
  protected readonly packOffer = computed(() => {
    const ids = this.params().getAll('packOffer');
    const plan = this.offer()?.plan;
    return ids.length === 1 &&
      /^[0-9a-f-]{36}$/.test(ids[0]) &&
      (plan === 'pack1' || plan === 'pack5' || plan === 'pack10')
      ? ids[0]
      : undefined;
  });
  protected readonly invalidPackOffer = computed(
    () => this.params().has('packOffer') && !this.packOffer(),
  );
  // The server's answer opens the packs it sells; this build's own list stays open too.
  private readonly openPlans = inject(ServedCheckoutPlans);
  protected readonly single = computed(
    () =>
      !this.billing() &&
      !this.params().has('packOffer') &&
      this.offer()?.plan === 'single' &&
      this.openPlans.isOpen('single'),
  );
  // The same admission decision governs first-team setup and payment.
  private readonly selectedPlan = computed(() => {
    if (this.invalidPackOffer() || this.foundingSelection()) return undefined;
    const plan = this.studioSelection()?.checkoutPlan ?? this.offer()?.plan;
    return plan && plan !== 'single' && this.openPlans.isOpen(plan)
      ? plan
      : undefined;
  });
  protected readonly firstPurchase = computed(() => {
    const founding = this.foundingSelection();
    const uid = this.uid();
    if (
      !this.active() ||
      !this.signedIn() ||
      !uid ||
      this.account() !== 'ready' ||
      this.spaces()?.length !== 0 ||
      this.memberSpaces() !== 0 ||
      this.billing() ||
      this.params().has('space') ||
      this.invalidPackOffer()
    )
      return undefined;
    if (founding) {
      return JSON.stringify([
        uid,
        'founding',
        founding.tierId,
        founding.currency,
      ]);
    }
    const plan = this.selectedPlan();
    return plan ? JSON.stringify([uid, plan, this.offer()?.tier]) : undefined;
  });
  private readonly setup = signal<
    { purchase: string; failed: boolean } | undefined
  >(undefined);
  protected readonly teamSetup = computed(() => {
    const setup = this.setup();
    return setup && setup.purchase === this.firstPurchase() ? setup : undefined;
  });
  protected async createPurchaseTeam(): Promise<void> {
    const purchase = this.firstPurchase();
    if (!purchase || this.teamSetup()?.failed === false) return;
    const attempt = { purchase, failed: false };
    this.setup.set(attempt);
    try {
      // The shared planner waits for the authenticated owner's Space projection.
      // Its arrival selects the new team on this same purchase URL.
      await this.injector.get(OrganiserSpace).ensure();
      if (this.setup() === attempt) this.setup.set(undefined);
    } catch {
      if (this.setup() === attempt) this.setup.set({ purchase, failed: true });
    }
  }
  protected readonly requestedShow = computed(() => {
    const q = this.params();
    return q.getAll('space').length === 1 &&
      q.get('space') === this.space() &&
      q.getAll('show').length === 1
      ? q.get('show')
      : null;
  });
  protected readonly checkouts = computed(() => {
    const scope = this.scope();
    const offer = this.offer();
    const packOffer = this.packOffer();
    const studio = this.studioSelection();
    const plan = this.selectedPlan();
    if (!scope || scope.billing || !plan) return [];
    return [
      {
        spaceID: scope.spaceID,
        userID: scope.userID,
        plan,
        packOffer,
        current: () =>
          scope === this.scope() &&
          offer === this.offer() &&
          studio === this.studioSelection() &&
          packOffer === this.packOffer() &&
          plan === this.selectedPlan(),
      },
    ];
  });
  protected readonly names = planNames;
  protected readonly hostingPack = hostingPack;
  private readonly listing = signal<
    | {
        scope: { userID: string; spaceID: string };
        rows: ShowPurchase[];
        observation: boolean;
      }
    | undefined
  >(undefined);
  private readonly billingListing = signal<
    { scope: object; rows: BillingSubscription[] } | undefined
  >(undefined);
  protected readonly subscriptions = computed(() => {
    const result = this.billingListing();
    return result && result.scope === this.scope() ? result.rows : undefined;
  });
  protected readonly purchases = computed(() => {
    const listing = this.listing();
    return listing && listing.scope === this.scope() ? listing.rows : undefined;
  });
  protected readonly recoveryPlans = Object.keys(planNames) as PurchasePlan[];
  protected readonly recoveryPlan = signal<PurchasePlan | undefined>(undefined);
  protected readonly canObserve = computed(() => {
    const s = this.scope();
    const listing = this.listing();
    return !!s && !s.billing && listing?.scope === s && listing.observation;
  });
  protected readonly recoveries = computed(() => {
    const s = this.scope();
    const plan = this.recoveryPlan();
    if (!s || !this.canObserve() || !plan) return [];
    return [
      {
        ...s,
        plan,
        current: () =>
          this.scope() === s &&
          this.canObserve() &&
          this.recoveryPlan() === plan,
      },
    ];
  });
  protected isFrozen(purchase: ShowPurchase): boolean {
    return !!(
      purchase.restricted ||
      purchase.disputeOpen ||
      purchase.disputeLost
    );
  }
  protected readonly availableBands = computed(() => {
    const totals = new Map<string, number>();
    for (const purchase of this.purchases() ?? []) {
      if (
        purchase.closed ||
        purchase.expired ||
        this.isFrozen(purchase) ||
        purchase.pendingReturn ||
        !Number.isSafeInteger(purchase.available) ||
        purchase.available <= 0
      )
        continue;
      const key = hostingPack(purchase.plan)?.offer.version ?? purchase.tier;
      totals.set(key, (totals.get(key) ?? 0) + purchase.available);
    }
    return [
      ...checkoutTiers,
      ...HOSTING_OFFERS.map(({ version, label }) => ({ id: version, label })),
    ]
      .map((tier) => ({
        ...tier,
        count: totals.get(tier.id) ?? 0,
      }))
      .filter((band) => band.count > 0);
  });
  protected readonly hasAudienceBands = computed(() =>
    this.availableBands().some((band) => this.audience(band.id)),
  );
  protected readonly hasHostingPacks = computed(() =>
    this.availableBands().some((band) => !this.audience(band.id)),
  );
  protected readonly availableTotal = computed(() =>
    this.availableBands().reduce((n, band) => n + band.count, 0),
  );
  protected audience(tier: string) {
    return checkoutTiers.find((t) => t.id === tier)?.label;
  }
  protected readonly quote = signal<
    (ReturnQuote & { purchaseID: string }) | undefined
  >(undefined);
  protected readonly audienceReviewPurchase = signal<string | undefined>(
    undefined,
  );
  protected readonly renewals = signal<Readonly<Record<string, RenewalQuote>>>(
    {},
  );
  protected readonly renewalNow = signal(Date.now());
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  private readonly zone = inject(NgZone);
  private expiryTimer?: ReturnType<typeof setTimeout>;
  private readonly fragment = toSignal(this.route.fragment, {
    initialValue: this.route.snapshot.fragment,
  });
  protected readonly requestedPlan = computed(() => {
    const fragment = this.fragment();
    return fragment && /^plan-[A-Za-z0-9_-]{1,128}$/.test(fragment)
      ? fragment.slice(5)
      : undefined;
  });
  protected readonly missingRequestedPlan = computed(() => {
    const id = this.requestedPlan(),
      rows = this.subscriptions();
    return !!id && !!rows && !rows.some((r) => r.purchaseID === id);
  });
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly notice = signal('');
  private sequence = 0;

  constructor() {
    effect(() => {
      const rows = this.subscriptions(),
        id = this.requestedPlan();
      if (id && rows?.some((r) => r.purchaseID === id)) this.focusPlan(id);
    });
    effect(() => {
      this.scope();
      this.single();
      untracked(() => this.reload());
    });
  }

  ionViewWillLeave(): void {
    this.active.set(false);
  }
  ionViewWillEnter(): void {
    this.active.set(true);
  }
  ngOnDestroy(): void {
    clearTimeout(this.expiryTimer);
    this.active.set(false);
  }

  protected openBilling(space: string): void {
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { billing: '1', space: space.trim() || undefined },
    });
  }

  protected choose(event: Event): void {
    const space = (event.target as HTMLSelectElement).value;
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { space, show: null },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }

  protected async reload(keepNotice = false): Promise<void> {
    const version = ++this.sequence;
    clearTimeout(this.expiryTimer);
    this.renewals.set({});
    this.audienceReviewPurchase.set(undefined);
    this.renewalNow.set(Date.now());
    const scope = this.scope();
    this.quote.set(undefined);
    this.error.set('');
    if (!keepNotice) this.notice.set('');
    this.listing.set(undefined);
    this.billingListing.set(undefined);
    this.busy.set(false);
    if (!scope || this.single()) return;
    try {
      if (scope.billing) {
        const result = await this.api.subscriptions(scope.spaceID);
        if (!Array.isArray(result.subscriptions))
          throw new Error('Missing subscriptions');
        if (scope === this.scope() && version === this.sequence) {
          this.billingListing.set({ scope, rows: result.subscriptions });
          this.scheduleExpiry();
        }
        return;
      }
      const result = await this.api.list(scope.spaceID);
      if (!Array.isArray(result.purchases))
        throw new Error('Missing purchases');
      if (scope === this.scope() && version === this.sequence)
        this.listing.set({
          scope,
          rows: result.purchases,
          observation: result.checkoutObservation === true,
        });
    } catch {
      if (scope === this.scope() && version === this.sequence)
        this.error.set('Your purchases could not be loaded. Try again.');
    }
  }

  private async run(
    action: (
      space: string,
      current: () => boolean,
      user: string,
    ) => Promise<void>,
  ): Promise<void> {
    const scope = this.scope();
    if (!scope || this.busy() || (!this.purchases() && !this.subscriptions()))
      return;
    const version = this.sequence;
    const current = () => scope === this.scope() && version === this.sequence;
    this.busy.set(true);
    this.error.set('');
    this.notice.set('');
    this.audienceReviewPurchase.set(undefined);
    try {
      await action(scope.spaceID, current, scope.userID);
    } catch {
      if (current())
        this.error.set(
          'The action could not be confirmed. Retry or refresh your purchases.',
        );
    } finally {
      if (current()) this.busy.set(false);
    }
  }

  // Keep the same operation key across an ambiguous reply and browser refresh.
  private operation(parts: string[]) {
    const key = 'qnastage.purchase.' + JSON.stringify(parts);
    let id = sessionStorage.getItem(key);
    if (!id) {
      id = crypto.randomUUID();
      sessionStorage.setItem(key, id);
    }
    return { id, done: () => sessionStorage.removeItem(key) };
  }

  protected preview(purchase: ShowPurchase): Promise<void> {
    this.quote.set(undefined);
    if (
      purchase.closed ||
      purchase.expired ||
      this.isFrozen(purchase) ||
      purchase.pendingReturn ||
      purchase.reserved > 0
    )
      return Promise.resolve();
    return this.run(async (space, current) => {
      const result = await this.api.quote(space, purchase.purchaseID);
      if (
        !Number.isSafeInteger(result.refundCents) ||
        result.refundCents < 0 ||
        !Number.isSafeInteger(result.remaining) ||
        result.remaining < 0 ||
        !result.revision
      )
        throw new Error('Invalid quote');
      if (current())
        this.quote.set({ ...result, purchaseID: purchase.purchaseID });
    });
  }

  protected confirm(purchase: ShowPurchase): Promise<void> {
    const quote = purchase.pendingReturn
      ? { ...purchase.pendingReturn, purchaseID: purchase.purchaseID }
      : this.quote();
    if (
      !quote ||
      quote.purchaseID !== purchase.purchaseID ||
      quote.refundCents <= 0 ||
      purchase.closed ||
      (purchase.expired && !purchase.pendingReturn) ||
      this.isFrozen(purchase) ||
      purchase.reserved > 0
    )
      return Promise.resolve();
    return this.run(async (space, current, user) => {
      const op = this.operation([
        user,
        space,
        'return',
        purchase.purchaseID,
        quote.revision,
      ]);
      const result = await this.api.confirm(
        space,
        purchase.purchaseID,
        op.id,
        quote.revision,
      );
      if (result.refundCents !== quote.refundCents)
        throw new Error('Unconfirmed amount');
      op.done();
      if (!current()) return;
      this.notice.set(
        'Return confirmed. The amount has been credited to your shared euro balance.',
      );
      void this.walletPanel()?.refresh();
      await this.reload(true);
    });
  }

  private focusPlan(id: string) {
    const scope = this.scope();
    afterNextRender(
      () => {
        if (scope === this.scope() && /^[A-Za-z0-9_-]{1,128}$/.test(id))
          this.host.nativeElement
            .querySelector<HTMLElement>(`[id="plan-${id}"]`)
            ?.focus();
      },
      { injector: this.injector },
    );
  }

  private scheduleExpiry() {
    clearTimeout(this.expiryTimer);
    const now = Date.now();
    this.renewalNow.set(now);
    const ends = (this.subscriptions() ?? [])
      .map((r) => Date.parse(r.periodEnd))
      .filter((n) => n > now);
    if (ends.length)
      this.expiryTimer = this.zone.runOutsideAngular(() =>
        setTimeout(
          () => this.scheduleExpiry(),
          Math.min(Math.min(...ends) - now, 2_000_000_000),
        ),
      );
  }

  protected canReview(row: BillingSubscription): boolean {
    return (
      !!row.renewalDecision &&
      row.renewalDecision !== 'review_unavailable' &&
      row.renewalDecision !== 'payment_unconfirmed' &&
      this.renewalNow() < Date.parse(row.periodEnd) &&
      row.renewing &&
      !!this.subscriptions()?.includes(row)
    );
  }

  private validRenewal(q: RenewalQuote, row: BillingSubscription): boolean {
    return (
      q.purchaseID === row.purchaseID &&
      q.plan === row.plan &&
      Date.parse(q.periodStart) === Date.parse(row.periodEnd) &&
      Date.now() < Date.parse(q.periodStart) &&
      q.currency === 'EUR' &&
      Number.isSafeInteger(q.amountMinor) &&
      q.amountMinor > 0 &&
      Number.isSafeInteger(q.currentAmountMinor) &&
      q.currentAmountMinor > 0 &&
      !!this.audience(q.tier) &&
      /^[0-9a-f]{64}$/.test(q.revision) &&
      ['awaiting_acceptance', 'accepted', 'authorized', 'unchanged'].includes(
        q.decision,
      )
    );
  }

  private showRenewal(row: BillingSubscription, q: RenewalQuote) {
    this.renewals.update((previous) => ({ ...previous, [row.purchaseID]: q }));
    this.focusPlan(row.purchaseID);
  }

  protected reviewRenewal(row: BillingSubscription): Promise<void> {
    if (!this.canReview(row)) return Promise.resolve();
    return this.run(async (space, current) => {
      let q: RenewalQuote;
      try {
        q = await this.api.reviewRenewal(space, row.purchaseID);
      } catch (err) {
        if (!current()) return;
        if (!needsAudienceVerification(err)) throw err;
        this.audienceReviewPurchase.set(row.purchaseID);
        return;
      }
      if (!current()) return;
      if (!this.validRenewal(q, row)) {
        this.error.set(
          'This renewal offer is unavailable. Refresh your subscription billing.',
        );
        return;
      }
      this.showRenewal(row, q);
    });
  }

  protected acceptRenewal(row: BillingSubscription): Promise<void> {
    const shown = this.renewals()[row.purchaseID];
    if (
      !shown ||
      shown.decision !== 'awaiting_acceptance' ||
      !this.canReview(row)
    )
      return Promise.resolve();
    if (!this.validRenewal(shown, row)) {
      this.scheduleExpiry();
      this.error.set(
        'This renewal offer has expired. Refresh your subscription billing.',
      );
      return Promise.resolve();
    }
    return this.run(async (space, current) => {
      this.renewals.update((previous) => {
        const next = { ...previous };
        delete next[row.purchaseID];
        return next;
      });
      try {
        const answer = await this.api.acceptRenewal(
          space,
          row.purchaseID,
          shown.revision,
        );
        if (!current()) return;
        if (
          !this.validRenewal(answer, row) ||
          answer.revision !== shown.revision ||
          answer.amountMinor !== shown.amountMinor ||
          answer.currentAmountMinor !== shown.currentAmountMinor ||
          answer.tier !== shown.tier ||
          !['accepted', 'authorized'].includes(answer.decision)
        )
          throw new Error('Unconfirmed renewal');
        this.showRenewal(row, answer);
        this.notice.set('Your renewal price was accepted.');
      } catch (err) {
        if (!current()) return;
        if (
          err instanceof HttpErrorResponse &&
          [400, 401, 403, 404, 409].includes(err.status)
        ) {
          if (needsAudienceVerification(err)) {
            this.audienceReviewPurchase.set(row.purchaseID);
            return;
          }
          this.error.set(
            err.status === 403 || err.status === 401 || err.status === 404
              ? 'Your account cannot manage this renewal.'
              : 'This renewal offer changed or expired. Review the current price.',
          );
          return;
        }
        // A response can be lost after consent commits. Read the current
        // decision without repeating the customer's acceptance.
        let audienceIssue = needsAudienceVerification(err);
        try {
          const q = await this.api.reviewRenewal(space, row.purchaseID);
          if (current() && this.validRenewal(q, row)) {
            this.showRenewal(row, q);
            if (q.decision === 'awaiting_acceptance') {
              this.notice.set(
                'The current renewal price still needs your acceptance.',
              );
            }
            return;
          }
        } catch (reviewError) {
          if (!current()) return;
          if (
            reviewError instanceof HttpErrorResponse &&
            [401, 403, 404].includes(reviewError.status)
          ) {
            this.error.set(
              'The renewal decision could not be confirmed. Your account cannot read it right now.',
            );
            return;
          }
          audienceIssue ||= needsAudienceVerification(reviewError);
        }
        if (!current()) return;
        if (audienceIssue) this.audienceReviewPurchase.set(row.purchaseID);
        this.error.set(
          'The renewal decision could not be confirmed. Refresh your subscription billing.',
        );
      }
    });
  }

  protected stop(purchase: BillingSubscription): Promise<void> {
    if (!purchase.renewing) return Promise.resolve();
    return this.run(async (space, current, user) => {
      const op = this.operation([
        user,
        space,
        'stop-renewal',
        purchase.purchaseID,
      ]);
      const result = await this.api.stop(space, purchase.purchaseID, op.id);
      if (result.renewing !== false) throw new Error('Unconfirmed renewal');
      op.done();
      if (!current()) return;
      this.notice.set('Renewal stopped. Your paid period continues.');
      await this.reload(true);
    });
  }
}
