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
import { firstValueFrom, isObservable } from 'rxjs';
import { checkoutSelection, type CheckoutPlan } from './checkout-selection';

/** Plans whose new-buyer flow this build offers (the local TEST build). The server verifies every purchase. */
export const ASKSTAGE_OPEN_CHECKOUT_PLANS = new InjectionToken<
  readonly CheckoutPlan[]
>('ASKSTAGE_OPEN_CHECKOUT_PLANS', { providedIn: 'root', factory: () => [] });

export function checkoutOpen(
  plans: readonly CheckoutPlan[],
  plan: CheckoutPlan,
): boolean {
  return Array.isArray(plans) && plans.includes(plan);
}

/** The only plans the server's answer can open: plans and single shows have no LIVE rail. */
const servablePlans: readonly CheckoutPlan[] = ['pack5', 'pack10'];

/** Reads the server's admission answer (GET askstage/checkout_plans, public). */
export const ASKSTAGE_CHECKOUT_PLANS_ANSWER = new InjectionToken<
  () => Promise<unknown>
>('ASKSTAGE_CHECKOUT_PLANS_ANSWER', {
  providedIn: 'root',
  factory: () => {
    const injector = inject(Injector);
    return () =>
      firstValueFrom(
        injector
          .get(SneatApiService)
          .getAsAnonymous<unknown>('askstage/checkout_plans'),
      );
  },
});

/**
 * The server's admission answer (GET askstage/checkout_plans): the packs it
 * sells now. Until it answers, or when it fails, nothing extra is open.
 */
@Injectable({ providedIn: 'root' })
export class ServedCheckoutPlans {
  private readonly answer = inject(ASKSTAGE_CHECKOUT_PLANS_ANSWER);
  private readonly local = inject(ASKSTAGE_OPEN_CHECKOUT_PLANS);
  private readonly served = signal<readonly CheckoutPlan[]>([]);
  private loading?: Promise<void>;

  constructor() {
    void this.load();
  }

  /** Loads the answer once; a failed load is retried on the next call. */
  load(): Promise<void> {
    this.loading ??= this.fetch().catch(() => {
      this.loading = undefined;
    });
    return this.loading;
  }

  /** Open when this build or the server's answer names the plan. */
  isOpen(plan: CheckoutPlan): boolean {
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
