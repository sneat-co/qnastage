import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from './single-show-checkout-api';
import { QNASTAGE_SINGLE_SHOW_RETURN_STORE } from './single-show-checkout-return';

/** Existing /purchases route owns both statically registered TEST return URLs. */
@Component({
  selector: 'qnastage-single-show-checkout-return',
  imports: [RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (enabled && active()) {
      <section data-test="single-show-checkout-return">
        <h2>
          {{
            outcome() === 'cancel'
              ? 'Back from TEST checkout'
              : 'Check your TEST checkout'
          }}
        </h2>
        <p>
          Open your show to check its latest verified status. Returning from
          checkout does not confirm payment.
        </p>
        @if (context(); as record) {
          <button type="button" (click)="returnToShow()">
            Return to your show
          </button>
        } @else {
          <p>No recent checkout is available for this account in this tab.</p>
          <a routerLink="/studio">My shows</a>
        }
      </section>
    }
  `,
})
export class SingleShowCheckoutReturnComponent {
  readonly outcome = input.required<'success' | 'cancel'>();
  readonly active = input(true);
  protected readonly enabled = inject(
    QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
  );
  private readonly viewer = inject(QNASTAGE_AUDIENCE_VIEWER);
  private readonly userID = toSignal(this.viewer.userID);
  private readonly signedIn = toSignal(this.viewer.signedIn);
  private readonly store = inject(QNASTAGE_SINGLE_SHOW_RETURN_STORE);
  private readonly router = inject(Router);
  private readonly refresh = signal(0);
  protected readonly context = computed(() => {
    this.refresh();
    const userID = this.userID();
    return this.enabled && this.active() && this.signedIn() && userID
      ? this.store.read(userID)
      : undefined;
  });
  protected returnToShow(): void {
    this.refresh.update((n) => n + 1);
    const record = this.context();
    if (!record) return;
    if (record.handle) {
      void this.router.navigate(['/studio/p', record.handle, record.code], {
        queryParams: {
          singleTier: record.tier,
          space: record.spaceID,
          show: record.showID,
        },
        replaceUrl: true,
      });
    } else {
      void this.router.navigate(['/studio'], {
        replaceUrl: true,
      });
    }
  }
}
