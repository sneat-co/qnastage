// /studio (Studio's home, R2): the planned shows of one Space the user owns or administers. The
// word "Space" is never shown (owner 13:49Z): with none, "Plan a show" makes
// one on Create; an invited member without an owner or admin role is asked
// to see the team's owner.
// Entry: the side menu's "Studio"; the planned page's "My shows"; after a
// delete. Exits: "Plan a show" → /studio/show/new?space=; a show →
// /studio/show/{code}; "Open a show by code" (/host folded in, AP-1) →
// /studio/show/{code}, for a moderator of someone else's show.
// Stays here: "Cancel show" on a published row (confirmed; the row turns
// "Cancelled"), and "Change date" on a published row, which opens the date
// form under it (change_show_date; the start can move at most twice).
// /show/{code} of a published show is the public page, so this is the
// organiser's way back to its date.
//
// The list is what planning_shows answers: planning, scheduled and live
// shows of the Space (a show that has ended or been cancelled leaves it,
// bar one cancelled this visit, whose row turns "Cancelled"), split by tabs:
// Planning (plans and published shows not started) and Live, each with a
// count badge, and Completed (ended shows, ended_shows, read when opened;
// a row opens the public page /show/{code}). Founder, 2026-11-20: "I want
// tabs with counter badges in shows card: Planning, Live, Completed (does not
// need counter)". A note appears only near the limit of upcoming and live
// shows ("1 of 20 not started" was confusing: "What 20?"). "Plan a show"
// stays on, and a refused create says which limit it hit.
// Discounts: the creator's voucher and codes (StudioDiscountsComponent). A
// shared link /studio?voucher=ID or ?code=ID keeps its ID on this device for
// the visitor's first show and checkout, and says so here.

import { QNASTAGE_APP_HOME } from '../app-home';
import { ShowCodeEntryComponent } from '../audience/show-code-entry.component';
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
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  QNASTAGE_DEVICE_STORE,
  LAST_PLANNING_SPACE_KEY,
  silentSpace,
} from './organiser-space';
import { QNASTAGE_PLANNER } from './planner';
import { startText, STATE_TEXT } from './plan-labels';
import {
  QNASTAGE_PLANNING_API,
  NOT_STARTED_LIMIT,
  type AskPageInfo,
  type PlannedShow,
  validateAskHandle,
} from './planning-api';
import { CANCEL_CONFIRM, cancelErrorText } from './planning-actions';
import { QNASTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { errorCode } from '../api-errors';
import { planningErrorText } from './planning-errors';
import { ChangeDateFormComponent } from './change-date-form.component';
import { CopyLinkComponent } from './copy-link.component';
import { QnastageDiscountLinks } from './discount-links';
import { StudioDiscountsComponent } from './studio-discounts.component';

type ShowsTab = 'planning' | 'live' | 'completed';

/** The near-limit note shows from this many upcoming and live shows. */
const NEAR_LIMIT_FROM = NOT_STARTED_LIMIT - 3;

type ListState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'failed'; readonly text: string }
  | { readonly kind: 'ready'; readonly shows: readonly PlannedShow[] };

