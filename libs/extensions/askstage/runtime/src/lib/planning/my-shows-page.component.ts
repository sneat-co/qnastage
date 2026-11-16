// /shows: the planned shows of one Space the user owns or administers. The
// word "Space" is never shown (owner 13:49Z): with none, "Plan a show" makes
// one on Create; an invited member without an owner or admin role is asked
// to see the team's owner.
// Entry: the side menu's "My shows"; the planned page's "My shows"; after a
// delete. Exits: "Plan a show" → /shows/new?space=; a show → /{code}.
// Coming back to this page (Ionic keeps it alive) re-reads the list quietly.
// Stays here: "Go live" on a published row (start_show; off, saying "You
// can go live from HH:MM", until 30 minutes before the start, and on at that
// moment without a reload; the row turns "Live"), "Cancel show" on a
// published row (confirmed; the row turns "Cancelled"; hidden once live), and
// "Change date" on a published row, which opens the date form under it
// (change_show_date; the start can move at most twice). A live row's "Host
// board" → /host/{code}, where End is.
// /{code} of a published show is the public page, so this is the organiser's
// way back to its date.
//
// The list is what planning_shows answers: planning, scheduled and live
// shows of the Space (a show that has ended or been cancelled leaves it,
// bar one cancelled this visit, whose row turns "Cancelled"). Under the list,
// "N of 20 planned, published or live" counts planning, scheduled and live
// shows toward the server's limit (Sheet 1d C-3). "Plan a show" stays
// on, and a refused create says which limit it hit.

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
import { startText, STATE_TEXT } from './plan-labels';
import {
  ASKSTAGE_PLANNING_API,
  NOT_STARTED_LIMIT,
  type PlannedShow,
} from './planning-api';
import { CANCEL_CONFIRM, cancelErrorText } from './planning-actions';
import { ASKSTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { planningErrorText } from './planning-errors';
import { ChangeDateFormComponent } from './change-date-form.component';
import {
  canGoLive,
  goLiveClock,
  goLiveClosed,
  goLiveFromText,
} from './go-live';
import { IonSpinner } from '@ionic/angular/ion-spinner';

type ListState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'failed'; readonly text: string }
  | { readonly kind: 'ready'; readonly shows: readonly PlannedShow[] };

