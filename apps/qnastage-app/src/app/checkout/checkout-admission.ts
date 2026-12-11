import {
  inject,
  Injectable,
  InjectionToken,
  Injector,
  runInInjectionContext,
  signal,
} from '@angular/core';
import { Router, type CanActivateFn } from '@angular/router';
import { SneatApiService } from '@sneat/api';
import { sneatAuthGuard } from '@sneat/auth-core';
import { firstValueFrom, isObservable, timeout } from 'rxjs';
import {
  checkoutSelection,
  hostingPacks,
  packPlans,
  type CheckoutPlan,
  type HostingPack,
} from './checkout-selection';

type OfferedPlan = CheckoutPlan | HostingPack;

/** Plans whose new-buyer flow this build offers (the local TEST build). The server verifies every purchase. */
export const QNASTAGE_OPEN_CHECKOUT_PLANS = new InjectionToken<
  readonly OfferedPlan[]
>('QNASTAGE_OPEN_CHECKOUT_PLANS', { providedIn: 'root', factory: () => [] });

export function checkoutOpen(
  plans: readonly OfferedPlan[],
  plan: OfferedPlan,
): boolean {
  return Array.isArray(plans) && plans.includes(plan);
}

/** The only plans the server's answer can open: recurring plans and legacy single-show rail have no LIVE rail. */
const servablePlans: readonly OfferedPlan[] = [
  ...packPlans,
  ...hostingPacks.map((pack) => pack.key),
];

/** How long a navigation waits for the answer; a slower answer leaves plans closed. */
const answerTimeoutMs = 5000;
/** After a failed answer, the next load waits this long before asking again. */
const retryAfterMs = 30000;

/** Reads the server's admission answer (GET qnastage/checkout_plans, public). */
export const QNASTAGE_CHECKOUT_PLANS_ANSWER = new InjectionToken<
  () => Promise<unknown>
>('QNASTAGE_CHECKOUT_PLANS_ANSWER', {
  providedIn: 'root',
  factory: () => {
    const injector = inject(Injector);
    return () =>
      firstValueFrom(
        injector
          .get(SneatApiService)
          .getAsAnonymous<unknown>('qnastage/checkout_plans')
          .pipe(timeout(answerTimeoutMs)),
      );
  },
});

/**
 * The server's admission answer (GET qnastage/checkout_plans): the packs it
 * sells now. Until it answers, or when it fails, nothing extra is open.
 */
@Injectable({ providedIn: 'root' })
export class ServedCheckoutPlans {
  private readonly answer = inject(QNASTAGE_CHECKOUT_PLANS_ANSWER);
  private readonly local = inject(QNASTAGE_OPEN_CHECKOUT_PLANS);
  private readonly served = signal<readonly OfferedPlan[]>([]);
  private loading?: Promise<void>;

  constructor() {
    void this.load();
  }

  private retryAt = 0;

  /** Loads the answer once; a failed load is retried after a short pause. */
  load(): Promise<void> {
    if (!this.loading && Date.now() < this.retryAt) return Promise.resolve();
    this.loading ??= this.fetch().catch(() => {
      this.loading = undefined;
      this.retryAt = Date.now() + retryAfterMs;
    });
    return this.loading;
  }

  /** Open when this build or the server's answer names the plan. */
  isOpen(plan: OfferedPlan): boolean {
    return checkoutOpen(this.local, plan) || checkoutOpen(this.served(), plan);
  }

  private async fetch(): Promise<void> {
    const answer = (await this.answer()) as { open?: unknown } | null;
    const open = Array.isArray(answer?.open) ? answer.open : [];
    this.served.set(servablePlans.filter((plan) => open.includes(plan)));
  }
}

// Old new-purchase links can arrive directly at the authenticated page. Keep
// account management and provider return URLs on their original signed route.
export const purchaseEntryGuard: CanActivateFn = async (route, state) => {
  const params = route.queryParamMap;
  const offer = checkoutSelection(params);
  const plans = inject(ServedCheckoutPlans);
  const router = inject(Router);
  const injector = inject(Injector);
  if (
    offer &&
    !params.has('packOffer') &&
    params.get('billing') !== '1' &&
    !['success', 'cancel'].includes(params.get('singleShowCheckout') ?? '')
  ) {
    await plans.load();
    if (!plans.isOpen(offer.plan)) {
      return router.createUrlTree(['/checkout'], {
        queryParams: {
          tier: offer.tier,
          plan: offer.plan,
          space: params.get('space'),
          show: params.get('show'),
        },
      });
    }
  }
  const signedIn = runInInjectionContext(injector, () =>
    sneatAuthGuard(route, state),
  );
  return isObservable(signedIn) ? firstValueFrom(signedIn) : signedIn;
};