@Component({
  selector: 'qnastage-my-shows-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    ShowCodeEntryComponent,
    ChangeDateFormComponent,
    CopyLinkComponent,
    StudioDiscountsComponent,
    RouterLink,
    IonBadge,
    IonButton,
    IonButtons,
    IonCard,
    IonContent,
    IonHeader,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonMenuButton,
    IonNote,
    IonSegment,
    IonSegmentButton,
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
        <ion-title
          ><a [routerLink]="appHome" class="brand">AskStage.TV</a></ion-title
        >
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page">
        <header class="head"><h1>My shows</h1></header>
        @if ($heldDiscount(); as held) {
          <ion-card data-test="discount-held">
            <ion-item-divider color="light">
              <ion-label><h2>Your discount is saved</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-label class="ion-text-wrap"
                  >{{ held }} off your first paid show: it is applied at
                  checkout. Link your channel to use it.</ion-label
                >
              </ion-item>
            </ion-list>
          </ion-card>
        }
        @if ($spaceID()) {
          <p class="head-link">
            <a routerLink="/purchases" [queryParams]="{ space: $spaceID() }"
              >Manage show purchases</a
            >
          </p>
        }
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
              <ion-button
                data-test="plan-a-show"
                [routerLink]="['/studio/show/new']"
                >Plan a show</ion-button
              >
            </div>
          </ion-card>
        } @else {
          @let sid = $spaceID();
          @if (sid) {
            @let askPage = $askPage();
            <ion-card data-test="ask-page-card">
              <ion-item-divider color="light">
                <ion-label><h2>Your Ask page</h2></ion-label>
                @if (askPage && !$askEditing()) {
                  <ion-button
                    slot="end"
                    fill="clear"
                    size="small"
                    data-test="ask-handle-edit"
                    (click)="editAskHandle()"
                    >Change handle</ion-button
                  >
                }
              </ion-item-divider>
              @if ($askLoading() && askPage === undefined && !$askEditing()) {
                <ion-list lines="none">
                  <ion-item
                    ><ion-skeleton-text animated style="width: 55%"
                  /></ion-item>
                </ion-list>
              } @else if ($askLoadError(); as loadErr) {
                <ion-list lines="none">
                  <ion-item lines="none" data-test="ask-load-error">
                    <ion-label class="ion-text-wrap problem">{{
                      loadErr
                    }}</ion-label>
                    <ion-button
                      slot="end"
                      fill="outline"
                      data-test="ask-load-retry"
                      (click)="loadAskPage(sid)"
                      >Retry</ion-button
                    >
                  </ion-item>
                </ion-list>
              } @else if (askPage && !$askEditing()) {
                <ion-list lines="none">
                  <ion-item>
                    <ion-label class="ion-text-wrap">
                      <h3 data-test="ask-page-url">
                        askstage.tv/ask/{{ askPage.handle }}
                      </h3>
                      <p>Audience question page</p>
                    </ion-label>
                    <qnastage-copy-link
                      slot="end"
                      [compact]="true"
                      [url]="'https://askstage.tv/ask/' + askPage.handle"
                    />
                  </ion-item>
                </ion-list>
                <div class="actions">
                  <ion-button
                    fill="outline"
                    size="small"
                    data-test="ask-page-open"
                    [routerLink]="['/ask', askPage.handle]"
                    >Open Ask page</ion-button
                  >
                </div>
              } @else {
                <form (submit)="$event.preventDefault(); saveAskHandle()">
                  <ion-list lines="none">
                    <ion-item>
                      <ion-input
                        data-test="ask-handle-input"
                        label="Ask page handle"
                        labelPlacement="stacked"
                        placeholder="alex"
                        autocomplete="off"
                        autocapitalize="off"
                        [value]="$askDraft()"
                        (ionInput)="onAskDraftInput($event.detail.value ?? '')"
                      />
                    </ion-item>
                    @if ($askPreview().handle) {
                      <ion-item lines="none">
                        <ion-note class="ion-text-wrap hint" data-test="ask-handle-preview">
                          Your public link: askstage.tv/ask/{{
                            $askPreview().handle
                          }}
                        </ion-note>
                      </ion-item>
                    }
                    @if (askPage) {
                      <ion-item lines="none">
                        <ion-note
                          class="ion-text-wrap hint"
                          data-test="ask-handle-rename-note"
                          >Changing your handle permanently retires
                          askstage.tv/ask/{{ askPage.handle }}.</ion-note
                        >
                      </ion-item>
                    }
                    @if ($askError(); as askErr) {
                      <ion-item lines="none" data-test="ask-handle-error">
                        <ion-note color="danger" class="ion-text-wrap">{{
                          askErr
                        }}</ion-note>
                      </ion-item>
                    }
                  </ion-list>
                  <div class="actions">
                    <ion-button
                      type="submit"
                      data-test="ask-handle-save"
                      [disabled]="$askBusy() || !!$askPreview().problem"
                      >{{ $askBusy() ? 'Saving…' : 'Save handle' }}</ion-button
                    >
                    @if (askPage) {
                      <ion-button
                        fill="outline"
                        data-test="ask-handle-cancel"
                        [disabled]="$askBusy()"
                        (click)="cancelAskEdit()"
                        >Cancel</ion-button
                      >
                    }
                  </div>
                </form>
              }
            </ion-card>
          }
          @let tab = $tab();
          <ion-card>
            <ion-item-divider color="light" class="shows-head">
              <ion-label><h2>Shows</h2></ion-label>

              <ion-segment
                slot="end"
                data-test="tabs"
                aria-label="Shows by state"
                [value]="tab"
                (ionChange)="chooseTab($any($event).detail.value)"
              >
                <ion-segment-button value="planning" data-test="tab-planning">
                  <ion-label
                    >Planning
                    @if (st.kind === 'ready') {
                      <ion-badge
                        class="tab-count badge-swap"
                        data-test="count-planning"
                        color="medium"
                        >{{ $planningShows().length }}</ion-badge
                      >
                    }
                  </ion-label>
                </ion-segment-button>
                <ion-segment-button value="live" data-test="tab-live">
                  <ion-label
                    >Live
                    @if (st.kind === 'ready') {
                      <ion-badge
                        class="tab-count badge-swap"
                        data-test="count-live"
                        [color]="$liveShows().length ? 'danger' : 'medium'"
                        >{{ $liveShows().length }}</ion-badge
                      >
                    }
                  </ion-label>
                </ion-segment-button>
                <ion-segment-button value="completed" data-test="tab-completed">
                  <ion-label>Completed</ion-label>
                </ion-segment-button>
              </ion-segment>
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
              @if (tab === 'completed') {
                @let ended = $ended();
                @switch (ended.kind) {
                  @case ('loading') {
                    <ion-item lines="none"
                      ><ion-skeleton-text animated style="width: 70%"
                    /></ion-item>
                  }
                  @case ('failed') {
                    <ion-item lines="none" data-test="ended-error">
                      <ion-label class="ion-text-wrap problem">{{
                        ended.text
                      }}</ion-label>
                      <ion-button
                        slot="end"
                        fill="outline"
                        (click)="loadEnded()"
                        >Retry</ion-button
                      >
                    </ion-item>
                  }
                  @case ('ready') {
                    @for (show of ended.shows; track show.id) {
                      <ion-item
                        button
                        [routerLink]="['/show', show.code]"
                        data-test="ended"
                        animate.enter="enter"
                      >
                        <ion-label>
                          <h3 class="row-title">{{ show.title }}</h3>
                          <p>askstage.tv/show/{{ show.code }}</p>
                          @if (endedText(show); as when) {
                            <p data-test="ended-at">{{ when }}</p>
                          }
                        </ion-label>
                      </ion-item>
                    } @empty {
                      <ion-item
                        lines="none"
                        data-test="empty"
                        animate.enter="enter"
                      >
                        <ion-label class="ion-text-wrap">{{
                          emptyText.completed
                        }}</ion-label>
                      </ion-item>
                    }
                  }
                }
              } @else {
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
                    @for (show of $tabShows(); track show.id) {
                      @if (show.state === 'scheduled') {
                        <ion-item
                          data-test="plan"
                          animate.enter="enter"
                          animate.leave="leave"
                        >
                          <ion-label class="ion-text-wrap">
                            <h3 class="row-title">
                              <a
                                class="row-link"
                                [routerLink]="['/studio/show', show.code]"
                                >{{ show.title }}</a
                              >
                            </h3>
                            <p>askstage.tv/show/{{ show.code }}</p>
                            @if (startOf(show); as when) {
                              <p data-test="row-start">{{ when }}</p>
                            }
                            <div class="row-actions">
                              <ion-button
                                fill="clear"
                                size="small"
                                data-test="row-change-date"
                                [disabled]="$cancelling() === show.id"
                                (click)="openDate(show)"
                                >Change date</ion-button
                              >
                              <ion-button
                                fill="clear"
                                color="danger"
                                size="small"
                                data-test="row-cancel"
                                [disabled]="$cancelling() === show.id"
                                (click)="cancelShow(show)"
                                >Cancel show</ion-button
                              >
                            </div>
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
                      } @else {
                        <ion-item
                          button
                          [routerLink]="['/studio/show', show.code]"
                          data-test="plan"
                          animate.enter="enter"
                          animate.leave="leave"
                        >
                          <ion-label>
                            <h3 class="row-title">{{ show.title }}</h3>
                            <p>askstage.tv/show/{{ show.code }}</p>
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
                        <qnastage-change-date-form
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
                        <ion-label class="ion-text-wrap">{{
                          emptyText[tab]
                        }}</ion-label>
                      </ion-item>
                    }
                  }
                }
              }
              @if ($nearLimit(); as n) {
                <ion-item lines="none" animate.enter="enter">
                  <ion-note class="ion-text-wrap hint" data-test="limit-note"
                    >You have {{ n }} upcoming and live shows. You can have up
                    to {{ limit }} at a time; one frees up when a show ends or
                    is cancelled.</ion-note
                  >
                </ion-item>
              }
            </ion-list>
            <div class="actions">
              <ion-button
                data-test="plan-a-show"
                [routerLink]="['/studio/show/new']"
                [queryParams]="{ space: $spaceID() }"
                >Plan a show</ion-button
              >
            </div>
          </ion-card>
        }
        <qnastage-studio-discounts />
        <qnastage-show-code-entry
          heading="Open a show by code"
          label="Show code"
          action="Open in Studio"
          note="For a show you host or moderate"
          prefix="/studio/show"
        />
      </div>
    </ion-content>
  `,
})
export class MyShowsPageComponent {
  protected readonly appHome = inject(QNASTAGE_APP_HOME);
  private readonly api = inject(QNASTAGE_PLANNING_API);
  private readonly router = inject(Router);
  private readonly planner = inject(QNASTAGE_PLANNER);

  /** `?space=`: the Space whose plans are shown; the first one by title when absent. */
  readonly space = input<string | undefined>(undefined);
  /** `?voucher=` / `?code=`: a shared discount link, kept on this device. */
  readonly voucher = input<string | undefined>(undefined);
  readonly code = input<string | undefined>(undefined);
  private readonly discountLinks = inject(QnastageDiscountLinks);
  /** What the link just opened takes off, or undefined. */
  protected readonly $heldDiscount = signal<string | undefined>(undefined);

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
  private readonly device = inject(QNASTAGE_DEVICE_STORE);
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
  /** Planning: plans and published shows not started yet (and one cancelled this visit). */
  protected readonly $planningShows = computed(() => {
    const st = this.$state();
    return st.kind === 'ready'
      ? st.shows.filter((s) => s.state !== 'live')
      : [];
  });
  protected readonly $liveShows = computed(() => {
    const st = this.$state();
    return st.kind === 'ready'
      ? st.shows.filter((s) => s.state === 'live')
      : [];
  });
  /** The tab the user chose; until then Live when a show is live, else Planning. */
  private readonly $chosenTab = signal<ShowsTab | undefined>(undefined);
  protected readonly $tab = computed<ShowsTab>(
    () => this.$chosenTab() ?? (this.$liveShows().length ? 'live' : 'planning'),
  );
  protected readonly $tabShows = computed(() =>
    this.$tab() === 'live' ? this.$liveShows() : this.$planningShows(),
  );
  protected readonly emptyText: Record<ShowsTab, string> = {
    planning:
      'No upcoming shows. Plan one: it stays private until you publish it.',
    live: 'No show is live right now.',
    completed: 'No completed shows yet.',
  };
  /**
   * Upcoming and live shows count toward the server's limit (F6, C-3); the
   * note appears only near it.
   */
  protected readonly $nearLimit = computed(() => {
    const st = this.$state();
    if (st.kind !== 'ready') return undefined;
    const n = st.shows.filter((s) =>
      ['planning', 'scheduled', 'live'].includes(s.state),
    ).length;
    return n >= NEAR_LIMIT_FROM ? n : undefined;
  });
  /** Completed: read when the tab is first opened for a Space. */
  protected readonly $ended = signal<ListState>({ kind: 'loading' });
  private endedFor?: string;
  private endedGeneration = 0;
  protected readonly stateText = STATE_TEXT;
  protected readonly startOf = startText;
  /** The published row whose date form is open. */
  protected readonly $dating = signal<string | undefined>(undefined);
  private readonly dialogs = inject(QNASTAGE_PLANNING_DIALOGS);
  /** The row whose Cancel is on its way. */
  protected readonly $cancelling = signal<string | undefined>(undefined);
  /** The last refused Cancel, shown under its row. */
  protected readonly $rowError = signal<
    { readonly id: string; readonly text: string } | undefined
  >(undefined);
  private generation = 0;
  private askGeneration = 0;
  protected readonly $askPage = signal<AskPageInfo | null | undefined>(
    undefined,
  );
  protected readonly $askLoading = signal(false);
  protected readonly $askLoadError = signal<string | undefined>(undefined);
  protected readonly $askEditing = signal(false);
  protected readonly $askDraft = signal('');
  protected readonly $askBusy = signal(false);
  protected readonly $askError = signal<string | undefined>(undefined);
  protected readonly $askPreview = computed(() =>
    validateAskHandle(this.$askDraft()),
  );

  constructor() {
    effect(() => {
      const voucher = this.voucher();
      const code = this.code();
      untracked(() => {
        if (this.discountLinks.capture(voucher, code))
          // The discount checkout will use: a held voucher wins over a code.
          this.$heldDiscount.set(
            this.discountLinks.effective() === 'voucher' ? '€15' : '€10',
          );
      });
    });
    effect(() => {
      const spaceID = this.$spaceID();
      if (spaceID)
        untracked(() => {
          this.load(spaceID);
          this.loadAskPage(spaceID);
          if (this.endedFor !== spaceID) {
            // Another team: drop the previous one's Completed list and any
            // answer still on its way for it.
            this.endedGeneration++;
            this.endedFor = undefined;
            this.$ended.set({ kind: 'loading' });
            if (this.$chosenTab() === 'completed') this.loadEnded();
          }
        });
    });
  }

  protected chooseTab(tab: unknown): void {
    if (tab !== 'planning' && tab !== 'live' && tab !== 'completed') return;
    this.$chosenTab.set(tab);
    // An open date form belongs to the tab it was opened on.
    this.$dating.set(undefined);
    if (tab === 'completed' && this.endedFor !== this.$spaceID())
      this.loadEnded();
  }

  protected loadEnded(): void {
    const spaceID = this.$spaceID();
    if (!spaceID) return;
    // Marked read only on success, so a failed read is retried on reopening.
    this.endedFor = undefined;
    const gen = ++this.endedGeneration;
    this.$ended.set({ kind: 'loading' });
    this.api.endedShows(spaceID).then(
      (shows) => {
        if (gen !== this.endedGeneration) return;
        this.endedFor = spaceID;
        this.$ended.set({ kind: 'ready', shows });
      },
      (err: unknown) => {
        if (gen === this.endedGeneration)
          this.$ended.set({
            kind: 'failed',
            text: planningErrorText(
              err,
              'We could not load your completed shows. Check the connection and retry.',
            ),
          });
      },
    );
  }

  /** "Ended Fri, 21 Nov, 19:00" in the organiser's own time. */
  protected endedText(show: PlannedShow): string | undefined {
    if (!show.endedAt) return undefined;
    const at = new Date(show.endedAt);
    if (Number.isNaN(at.getTime())) return undefined;
    return `Ended ${at.toLocaleString(undefined, {
      weekday: 'short',
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    })}`;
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

  protected openDate(show: PlannedShow): void {
    this.$rowError.set(undefined);
    this.$dating.set(show.id);
  }

  protected dateMoved(moved: PlannedShow): void {
    this.$dating.set(undefined);
    this.$state.update((st) =>
      st.kind === 'ready'
        ? {
            kind: 'ready',
            shows: st.shows.map((s) => (s.id === moved.id ? moved : s)),
          }
        : st,
    );
  }

  protected async cancelShow(show: PlannedShow): Promise<void> {
    if (this.$cancelling()) return;
    this.$rowError.set(undefined);
    if (!(await this.dialogs.confirm(CANCEL_CONFIRM))) return;
    this.$cancelling.set(show.id);
    this.$dating.set(undefined);
    try {
      const cancelled = await this.api.cancelShow({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.$state.update((st) =>
        st.kind === 'ready'
          ? {
              kind: 'ready',
              shows: st.shows.map((s) => (s.id === show.id ? cancelled : s)),
            }
          : st,
      );
    } catch (err) {
      this.$rowError.set({
        id: show.id,
        text: cancelErrorText(err, show).text,
      });
    } finally {
      this.$cancelling.set(undefined);
    }
  }

  protected editAskHandle(): void {
    this.$askDraft.set(this.$askPage()?.handle ?? '');
    this.$askError.set(undefined);
    this.$askEditing.set(true);
  }

  protected cancelAskEdit(): void {
    this.$askError.set(undefined);
    this.$askEditing.set(false);
  }

  protected onAskDraftInput(value: string): void {
    this.$askDraft.set(value);
    this.$askError.set(undefined);
  }

  protected async saveAskHandle(): Promise<void> {
    const spaceID = this.$spaceID();
    if (!spaceID || this.$askBusy() || !this.api.claimAskPage) return;
    const { handle, problem } = this.$askPreview();
    if (problem) {
      this.$askError.set(problem);
      return;
    }
    this.$askBusy.set(true);
    this.$askError.set(undefined);
    try {
      const saved = await this.api.claimAskPage(spaceID, handle);
      if (this.$spaceID() === spaceID) {
        this.$askPage.set(saved);
        this.$askEditing.set(false);
      }
    } catch (err) {
      if (this.$spaceID() === spaceID) {
        this.$askError.set(
          errorCode(err) === 'ask_handle_unavailable'
            ? 'That Ask page handle is already taken. Try another.'
            : planningErrorText(
                err,
                'We could not save your Ask page handle. Please try again.',
              ),
        );
      }
    } finally {
      this.$askBusy.set(false);
    }
  }

  protected async loadAskPage(spaceID: string): Promise<void> {
    const gen = ++this.askGeneration;
    this.$askEditing.set(false);
    this.$askError.set(undefined);
    this.$askLoadError.set(undefined);
    if (!this.api.getAskPage) {
      this.$askPage.set(null);
      return;
    }
    this.$askLoading.set(true);
    this.$askPage.set(undefined);
    try {
      const askPage = await this.api.getAskPage(spaceID);
      if (gen === this.askGeneration) this.$askPage.set(askPage);
    } catch (err) {
      if (gen === this.askGeneration) {
        this.$askLoadError.set(
          planningErrorText(
            err,
            'We could not load your Ask page right now. Retry.',
          ),
        );
      }
    } finally {
      if (gen === this.askGeneration) this.$askLoading.set(false);
    }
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
            'We could not load your shows. Check the connection and retry.',
          ),
        });
    }
  }
}
