import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  Injectable,
  InjectionToken,
  Injector,
  signal,
  untracked,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { SneatApiService } from '@sneat/api';
import { AMASTAGE_PLANNER, OrganiserSpace } from '@sneat/extension-amastage';
import { firstValueFrom, map } from 'rxjs';

import { checkoutTiers } from '../checkout/checkout-selection';

// /free/{code}: a free-show code's claim page (admin section 2). Flow:
//   the admin's link ──▶ /free/{code} (sign-in first: sneatAuthGuard)
//   /free/{code} ──Claim──▶ stays; "N free shows are yours" with
//     "Plan a show" ──▶ /studio/show/new?space=  and  "My shows" ──▶ /studio?space=
//   no team yet ──Claim──▶ the organiser team is made, then the claim
//   a refusal ──▶ stays, says why (another account, channel not linked,
//     already claimed, revoked or expired)
// The server decides everything: the code's target, the verified email or
// channel, and the team's planner role.

export interface FreeShowsClaimed {
  code: string;
  spaceID: string;
  units: number;
  band: string;
  periodEnd: string;
}

export interface FreeShowsApi {
  claim(code: string, spaceID: string): Promise<FreeShowsClaimed>;
}

@Injectable({ providedIn: 'root' })
export class SneatFreeShowsApi implements FreeShowsApi {
  private readonly api = inject(SneatApiService);
  claim = (code: string, spaceID: string) =>
    firstValueFrom(
      this.api.post<FreeShowsClaimed>('amastage/claim_free_shows', {
        code,
        spaceID,
      }),
    );
}

export const AMASTAGE_FREE_SHOWS_API = new InjectionToken<FreeShowsApi>(
  'AMASTAGE_FREE_SHOWS_API',
  { providedIn: 'root', factory: () => inject(SneatFreeShowsApi) },
);

/** What a refused claim says, by the server's error code. */
const REFUSALS: Record<string, string> = {
  free_shows_not_yours:
    'This code is for another account or channel. Sign in with the email it was sent to, or as the verified owner of the channel.',
  channel_not_linked:
    'Link the channel to this team in Studio, then claim the code again.',
  free_shows_claimed: 'This code was already claimed.',
  free_shows_closed: 'This code was revoked or has expired.',
  free_shows_not_found: 'There is no such code. Check the link.',
  email_not_verified: 'Verify your email address, then claim the code again.',
  discount_checkout_open:
    'You have an open discounted checkout. Finish it, or wait until its hold ends, then claim the code.',
  unauthenticated: 'Sign in again to claim this code.',
  forbidden: 'Only an owner or admin of this team can claim shows for it.',
  free_shows_unavailable:
    'Free-show codes are not available right now. Try again later.',
  // The server mounts no claim route while codes are off.
  not_found: 'Free-show codes are not available right now. Try again later.',
};

/** A link's code: 10 of [A-Z2-9] (backend dbo4invitus.IsFreeShowsID). */
export function normalizeCode(code: string): string | undefined {
  const c = code.trim().toUpperCase();
  return /^[A-Z2-9]{10}$/.test(c) ? c : undefined;
}

function errorCode(err: unknown): string | undefined {
  return err instanceof HttpErrorResponse ? err.error?.error?.code : undefined;
}

export function refusalText(err: unknown): string {
  const code = errorCode(err);
  return (
    (code && REFUSALS[code]) || 'The code could not be claimed. Try again.'
  );
}

