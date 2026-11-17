import {
  ChangeDetectionStrategy,
  Component,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { errorCode, errorText } from '../api-errors';
import {
  ASKSTAGE_CALL_IN_SOURCE,
  type CallInOffer,
  type CallInScope,
} from './call-in-source';

@Component({
  selector: 'askstage-host-call-in-offers',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton, IonCard, IonItem, IonItemDivider, IonLabel, IonList],
  template: `
    @if (!$unsupported()) {
      <ion-card>
        <ion-item-divider color="light">
          <ion-label><h2>Call-in offers</h2></ion-label>
        </ion-item-divider>
        <ion-list lines="full">
          @for (offer of $rows(); track offer.questionID) {
            <ion-item>
              <ion-label class="ion-text-wrap">
                <h3>{{ offer.name }}</h3>
                <p>{{ offer.text }}</p>
              </ion-label>
            </ion-item>
          }
          @if ($problem(); as problem) {
            <ion-item role="alert" color="danger"
              ><ion-label class="ion-text-wrap">{{
                problem
              }}</ion-label></ion-item
            >
          } @else if ($loading()) {
            <ion-item role="status"
              ><ion-label>Loading call-in offers…</ion-label></ion-item
            >
          } @else if ($rows().length === 0 && $loaded()) {
            <ion-item role="status">
              <ion-label class="ion-text-wrap">
                @if ($next()) {
                  No offer on this page. Load more to check the next page.
                } @else {
                  No pending call-in offers.
                }
              </ion-label>
            </ion-item>
          }
          <ion-item lines="none">
            <ion-button fill="clear" [disabled]="$loading()" (click)="read()">
              Refresh offers
            </ion-button>
            @if ($next(); as next) {
              <ion-button
                slot="end"
                fill="clear"
                [disabled]="$loading()"
                (click)="read(next)"
              >
                Load more
              </ion-button>
            }
          </ion-item>
        </ion-list>
      </ion-card>
    }
  `,
})
export class HostCallInOffersComponent {
  readonly scope = input.required<CallInScope>();
  private readonly source = inject(ASKSTAGE_CALL_IN_SOURCE);
  private abort?: AbortController;
  private readonly visited = new Set<string>();
  protected readonly $rows = signal<readonly CallInOffer[]>([]);
  protected readonly $next = signal<string | undefined>(undefined);
  protected readonly $problem = signal<string | undefined>(undefined);
  protected readonly $loading = signal(false);
  protected readonly $loaded = signal(false);
  protected readonly $unsupported = signal(false);

  constructor() {
    effect((onCleanup) => {
      const scope = this.scope();
      untracked(() => {
        this.abort = new AbortController();
        this.clear();
        this.$problem.set(undefined);
        this.$unsupported.set(false);
        this.$loading.set(false);
        if (scope.current()) void this.read();
      });
      onCleanup(() => {
        this.abort?.abort();
        this.clear();
      });
    });
  }

  private clear(): void {
    this.visited.clear();
    this.$rows.set([]);
    this.$next.set(undefined);
    this.$loaded.set(false);
  }

  protected async read(after?: string): Promise<void> {
    const scope = this.scope();
    const abort = this.abort;
    const current = () =>
      this.abort === abort &&
      !abort?.signal.aborted &&
      this.scope() === scope &&
      scope.current();
    if (!abort || !current() || this.$loading()) return;
    this.$loading.set(true);
    this.$problem.set(undefined);
    try {
      const page = await this.source.offers(scope.code, after, abort.signal);
      if (!current()) return;
      if (after === undefined) this.clear();
      else this.visited.add(after);
      const rows = new Map(
        this.$rows().map((offer) => [offer.questionID, offer]),
      );
      for (const offer of page.offers) {
        if (offer.eligible && offer.state === 'requested')
          rows.set(offer.questionID, offer);
      }
      this.$rows.set([...rows.values()]);
      this.$loaded.set(true);
      if (page.next && this.visited.has(page.next)) {
        this.$next.set(undefined);
        this.$problem.set(
          'The offer list could not continue. Refresh it to try again.',
        );
      } else {
        this.$next.set(page.next);
      }
    } catch (error) {
      if (!current()) return;
      const code = errorCode(error);
      const http = (error as { status?: number })?.status;
      if (code === 'invalid_state' || code === 'show_ended') {
        this.clear();
        this.$unsupported.set(true);
      } else {
        // An error leaves no verified current list to display.
        this.clear();
        this.$problem.set(
          errorText(
            error,
            http === 401 || http === 403
              ? 'Call-in access changed.'
              : 'Call-in offers could not be loaded.',
          ),
        );
      }
    } finally {
      if (current()) this.$loading.set(false);
    }
  }
}