@Component({
  selector: 'askstage-my-shows-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    ChangeDateFormComponent,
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
    IonSpinner,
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
          <ion-card data-test="loading">
            <ion-item-divider color="light">
              <ion-label><h2>Shows</h2></ion-label>
            </ion-item-divider>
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
              <ion-label><h2>Shows</h2></ion-label>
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
              <ion-label><h2>Shows</h2></ion-label>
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
                    @if (show.state === 'scheduled' || show.state === 'live') {
                      <ion-item
                        data-test="plan"
                        animate.enter="enter"
                        animate.leave="leave"
                      >
                        <ion-label class="ion-text-wrap">
                          <!-- The badge sits beside the title, so the actions
                               below get the row's full width. -->
                          <div class="row-head">
                            <h3>
                              <a
                                class="row-link"
                                [routerLink]="['/', show.code]"
                                >{{ show.title }}</a
                              >
                            </h3>
                            @for (s of [show.state]; track s) {
                              <ion-badge
                                class="badge-swap"
                                data-test="row-state"
                                [color]="stateText[s].color"
                                >{{ stateText[s].label }}</ion-badge
                              >
                            }
                          </div>
                          <p>askstage.tv/{{ show.code }}</p>
                          @if (startOf(show); as when) {
                            <p data-test="row-start">{{ when }}</p>
                          }
                          @if (show.state === 'live') {
                            <div class="row-actions">
                              <ion-button
                                size="small"
                                data-test="row-host-board"
                                [routerLink]="['/host', show.code]"
                                >Host board</ion-button
                              >
                            </div>
                          } @else {
                            @let open = canStart(show, $now());
                            @let busy = $rowBusy() === show.id;
                            @let closed = isClosed(show, $now());
                            <div class="row-actions">
                              @if (!closed) {
                                <ion-button
                                  size="small"
                                  data-test="row-go-live"
                                  [disabled]="!open || busy"
                                  (click)="startShow(show)"
                                >
                                  @if ($starting() === show.id) {
                                    <ion-spinner name="dots" />
                                  } @else {
                                    Go live
                                  }
                                </ion-button>
                              }
                              <ion-button
                                fill="clear"
                                size="small"
                                data-test="row-change-date"
                                [disabled]="busy"
                                (click)="openDate(show)"
                                >Change date</ion-button
                              >
                              <ion-button
                                fill="clear"
                                color="danger"
                                size="small"
                                data-test="row-cancel"
                                [disabled]="busy"
                                (click)="cancelShow(show)"
                                >Cancel show</ion-button
                              >
                            </div>
                            @if (!open && !closed) {
                              <p class="hint" data-test="row-go-live-from">
                                {{ goLiveFromText(show, $now()) }}
                              </p>
                            }
                          }
                        </ion-label>
                      </ion-item>
                    } @else {
                      <ion-item
                        button
                        [routerLink]="['/', show.code]"
                        data-test="plan"
                        animate.enter="enter"
                        animate.leave="leave"
                      >
                        <ion-label>
                          <h3>{{ show.title }}</h3>
                          <p>askstage.tv/{{ show.code }}</p>
                        </ion-label>
                        @for (s of [show.state]; track s) {
                          <ion-badge
                            slot="end"
                            class="badge-swap"
                            data-test="row-state"
                            [color]="stateText[s].color"
                            >{{ stateText[s].label }}</ion-badge
                          >
                        }
                      </ion-item>
                    }
                    @if ($dating() === show.id) {
                      <askstage-change-date-form
                        [show]="show"
                        (saved)="dateMoved($event)"
                        (closed)="$dating.set(undefined)"
                      />
                    }
                    @if ($rowError()?.id === show.id) {
                      <ion-item
                        lines="none"
                        data-test="row-error"
                        animate.enter="enter"
                        animate.leave="leave"
                      >
                        <ion-label class="ion-text-wrap problem">{{
                          $rowError()?.text
                        }}</ion-label>
                      </ion-item>
                    }
                  } @empty {
                    <ion-item
                      lines="none"
                      data-test="empty"
                      animate.enter="enter"
                    >
                      <ion-label class="ion-text-wrap"
                        >No shows here yet.</ion-label
                      >
                    </ion-item>
                  }
                }
              }
              @let notStarted = $notStarted();
              @if (notStarted !== undefined) {
                <ion-item lines="none">
                  <ion-note class="ion-text-wrap hint count" data-test="count"
                    >{{ notStarted }} of {{ limit }} planned, published or
                    live</ion-note
                  >
                </ion-item>
              }
              <ion-item lines="none">
                <ion-note class="ion-text-wrap hint" data-test="limit-note">
                  You can have up to {{ limit }} planned, published or live
                  shows together. Text shows are free.
                </ion-note>
              </ion-item>
            </ion-list>
            <div class="actions">
              <ion-button
                data-test="plan-a-show"
                [routerLink]="['/shows/new']"
                [queryParams]="{ space: $spaceID() }"
                >Plan a show</ion-button
              >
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
  protected readonly $notStarted = computed(() => {
    const st = this.$state();
    if (st.kind !== 'ready') return undefined;
    return st.shows.filter(
      (s) =>
        s.state === 'planning' || s.state === 'scheduled' || s.state === 'live',
    ).length;
  });
  /** Moves when the next row's Go live opens. */
  protected readonly $now = goLiveClock(() => {
    const st = this.$state();
    return st.kind === 'ready' ? st.shows : [];
  });
  protected readonly canStart = canGoLive;
  protected readonly isClosed = goLiveClosed;
  protected readonly goLiveFromText = goLiveFromText;
  /** The row whose Go live is on its way. */
  protected readonly $starting = signal<string | undefined>(undefined);
  /** The row with a Go live or a Cancel on its way: its actions are off. */
  protected readonly $rowBusy = computed(
    () => this.$starting() ?? this.$cancelling(),
  );
  protected readonly stateText = STATE_TEXT;
  protected readonly startOf = startText;
  /** The published row whose date form is open. */
  protected readonly $dating = signal<string | undefined>(undefined);
  private readonly dialogs = inject(ASKSTAGE_PLANNING_DIALOGS);
  /** The row whose Cancel is on its way. */
  protected readonly $cancelling = signal<string | undefined>(undefined);
  /** The last refused Cancel, shown under its row. */
  protected readonly $rowError = signal<
    { readonly id: string; readonly text: string } | undefined
  >(undefined);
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

  private entered = false;

  /**
   * Ionic keeps this page alive under a plan page; coming back (after a
   * Publish or a date change there) re-reads the list quietly, so the rows
   * and Go live are current.
   */
  ionViewWillEnter(): void {
    const again = this.entered;
    this.entered = true;
    const spaceID = this.$spaceID();
    if (again && spaceID && this.$state().kind === 'ready')
      void this.load(spaceID, true);
  }

  protected reload(): void {
    const spaceID = this.$spaceID();
    if (spaceID) this.load(spaceID);
  }

  protected openDate(show: PlannedShow): void {
    this.$rowError.set(undefined);
    this.$dating.set(show.id);
  }

  protected dateMoved(moved: PlannedShow): void {
    this.$dating.set(undefined);
    this.replace(moved);
  }

  protected async startShow(show: PlannedShow): Promise<void> {
    if (this.$rowBusy()) return;
    this.$rowError.set(undefined);
    this.$starting.set(show.id);
    this.$dating.set(undefined);
    try {
      const live = await this.api.startShow({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.replace(live);
    } catch (err) {
      this.$rowError.set({
        id: show.id,
        text: planningErrorText(
          err,
          'We could not tell whether the show went live. Reload the page to check.',
          'start',
        ),
      });
    } finally {
      this.$starting.set(undefined);
    }
  }

  private replace(next: PlannedShow): void {
    this.$state.update((st) =>
      st.kind === 'ready'
        ? {
            kind: 'ready',
            shows: st.shows.map((s) => (s.id === next.id ? next : s)),
          }
        : st,
    );
  }

  protected async cancelShow(show: PlannedShow): Promise<void> {
    if (this.$rowBusy()) return;
    this.$rowError.set(undefined);
    if (!(await this.dialogs.confirm(CANCEL_CONFIRM))) return;
    this.$cancelling.set(show.id);
    this.$dating.set(undefined);
    try {
      const cancelled = await this.api.cancelShow({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.replace(cancelled);
    } catch (err) {
      this.$rowError.set({
        id: show.id,
        text: cancelErrorText(err, show).text,
      });
    } finally {
      this.$cancelling.set(undefined);
    }
  }

  private async load(spaceID: string, quiet = false): Promise<void> {
    const gen = ++this.generation;
    if (!quiet) this.$state.set({ kind: 'loading' });
    try {
      const shows = await this.api.planningShows(spaceID);
      if (gen === this.generation) this.$state.set({ kind: 'ready', shows });
    } catch (err) {
      if (gen === this.generation && !quiet)
        this.$state.set({
          kind: 'failed',
          text: planningErrorText(
            err,
            'We could not load your shows. Check the connection and retry.',
          ),
        });
    }
  }
}
