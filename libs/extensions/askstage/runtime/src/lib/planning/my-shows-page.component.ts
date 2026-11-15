// /shows: the planned shows of one Space the user owns or administers. The
// word "Space" is never shown (owner 13:49Z): with none, "Plan a show" makes
// one on Create; an invited member without an owner or admin role is asked
// to see the team's owner.
// Entry: the side menu's "My shows"; the planned page's "My shows"; after a
// delete. Exits: "Plan a show" → /shows/new?space=; a plan → /{code}.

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
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  ASKSTAGE_DEVICE_STORE,
  LAST_PLANNING_SPACE_KEY,
  silentSpace,
} from './organiser-space';
import { ASKSTAGE_PLANNER } from './planner';
import {
  ASKSTAGE_PLANNING_API,
  NOT_STARTED_LIMIT,
  type PlannedShow,
} from './planning-api';
import { planningErrorText } from './planning-errors';

type ListState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'failed'; readonly text: string }
  | { readonly kind: 'ready'; readonly shows: readonly PlannedShow[] };

@Component({
  selector: 'askstage-my-shows-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    RouterLink,
    IonBadge,
    IonButton,
    IonButtons,
    IonCard,
    IonContent,
    IonHeader,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonMenuButton,
    IonNote,
    IonSelect,
    IonSelectOption,
    IonSkeletonText,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"><ion-menu-button /></ion-buttons>
        <ion-title><a routerLink="/" class="brand">AskStage.tv</a></ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        <header class="head"><h1>My shows</h1></header>
        @let spaces = $spaces();
        @let st = $state();
        @let members = $memberSpaces();
        @if ($account() === 'failed') {
          <ion-card data-test="account-failed">
            <ion-item-divider color="light">
              <ion-label><h2>We could not load your account</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-label class="ion-text-wrap"
                  >Check the connection and try again.</ion-label
                >
                <ion-button
                  slot="end"
                  fill="outline"
                  data-test="account-retry"
                  (click)="retryAccount()"
                  >Retry</ion-button
                >
              </ion-item>
            </ion-list>
          </ion-card>
        } @else if (spaces === undefined || members === undefined) {
          <ion-card>
            <ion-list lines="none">
              <ion-item
                ><ion-skeleton-text animated style="width: 60%"
              /></ion-item>
            </ion-list>
          </ion-card>
        } @else if (!spaces.length && members) {
          <ion-card data-test="ask-owner">
            <ion-item-divider color="light">
              <ion-label><h2>Ask your team's owner</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-label class="ion-text-wrap">
                  You are on a team, but only its owner or an admin can plan
                  shows. Ask the owner to make you an admin.
                </ion-label>
              </ion-item>
            </ion-list>
          </ion-card>
        } @else if (!spaces.length) {
          <ion-card data-test="first-plan">
            <ion-item-divider color="light">
              <ion-label><h2>Planned shows</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item data-test="empty">
                <ion-label class="ion-text-wrap"
                  >No planned shows yet. Plan your first one: it stays private
                  until you publish it.</ion-label
                >
              </ion-item>
            </ion-list>
            <div class="actions">
              <ion-button data-test="plan-a-show" [routerLink]="['/shows/new']"
                >Plan a show</ion-button
              >
            </div>
          </ion-card>
        } @else {
          <ion-card>
            <ion-item-divider color="light">
              <ion-label><h2>Planned shows</h2></ion-label>
              @if (st.kind === 'ready') {
                <ion-badge
                  slot="end"
                  color="medium"
                  class="count"
                  data-test="count"
                  >{{ st.shows.length }} of {{ limit }}</ion-badge
                >
              }
            </ion-item-divider>
            <ion-list>
              @if (spaces.length > 1) {
                <ion-item>
                  <ion-select
                    label="Shows of"
                    interface="popover"
                    [value]="$spaceID()"
                    (ionChange)="chooseSpace($any($event).detail.value)"
                  >
                    @for (s of spaces; track s.id) {
                      <ion-select-option [value]="s.id">{{
                        s.title
                      }}</ion-select-option>
                    }
                  </ion-select>
                </ion-item>
              }
              @switch (st.kind) {
                @case ('loading') {
                  <ion-item lines="none"
                    ><ion-skeleton-text animated style="width: 70%"
                  /></ion-item>
                }
                @case ('failed') {
                  <ion-item lines="none" data-test="list-error">
                    <ion-label class="ion-text-wrap problem">{{
                      st.text
                    }}</ion-label>
                    <ion-button slot="end" fill="outline" (click)="reload()"
                      >Retry</ion-button
                    >
                  </ion-item>
                }
                @case ('ready') {
                  @for (show of st.shows; track show.id) {
                    <ion-item
                      button
                      [routerLink]="['/', show.code]"
                      data-test="plan"
                    >
                      <ion-label>
                        <h3>{{ show.title }}</h3>
                        <p>askstage.tv/{{ show.code }}</p>
                      </ion-label>
                      <ion-badge slot="end" color="medium">Planned</ion-badge>
                    </ion-item>
                  } @empty {
                    <ion-item lines="none" data-test="empty">
                      <ion-label class="ion-text-wrap"
                        >No planned shows here yet.</ion-label
                      >
                    </ion-item>
                  }
                }
              }
              <ion-item lines="none">
                <ion-note class="ion-text-wrap hint">
                  Plans and published shows that have not started count toward a
                  limit of {{ limit }}. Free text shows have no other cap.
                </ion-note>
              </ion-item>
            </ion-list>
            <div class="actions">
              <ion-button
                data-test="plan-a-show"
                [disabled]="$full()"
                [routerLink]="['/shows/new']"
                [queryParams]="{ space: $spaceID() }"
                >Plan a show</ion-button
              >
              @if ($full()) {
                <ion-note class="hint" data-test="full"
                  >You have {{ limit }} plans. Delete one to plan
                  another.</ion-note
                >
              }
            </div>
          </ion-card>
        }
      </div>
    </ion-content>
  `,
})
export class MyShowsPageComponent {
  private readonly api = inject(ASKSTAGE_PLANNING_API);
  private readonly router = inject(Router);
  private readonly planner = inject(ASKSTAGE_PLANNER);

  /** `?space=`: the Space whose plans are shown; the first one by title when absent. */
  readonly space = input<string | undefined>(undefined);

  protected readonly limit = NOT_STARTED_LIMIT;
  protected readonly $spaces = toSignal(this.planner.spaces, {
    initialValue: undefined,
  });
  protected readonly $account = toSignal(this.planner.account, {
    initialValue: 'loading' as const,
  });
  protected retryAccount(): void {
    this.planner.retry();
  }
  protected readonly $memberSpaces = toSignal(this.planner.memberSpaces, {
    initialValue: undefined,
  });
  private readonly device = inject(ASKSTAGE_DEVICE_STORE);
  /** ?space=, else the one last used on this device, else the first by title. */
  protected readonly $spaceID = computed(() => {
    const spaces = this.$spaces();
    if (!spaces?.length) return undefined;
    return (
      silentSpace(
        spaces,
        this.space(),
        this.device.get(LAST_PLANNING_SPACE_KEY),
      ) ?? spaces[0].id
    );
  });
  protected readonly $state = signal<ListState>({ kind: 'loading' });
  protected readonly $full = computed(() => {
    const st = this.$state();
    return st.kind === 'ready' && st.shows.length >= NOT_STARTED_LIMIT;
  });
  private generation = 0;

  constructor() {
    effect(() => {
      const spaceID = this.$spaceID();
      if (spaceID) untracked(() => this.load(spaceID));
    });
  }

  protected chooseSpace(spaceID: string): void {
    this.device.set(LAST_PLANNING_SPACE_KEY, spaceID);
    this.router
      .navigate([], { queryParams: { space: spaceID }, replaceUrl: true })
      .catch(console.error);
  }

  protected reload(): void {
    const spaceID = this.$spaceID();
    if (spaceID) this.load(spaceID);
  }

  private async load(spaceID: string): Promise<void> {
    const gen = ++this.generation;
    this.$state.set({ kind: 'loading' });
    try {
      const shows = await this.api.planningShows(spaceID);
      if (gen === this.generation) this.$state.set({ kind: 'ready', shows });
    } catch (err) {
      if (gen === this.generation)
        this.$state.set({
          kind: 'failed',
          text: planningErrorText(
            err,
            'We could not load your plans. Check the connection and retry.',
          ),
        });
    }
  }
}