@Component({
  selector: 'amastage-free-shows-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DatePipe,
    FormsModule,
    RouterLink,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonMenuButton,
    IonTitle,
    IonContent,
    IonCard,
    IonItemDivider,
    IonItem,
    IonLabel,
    IonButton,
    IonSelect,
    IonSelectOption,
    IonSpinner,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"><ion-menu-button /></ion-buttons>
        <ion-title>Free shows</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <ion-card data-test="free-shows-claim">
        <ion-item-divider color="light">
          <ion-label
            ><h2>Code {{ code() }}</h2></ion-label
          >
        </ion-item-divider>
        @if (claimed(); as c) {
          <ion-item lines="none" data-test="claimed">
            <ion-label class="ion-text-wrap">
              <h3>
                {{ c.units }} free {{ c.units === 1 ? 'show is' : 'shows are' }}
                yours
              </h3>
              <p>
                For an audience of {{ bandText(c.band).toLowerCase() }}.
                Schedule them by {{ c.periodEnd | date: 'MMM d, y' }}.
              </p>
            </ion-label>
          </ion-item>
          <ion-item lines="none">
            <ion-button
              data-test="plan"
              [routerLink]="['/studio/show/new']"
              [queryParams]="{ space: c.spaceID }"
              >Plan a show</ion-button
            >
            <ion-button
              fill="outline"
              data-test="my-shows"
              [routerLink]="['/studio']"
              [queryParams]="{ space: c.spaceID }"
              >My shows</ion-button
            >
          </ion-item>
        } @else if (account() === 'failed') {
          <ion-item lines="none" color="danger" data-test="account-failed">
            <ion-label>Your account could not be loaded.</ion-label>
            <ion-button slot="end" fill="clear" color="light" (click)="retry()"
              >Retry</ion-button
            >
          </ion-item>
        } @else if (spaces() === undefined) {
          <ion-item lines="none"><ion-spinner /></ion-item>
        } @else {
          <ion-item lines="none">
            <ion-label class="ion-text-wrap">
              Someone at AMAStage gave you free shows. Claim them for your team;
              they work like a show pack, with nothing to pay.
            </ion-label>
          </ion-item>
          @if (spaces()!.length === 1) {
            <ion-item lines="none" data-test="one-team">
              <ion-label>For your team {{ spaces()![0].title }}</ion-label>
            </ion-item>
          } @else if (spaces()!.length > 1) {
            <ion-item>
              <ion-select
                label="Team"
                data-test="team"
                [ngModel]="chosen()"
                (ngModelChange)="chosen.set($event)"
              >
                @for (s of spaces(); track s.id) {
                  <ion-select-option [value]="s.id">{{
                    s.title
                  }}</ion-select-option>
                }
              </ion-select>
            </ion-item>
          }
          @if (error()) {
            <ion-item lines="none" color="danger" data-test="claim-error">
              <ion-label class="ion-text-wrap">{{ error() }}</ion-label>
              @if (linkTeam(); as team) {
                <ion-button
                  slot="end"
                  fill="clear"
                  color="light"
                  data-test="link-channel"
                  [routerLink]="['/studio']"
                  [queryParams]="{ space: team }"
                  >Open Studio</ion-button
                >
              }
            </ion-item>
          }
          <ion-item lines="none">
            <ion-button
              data-test="claim"
              [disabled]="busy() || (spaces()!.length > 1 && !chosen())"
              (click)="claim()"
            >
              @if (busy()) {
                <ion-spinner name="dots" />
              } @else {
                Claim free shows
              }
            </ion-button>
          </ion-item>
        }
      </ion-card>
    </ion-content>
  `,
})
export class FreeShowsPageComponent {
  private readonly planner = inject(AMASTAGE_PLANNER);
  private readonly api = inject(AMASTAGE_FREE_SHOWS_API);
  private readonly injector = inject(Injector);

  protected readonly code = toSignal(
    inject(ActivatedRoute).paramMap.pipe(map((p) => p.get('code') ?? '')),
    { initialValue: '' },
  );
  protected readonly account = toSignal(this.planner.account);
  protected readonly spaces = toSignal(this.planner.spaces);
  protected readonly chosen = signal<string | undefined>(undefined);
  /** The team the claim goes to: the only one, or the one picked. */
  private readonly team = computed(() => {
    const spaces = this.spaces() ?? [];
    return spaces.length === 1 ? spaces[0].id : this.chosen();
  });
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly claimed = signal<FreeShowsClaimed | undefined>(undefined);
  /** The team to link the channel to, after a channel_not_linked refusal. */
  protected readonly linkTeam = signal<string | undefined>(undefined);

  constructor() {
    // The route reuses this page for another code: start over.
    effect(() => {
      this.code();
      untracked(() => {
        this.claimed.set(undefined);
        this.error.set('');
        this.linkTeam.set(undefined);
      });
    });
  }

  protected retry(): void {
    this.planner.retry();
  }

  protected bandText(band: string): string {
    return checkoutTiers.find((t) => t.id === band)?.label ?? band;
  }

  async claim(): Promise<void> {
    if (this.busy() || this.claimed()) return;
    this.error.set('');
    this.linkTeam.set(undefined);
    const code = normalizeCode(this.code());
    if (!code) {
      // Never make a team for a link that can not be a code.
      this.error.set(REFUSALS['free_shows_not_found']);
      return;
    }
    this.busy.set(true);
    let spaceID = this.team();
    try {
      // No team yet: the organiser team every first "Plan a show" makes
      // (one per user, made once), which the shows need anyway.
      if (!spaceID && this.spaces()?.length === 0)
        spaceID = (await this.injector.get(OrganiserSpace).ensure()).id;
      if (!spaceID) return;
      this.claimed.set(await this.api.claim(code, spaceID));
    } catch (err) {
      this.error.set(refusalText(err));
      if (errorCode(err) === 'channel_not_linked') this.linkTeam.set(spaceID);
    } finally {
      this.busy.set(false);
    }
  }
}
