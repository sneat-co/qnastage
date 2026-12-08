// askstage.tv/show/{code} for a plan, as its Space's owner and admins see it
// (show_by_code; Sheet 1a Q4, R5). Everyone else never reaches this page: the
// route falls through to the audience page, which says "no such show".
// Entry: create (replaceUrl), the /shows list, a deep link, Save or Cancel
// on the edit page. Exits: Edit → /{code}/edit; Delete (confirmed) →
// /shows?space= (replaceUrl); "My shows" → /shows?space=.
// Stays here: the date (set_show_date, change_show_date, remove_show_date),
// the level (edit_show), Publish (publish_show: the badge turns "Published";
// off until the plan has a date) and, once published, Cancel (cancel_show,
// confirmed: the badge turns "Cancelled"). A published show's date can still
// change here (at most two moves of the start); its date can't be removed.
//
// Dates are read and written in the browser's time zone, named in words
// ("Europe/London time"): the show's answer carries only the UTC start, not
// the zone it was dated in.
//
// show_by_code answers plans only, so a published show is on this page only
// in the visit that published it; reloaded, its address is the public page.

import { loginRedirectPath } from '@sneat/auth-core';
import { StudioDiscountsComponent } from './studio-discounts.component';
import { toSignal } from '@angular/core/rxjs-interop';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { FollowUpLinkComponent } from '../follow-up/follow-up-link.component';
import { SingleShowCheckoutComponent } from './single-show-checkout.component';
import { QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from './single-show-checkout-api';
import { QNASTAGE_APP_HOME } from '../app-home';
import {
  publicShowDisplay,
  publicShowPath,
  studioEditShowPath,
  studioPagePath,
  studioShowPath,
} from '../show-urls';
import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonInput } from '@ionic/angular/ion-input';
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
import { IonRadio } from '@ionic/angular/ion-radio';
import { IonRadioGroup } from '@ionic/angular/ion-radio-group';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  dateDiffers,
  QNASTAGE_TIME_ZONE,
  type DateDraft,
  dateProblems,
  draftOf,
  durationChoices,
  durationText,
  slotOf,
  todayIn,
  zoneWords,
} from './plan-dates';
import { startText, STATE_TEXT, singleShowTier } from './plan-labels';
import { QNASTAGE_PLANNING_API, type PlannedShow } from './planning-api';
import {
  QNASTAGE_DEMO_SLOTS_API,
  freeDemoAvailable,
  levelChoiceOf,
  levelOfChoice,
  type DemoSlots,
  type LevelChoice,
} from './demo-slots';
import { DemoSlotsPanelComponent } from './demo-slots-panel.component';
import {
  CANCEL_CONFIRM,
  DELETE_CONFIRM,
  cancelErrorText,
} from './planning-actions';
import { QNASTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { isNoSuchShow, planningErrorText } from './planning-errors';
import { PlanLookup } from './planning-routes';

type PageState =
  | { readonly kind: 'loading' }
  | { readonly kind: 'missing' }
  | { readonly kind: 'failed'; readonly text: string }
  | { readonly kind: 'deleted' }
  | { readonly kind: 'show'; readonly show: PlannedShow };

type Busy =
  'visibility' | 'level' | 'date' | 'publish' | 'delete' | 'cancel' | undefined;

import { TimeZonePickerComponent } from './time-zone-picker.component';
import { ShowTypeListComponent } from './show-type-list.component';
import { VISIBILITY_OPTIONS } from './plan-labels';

@Component({
  selector: 'qnastage-planned-show-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    TimeZonePickerComponent,
    ShowTypeListComponent,
    IonRadio,
    IonRadioGroup,
    StudioDiscountsComponent,
    DemoSlotsPanelComponent,
    SingleShowCheckoutComponent,
    FollowUpLinkComponent,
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
        <ion-title
          ><a [routerLink]="appHome" class="brand">AskStage.TV</a></ion-title
        >
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <div class="page wide">
        @let st = $state();
        @switch (st.kind) {
          @case ('loading') {
            <ion-card data-test="loading">
              <ion-item-divider color="light">
                <ion-label><h2>Loading the plan</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item
                  ><ion-skeleton-text animated style="width: 60%"
                /></ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('missing') {
            <ion-card data-test="missing" animate.enter="enter">
              <ion-item-divider color="light">
                <ion-label><h2>No such show</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap"
                    >No show answers to
                    <strong>{{
                      code() ||
                        (handle() && slug()
                          ? 'ask/' + handle() + '/' + slug()
                          : 'this address')
                    }}</strong
                    >.</ion-label
                  >
                </ion-item>
                <ion-item>
                  <ion-button routerLink="/studio" fill="outline"
                    >My shows</ion-button
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('failed') {
            <ion-card data-test="failed" animate.enter="enter">
              <ion-item-divider color="light">
                <ion-label><h2>We could not load the plan</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <ion-label class="ion-text-wrap problem">{{
                    st.text
                  }}</ion-label>
                  <ion-button slot="end" fill="outline" (click)="reload()"
                    >Retry</ion-button
                  >
                </ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('deleted') {
            <ion-card data-test="deleted" animate.enter="enter">
              <ion-item-divider color="light">
                <ion-label><h2>Deleted</h2></ion-label>
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item><ion-label>The plan is deleted.</ion-label></ion-item>
              </ion-list>
            </ion-card>
          }
          @case ('show') {
            @let show = st.show;
            @let planning = show.state === 'planning';
            <header class="head">
              <!-- The state badge on the title's line (founder, 2026-11-20). -->
              <div class="title-line">
                <h1 data-test="title">{{ show.title }}</h1>
                @for (s of [show.state]; track s) {
                  <ion-badge
                    class="badge-swap"
                    data-test="state"
                    [color]="stateText[s].color"
                    >{{ stateText[s].label }}</ion-badge
                  >
                }
              </div>
              <div class="meta">
                <!-- The public page, in a new tab (founder, 2026-11-20). -->
                @if (publicPathOf(show); as pubPath) {
                  <a
                    class="public-link"
                    data-test="public-link"
                    [href]="pubPath"
                    target="_blank"
                    rel="noopener"
                    >{{ publicDisplayOf(show) }}</a
                  >
                }
                @if (startOf(show); as when) {
                  <ion-note data-test="start">{{ when }}</ion-note>
                }
              </div>
            </header>

            <!-- Date and time first (founder, 2026-11-20: "Date and time
                 should be first card"). -->
            <!-- Date and time beside Visibility on larger screens
                 (founder, 2026-11-20). -->
            <div class="top-row">
              @if (planning || show.state === 'scheduled') {
                @let editing = $dateEditing() || (planning && !show.start);
                <ion-card data-test="date-card">
                  <ion-item-divider color="light">
                    <ion-label><h2>Date and time</h2></ion-label>
                    @if (!editing) {
                      <ion-button
                        slot="end"
                        fill="clear"
                        size="small"
                        data-test="change-date"
                        [disabled]="!!$busy()"
                        (click)="openDateForm(show)"
                        >Change</ion-button
                      >
                    }
                  </ion-item-divider>
                  @if (editing) {
                    @let d = $draft();
                    <ion-list
                      lines="none"
                      data-test="date-form"
                      animate.enter="enter"
                    >
                      <div class="date-grid">
                        <ion-item>
                          <ion-input
                            type="date"
                            label="Date"
                            labelPlacement="stacked"
                            data-test="date"
                            [min]="today()"
                            [value]="d.date"
                            [disabled]="!!$busy()"
                            (ionInput)="
                              setDraft({
                                date: $any($event).detail.value ?? '',
                              })
                            "
                          />
                        </ion-item>
                        <ion-item>
                          <ion-input
                            type="time"
                            label="Start time"
                            labelPlacement="stacked"
                            data-test="time"
                            [value]="d.time"
                            [disabled]="!!$busy()"
                            (ionInput)="
                              setDraft({
                                time: $any($event).detail.value ?? '',
                              })
                            "
                          />
                        </ion-item>
                        <ion-item>
                          <ion-select
                            label="Length"
                            labelPlacement="stacked"
                            interface="popover"
                            data-test="duration"
                            [value]="d.durationMinutes"
                            [disabled]="!!$busy()"
                            (ionChange)="
                              setDraft({
                                durationMinutes: +$any($event).detail.value,
                              })
                            "
                          >
                            @for (m of durations(d.durationMinutes); track m) {
                              <ion-select-option [value]="m">{{
                                durationOf(m)
                              }}</ion-select-option>
                            }
                          </ion-select>
                        </ion-item>
                      </div>
                      <!-- Time zone and Save on one row; Save only once the
                           date changed (founder, 2026-11-20: "I'd prefer
                           'Save date' And show only when changed"). -->
                      <div class="zone-row">
                        <qnastage-time-zone-picker
                          [zone]="$zone()"
                          [disabled]="!!$busy()"
                          (zoneChange)="setZone($event)"
                        />
                        <div class="zone-actions">
                          @if (show.start) {
                            <ion-button
                              fill="clear"
                              data-test="cancel-date"
                              [disabled]="!!$busy()"
                              (click)="closeDateForm()"
                              >Cancel</ion-button
                            >
                          }
                          @if (dateChanged(show)) {
                            <ion-button
                              data-test="save-date"
                              animate.enter="enter"
                              [disabled]="!!$busy()"
                              (click)="saveDate(show)"
                            >
                              @if ($busy() === 'date') {
                                <ion-spinner name="dots" />
                              } @else {
                                Save date
                              }
                            </ion-button>
                          }
                        </div>
                      </div>
                      @if ($dateTried()) {
                        @for (p of $dateProblems(); track p) {
                          <ion-item animate.enter="enter" animate.leave="leave">
                            <ion-label
                              class="ion-text-wrap problem"
                              data-test="date-problem"
                              >{{ p }}</ion-label
                            >
                          </ion-item>
                        }
                      }
                    </ion-list>
                  } @else {
                    <ion-list
                      lines="none"
                      data-test="date-view"
                      animate.enter="enter"
                    >
                      <ion-item>
                        <ion-label class="ion-text-wrap">
                          <h3 data-test="date-text">{{ startOf(show) }}</h3>
                          <p data-test="zone">{{ zoneText() }}</p>
                        </ion-label>
                        @if (planning) {
                          <ion-button
                            slot="end"
                            fill="clear"
                            color="danger"
                            data-test="remove-date"
                            [disabled]="!!$busy()"
                            (click)="removeDate(show)"
                          >
                            @if ($busy() === 'date') {
                              <ion-spinner name="dots" />
                            } @else {
                              Remove
                            }
                          </ion-button>
                        }
                      </ion-item>
                      @if (show.state === 'scheduled') {
                        <ion-item>
                          <ion-note class="ion-text-wrap hint"
                            >After publishing, the start can move at most twice.
                            The length can change any time before the
                            show.</ion-note
                          >
                        </ion-item>
                      }
                    </ion-list>
                  }
                  @if ($dateError(); as e) {
                    <ion-list
                      lines="none"
                      animate.enter="enter"
                      animate.leave="leave"
                    >
                      <ion-item>
                        <ion-label
                          class="ion-text-wrap problem"
                          data-test="date-error"
                          >{{ e }}</ion-label
                        >
                      </ion-item>
                    </ion-list>
                  }
                </ion-card>
              }

              @if (show.state !== 'cancelled') {
                <!-- Visibility (founder, 2026-11-20: "Let's have something like
                   'Visibility' card instead of Settings"; YouTube's three
                   levels; Private waits for an audience-side gate). -->
                <ion-card data-test="visibility-card">
                  <ion-item-divider color="light">
                    <ion-label
                      ><h2 id="visibility-title">Visibility</h2></ion-label
                    >
                  </ion-item-divider>
                  <ion-list lines="none">
                    <ion-radio-group
                      data-test="visibility"
                      [value]="show.visibility || 'unlisted'"
                      aria-labelledby="visibility-title"
                      (ionChange)="onVisibilityChange($any($event))"
                    >
                      @for (v of visibilityOptions; track v.value) {
                        <ion-item [attr.data-test]="'visibility-' + v.value">
                          <ion-radio
                            [value]="v.value"
                            [disabled]="!!$busy()"
                            justify="start"
                            labelPlacement="end"
                            alignment="start"
                          >
                            <span class="type-title">{{ v.title }} </span>
                            <span class="type-hint">{{ v.hint }}</span>
                          </ion-radio>
                        </ion-item>
                      }
                    </ion-radio-group>
                  </ion-list>
                </ion-card>
              }
            </div>

            @if (show.state === 'scheduled') {
              <ion-card data-test="published" animate.enter="enter">
                <ion-item-divider color="light">
                  <ion-label><h2>Published</h2></ion-label>
                </ion-item-divider>
                <ion-list lines="none">
                  <ion-item>
                    <ion-label class="ion-text-wrap">
                      The show is published. Its page at
                      {{
                        publicDisplayOf(show) ||
                          (pageHandle(show)
                            ? 'askstage.tv/ask/' + pageHandle(show)
                            : 'AskStage.TV')
                      }}
                      opens to everyone within about a minute.
                    </ion-label>
                  </ion-item>
                </ion-list>
              </ion-card>
            }
            @if (show.state === 'cancelled') {
              <ion-card data-test="cancelled" animate.enter="enter">
                <ion-item-divider color="light">
                  <ion-label><h2>Cancelled</h2></ion-label>
                </ion-item-divider>
                <ion-list lines="none">
                  <ion-item>
                    <ion-label class="ion-text-wrap">
                      The show page says Cancelled. Questions are no longer
                      shown.
                    </ion-label>
                  </ion-item>
                </ion-list>
              </ion-card>
            }

            @if (pageActive() && show.level.kind === 'video') {
              <qnastage-follow-up-link
                [code]="show.code"
                [phase]="show.state"
                [embed]="true"
              />
            }

            <ion-card>
              <ion-item-divider color="light">
                <ion-label><h2>Agenda</h2></ion-label>
                @if (planning) {
                  <ion-button
                    slot="end"
                    fill="clear"
                    size="small"
                    data-test="edit"
                    [disabled]="!!$busy()"
                    [routerLink]="editLinkOf(show)"
                    [queryParams]="
                      singleTier() === undefined
                        ? null
                        : {
                            singleTier: singleTier(),
                            space: space(),
                            show: this.show(),
                          }
                    "
                    >Edit</ion-button
                  >
                }
              </ion-item-divider>
              <ion-list lines="none">
                <ion-item>
                  <!-- Not ion-text-wrap: its white-space: normal !important
                       would drop the agenda's line breaks. -->
                  <ion-label class="agenda" data-test="agenda">
                    @if (show.description) {
                      {{ show.description }}
                    } @else {
                      <span class="hint">No agenda yet.</span>
                    }
                  </ion-label>
                </ion-item>
                @if (planning) {
                  <ion-item>
                    <ion-note class="ion-text-wrap hint"
                      >Only you and your team's admins can see this page until
                      you publish. Everyone else sees "no such show".</ion-note
                    >
                  </ion-item>
                }
              </ion-list>
            </ion-card>

            @if (planning) {
              <ion-card data-test="show-type-card">
                <ion-item-divider color="light">
                  <ion-label><h2 id="show-type-title">Show type</h2></ion-label>
                </ion-item-divider>
                <qnastage-show-type-list
                  labelledBy="show-type-title"
                  [value]="choiceOf(show)"
                  [slots]="$slots()"
                  [disabled]="!!$busy()"
                  (valueChange)="setLevel($event)"
                />
                <ion-list lines="none">
                  <ion-item>
                    <ion-note class="ion-text-wrap hint"
                      >You can change the show type until you publish. It is
                      fixed from then on.</ion-note
                    >
                  </ion-item>
                </ion-list>
              </ion-card>
            }

            @if (planning && show.level.demo && $slots(); as slots) {
              <qnastage-demo-slots-panel [slots]="slots" />
            }

            @if ($error(); as e) {
              <ion-list
                lines="none"
                animate.enter="enter"
                animate.leave="leave"
              >
                <ion-item>
                  <ion-label class="ion-text-wrap problem" data-test="error">{{
                    e
                  }}</ion-label>
                  @if ($offerDelete()) {
                    <ion-button
                      slot="end"
                      fill="outline"
                      color="danger"
                      data-test="offer-delete"
                      (click)="deletePlan(show)"
                      >Delete</ion-button
                    >
                  }
                </ion-item>
              </ion-list>
            }

            @if ($redemptionHelp(); as help) {
              <p>
                <a
                  routerLink="/purchases"
                  [queryParams]="{ space: show.spaceID }"
                  >View available shows by audience band</a
                >
              </p>
              <p>
                <a [routerLink]="editLinkOf(show)"
                  >Change this show’s channel</a
                >
              </p>
              @if (help === 'verification') {
                <p>
                  <a
                    href="mailto:support@askstage.tv?subject=Channel%20audience%20verification"
                    >Request manual audience verification</a
                  >
                </p>
              }
            }
            <div class="actions">
              @if (planning) {
                @if (
                  singleTier() !== undefined &&
                  (!checkoutTier() ||
                    space() !== show.spaceID ||
                    this.show() !== show.id)
                ) {
                  <p role="alert">
                    This checkout link does not match this show.
                    <a
                      routerLink="/checkout"
                      [queryParams]="{
                        tier: checkoutTier() ?? '0',
                        plan: 'single',
                      }"
                      >Choose a show</a
                    >
                  </p>
                } @else if (show.level.demo && !$uid()) {
                  <section data-test="demo-sign-in">
                    <p role="status">Sign in to check demo availability.</p>
                    <ion-button data-test="sign-in" (click)="signIn()"
                      >Sign in</ion-button
                    >
                  </section>
                } @else if (show.level.demo && !$slots()) {
                  <section data-test="demo-checking">
                    <p role="status">Checking demo availability…</p>
                    <ion-button
                      fill="outline"
                      data-test="retry-slots"
                      (click)="retrySlots()"
                      >Retry</ion-button
                    >
                  </section>
                } @else if (paidDemo(show)) {
                  <section data-test="demo-checkout">
                    <h2>Demo — €5</h2>
                    <p>
                      No free demo is available to you now. A demo is a
                      10-minute video show for €5.
                    </p>
                    @if (singleShowTestCheckoutEnabled) {
                      <qnastage-single-show-checkout
                        [show]="show"
                        [active]="pageActive()"
                      />
                    } @else {
                      <p>
                        Payment for {{ show.title }} is not open yet. Your draft
                        is saved.
                      </p>
                    }
                  </section>
                } @else if (checkoutTier(); as tier) {
                  <section data-test="single-show-handoff">
                    <h2>Single-show checkout</h2>
                    @if (singleShowTestCheckoutEnabled) {
                      <qnastage-single-show-checkout
                        [show]="show"
                        [active]="pageActive()"
                      />
                    } @else {
                      @if (show.level.kind === 'text') {
                        <p>
                          Text shows are free. Select Video above to prepare a
                          paid show.
                        </p>
                      } @else if (!show.start) {
                        <p>Set a date for this video show.</p>
                      }
                      <p>
                        Payment for {{ show.title }} is not open yet. Your draft
                        is saved.
                      </p>
                    }
                    <a
                      routerLink="/checkout"
                      [queryParams]="{
                        tier,
                        plan: 'single',
                        space: show.spaceID,
                        show: show.id,
                      }"
                      >Review single-show pricing</a
                    >
                    <p>
                      <a [routerLink]="studioShowLinkOf(show)"
                        >Return to regular publishing</a
                      >
                    </p>
                  </section>
                } @else {
                  <ion-button
                    data-test="publish"
                    [disabled]="!!$busy() || !show.start"
                    (click)="publish(show)"
                  >
                    @if ($busy() === 'publish') {
                      <ion-spinner name="dots" />
                    } @else if (show.level.kind === 'video') {
                      Publish
                    } @else {
                      Publish for free
                    }
                  </ion-button>
                  @if (show.level.kind === 'video') {
                    <a
                      routerLink="/checkout"
                      [queryParams]="{
                        tier: '0',
                        plan: 'single',
                        space: show.spaceID,
                        show: show.id,
                      }"
                      >Single-show pricing</a
                    >
                  }
                }
                <ion-button
                  fill="outline"
                  color="danger"
                  data-test="delete"
                  [disabled]="!!$busy()"
                  (click)="deletePlan(show)"
                >
                  @if ($busy() === 'delete') {
                    <ion-spinner name="dots" />
                  } @else {
                    Delete
                  }
                </ion-button>
              }
              @if (show.state === 'scheduled') {
                <ion-button
                  fill="outline"
                  color="danger"
                  data-test="cancel-show"
                  [disabled]="!!$busy()"
                  (click)="cancelShow(show)"
                >
                  @if ($busy() === 'cancel') {
                    <ion-spinner name="dots" />
                  } @else {
                    Cancel show
                  }
                </ion-button>
              }
              <ion-button
                fill="clear"
                [routerLink]="studioBackLink(show)"
                >My shows</ion-button
              >
            </div>
            @if (planning && !show.start) {
              <ion-note
                class="ion-text-wrap hint no-date"
                data-test="no-date"
                animate.enter="enter"
                >Set a date to publish</ion-note
              >
            }
            @if (planning) {
              <qnastage-studio-discounts />
            }
          }
        }
      </div>
    </ion-content>
  `,
})
export class PlannedShowPageComponent {
  protected readonly singleShowTestCheckoutEnabled = inject(
    QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED,
  );
  private readonly changeDetector = inject(ChangeDetectorRef);
  protected readonly pageActive = signal(true);
  ionViewWillEnter() {
    this.pageActive.set(true);
  }
  ionViewWillLeave() {
    this.pageActive.set(false);
    this.changeDetector.detectChanges();
  }
  protected readonly appHome = inject(QNASTAGE_APP_HOME);
  private readonly api = inject(QNASTAGE_PLANNING_API);
  private readonly dialogs = inject(QNASTAGE_PLANNING_DIALOGS);
  private readonly lookup = inject(PlanLookup);
  private readonly router = inject(Router);
  private readonly zone = inject(QNASTAGE_TIME_ZONE);
  /** The form's time zone: the browser's until the user picks another (not stored). */
  protected readonly $zone = signal(this.zone);

  /** Route params from /studio/p/{handle}/{code} or /ask/{handle}/{slug}. */
  readonly handle = input<string | undefined>(undefined);
  readonly code = input<string | undefined>(undefined);
  readonly slug = input<string | undefined>(undefined);
  readonly singleTier = input<string>();
  readonly space = input<string>();
  readonly show = input<string>();
  private readonly $resolvedHandle = signal<string | undefined>(undefined);

  protected pageHandle(show?: PlannedShow): string | undefined {
    return this.handle() || show?.askHandle || this.$resolvedHandle();
  }

  protected publicPathOf(show: PlannedShow): string | undefined {
    const h = this.pageHandle(show);
    return h && show.slug ? publicShowPath(h, show.slug) : undefined;
  }

  protected publicDisplayOf(show: PlannedShow): string {
    const h = this.pageHandle(show);
    return h && show.slug ? publicShowDisplay(h, show.slug) : '';
  }

  protected editLinkOf(show: PlannedShow): readonly string[] {
    const h = this.pageHandle(show);
    return h ? [studioEditShowPath(h, show.code)] : ['/studio'];
  }

  protected studioShowLinkOf(show: PlannedShow): readonly string[] {
    const h = this.pageHandle(show);
    return h ? [studioShowPath(h, show.code)] : ['/studio'];
  }

  protected studioBackLink(show?: PlannedShow): readonly string[] {
    const h = this.pageHandle(show);
    return h ? [studioPagePath(h)] : ['/studio'];
  }
  protected readonly checkoutTier = computed(() =>
    singleShowTier(this.singleTier()),
  );

  private readonly demoSlotsApi = inject(QNASTAGE_DEMO_SLOTS_API);
  protected readonly $uid = toSignal(inject(QNASTAGE_AUDIENCE_VIEWER).userID);
  /** The demo slots; unknown until read (or when the read fails). */
  protected readonly $slots = signal<DemoSlots | undefined>(undefined);
  protected readonly choiceOf = (show: PlannedShow) =>
    levelChoiceOf(show.level);
  /** A demo with no free slot for this account: it is published through the EUR 5 checkout. */
  protected readonly paidDemo = (show: PlannedShow): boolean =>
    !!show.level.demo && !!this.$slots() && !freeDemoAvailable(this.$slots());

  protected readonly stateText = STATE_TEXT;
  /** The start in the form's zone. */
  protected startOf(show: PlannedShow): string | undefined {
    return startText(show, this.$zone());
  }

  /** The zone the form opened in, to tell a zone change from none. */
  private dateBaseZone = this.$zone();

  /** Save shows only once something differs from the saved date (or there is none yet). */
  protected dateChanged(show: PlannedShow): boolean {
    return dateDiffers(show, this.$draft(), this.$zone());
  }

  protected setZone(zone: string): void {
    this.$zone.set(zone);
    this.$dateProblems.set(dateProblems(this.$draft(), zone));
  }
  protected readonly zoneText = computed(() => zoneWords(this.$zone()));
  protected readonly durations = durationChoices;
  protected readonly durationOf = durationText;
  protected readonly today = () => todayIn(this.$zone());
  protected readonly $state = signal<PageState>({ kind: 'loading' });
  /** The date form of a dated show is open (an undated plan always shows it). */
  protected readonly $dateEditing = signal(false);
  protected readonly $draft = signal<DateDraft>(draftOf({}, this.$zone()));
  /** Save was pressed: the form's problems show from then on. */
  protected readonly $dateTried = signal(false);
  protected readonly $dateError = signal<string | undefined>(undefined);
  /** The draft's problems, checked when it changes and again, with a fresh clock, on Save. */
  protected readonly $dateProblems = signal<string[]>([]);
  protected readonly $busy = signal<Busy>(undefined);
  protected readonly $error = signal<string | undefined>(undefined);
  /** cancel_show answered that the show is still a plan: offer Delete. */
  protected readonly $offerDelete = signal(false);
  protected readonly $redemptionHelp = signal<
    'band' | 'verification' | undefined
  >(undefined);
  protected readonly $show = computed(() => {
    const st = this.$state();
    return st.kind === 'show' ? st.show : undefined;
  });

  constructor() {
    // The slots belong to the signed-in account: read them when it is known and
    // again when it changes; until then (or if the read fails) a demo is not published.
    effect(() => {
      const uid = this.$uid();
      untracked(() => {
        this.$slots.set(undefined);
        this.slotsUser = uid;
        if (uid) void this.readSlots(uid);
      });
    });
    effect(() => {
      const code = this.code();
      const handle = this.handle();
      const slug = this.slug();
      if (code) {
        untracked(() => this.load(code, this.lookup.take(code)));
      } else if (handle && slug) {
        untracked(() => this.loadBySlug(handle, slug));
      }
    });
  }

  private slotsUser?: string;
  private async readSlots(uid: string): Promise<void> {
    let slots: DemoSlots | undefined;
    try {
      slots = await this.demoSlotsApi.demoSlots();
    } catch {
      slots = undefined;
    }
    if (this.slotsUser === uid) this.$slots.set(slots);
  }

  protected signIn(): void {
    this.router
      .navigateByUrl(loginRedirectPath(this.router.url))
      .catch(console.error);
  }

  protected retrySlots(): void {
    const uid = this.$uid();
    if (uid) void this.readSlots(uid);
  }

  protected reload(): void {
    const code = this.code();
    if (code) {
      void this.load(code);
    } else if (this.handle() && this.slug()) {
      void this.loadBySlug(this.handle()!, this.slug()!);
    }
  }

  private async loadBySlug(handle: string, slug: string): Promise<void> {
    this.$state.set({ kind: 'loading' });
    this.setError(undefined);
    const held = this.lookup.takeBySlug(handle, slug);
    if (held) {
      this.$resolvedHandle.set(handle);
      this.$state.set(
        held.state === 'planning' ? { kind: 'show', show: held } : { kind: 'missing' },
      );
      this.$draft.set(draftOf(held, this.$zone()));
      this.dateBaseZone = this.$zone();
      this.$dateProblems.set(dateProblems(this.$draft(), this.$zone()));
      return;
    }
    if (!this.api.studioShowBySlug) {
      this.$state.set({ kind: 'missing' });
      return;
    }
    try {
      const show = await this.api.studioShowBySlug(handle, slug);
      this.$resolvedHandle.set(handle);
      this.$state.set(
        show.state === 'planning' ? { kind: 'show', show } : { kind: 'missing' },
      );
      this.$draft.set(draftOf(show, this.$zone()));
      this.dateBaseZone = this.$zone();
      this.$dateProblems.set(dateProblems(this.$draft(), this.$zone()));
    } catch (err) {
      this.$state.set(
        isNoSuchShow(err)
          ? { kind: 'missing' }
          : {
              kind: 'failed',
              text: planningErrorText(
                err,
                'We could not load the plan. Check the connection and retry.',
              ),
            },
      );
    }
  }

  private setError(text: string | undefined, offerDelete = false): void {
    this.$error.set(text);
    this.$redemptionHelp.set(undefined);
    this.$offerDelete.set(offerDelete);
  }

  private async load(code: string, held?: PlannedShow): Promise<void> {
    this.$state.set({ kind: 'loading' });
    this.setError(undefined);
    let show: PlannedShow;
    try {
      show = held ?? (await this.api.showByCode(code));
    } catch (err) {
      this.$state.set(
        isNoSuchShow(err)
          ? { kind: 'missing' }
          : {
              kind: 'failed',
              text: planningErrorText(
                err,
                'We could not load the plan. Check the connection and retry.',
              ),
            },
      );
      return;
    }
    this.$state.set(
      show.state === 'planning' ? { kind: 'show', show } : { kind: 'missing' },
    );
    if (!this.handle() && !show.askHandle && this.api.getAskPage) {
      void this.api
        .getAskPage(show.spaceID)
        .then((ap) => {
          if (ap?.handle) this.$resolvedHandle.set(ap.handle);
        })
        .catch(() => undefined);
    }
    this.$draft.set(draftOf(show, this.$zone()));
    this.dateBaseZone = this.$zone();
    this.$dateProblems.set(dateProblems(this.$draft(), this.$zone()));
  }

  protected setDraft(change: Partial<DateDraft>): void {
    this.$draft.update((d) => ({ ...d, ...change }));
    this.$dateProblems.set(dateProblems(this.$draft(), this.$zone()));
  }

  protected openDateForm(show: PlannedShow): void {
    if (this.$busy()) return;
    this.$draft.set(draftOf(show, this.$zone()));
    this.dateBaseZone = this.$zone();
    this.$dateProblems.set(dateProblems(this.$draft(), this.$zone()));
    this.$dateTried.set(false);
    this.$dateError.set(undefined);
    this.$dateEditing.set(true);
  }

  protected closeDateForm(): void {
    // Cancel puts the zone back too, so the header and date view read as before.
    this.$zone.set(this.dateBaseZone);
    this.$dateEditing.set(false);
    this.$dateTried.set(false);
    this.$dateError.set(undefined);
  }

  /** set_show_date for an undated plan, change_show_date for a dated show. */
  protected async saveDate(show: PlannedShow): Promise<void> {
    if (this.$busy()) return;
    this.$dateTried.set(true);
    this.$dateError.set(undefined);
    // Fresh at submit time: the start can pass while the form sits open.
    this.$dateProblems.set(
      dateProblems(this.$draft(), this.$zone(), new Date()),
    );
    if (this.$dateProblems().length) return;
    const step = show.start ? 'change-date' : 'set-date';
    const body = {
      spaceID: show.spaceID,
      showID: show.id,
      ...slotOf(this.$draft(), this.$zone()),
    };
    this.$busy.set('date');
    try {
      const dated = show.start
        ? await this.api.changeShowDate(body)
        : await this.api.setShowDate(body);
      this.$state.set({ kind: 'show', show: dated });
      this.closeDateForm();
    } catch (err) {
      this.$dateError.set(
        planningErrorText(
          err,
          'We could not tell whether the date was saved. Reload the page to check.',
          step,
        ),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }

  /** remove_show_date: the plan is undated again, and its form keeps the old date to set it back. */
  protected async removeDate(show: PlannedShow): Promise<void> {
    if (this.$busy()) return;
    this.$dateError.set(undefined);
    this.$busy.set('date');
    try {
      const undated = await this.api.removeShowDate({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.$draft.set(draftOf(show, this.$zone()));
      this.dateBaseZone = this.$zone();
      this.$dateProblems.set(dateProblems(this.$draft(), this.$zone()));
      this.$dateTried.set(false);
      this.$state.set({ kind: 'show', show: undated });
    } catch (err) {
      this.$dateError.set(
        planningErrorText(
          err,
          'We could not tell whether the date was removed. Reload the page to check.',
          'remove-date',
        ),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }

  /** Public or unlisted (set_show_visibility); the answer's show is the truth. */
  protected readonly visibilityOptions = VISIBILITY_OPTIONS;

  /** The group is put back to the saved choice at once; see setVisibility. */
  protected onVisibilityChange(event: CustomEvent<{ value: unknown }>): void {
    const group = event.target as { value?: unknown } | null;
    if (group) group.value = this.$show()?.visibility || 'unlisted';
    void this.setVisibility(event.detail?.value);
  }

  protected async setVisibility(chosen: unknown): Promise<void> {
    if (chosen !== 'public' && chosen !== 'unlisted') return;
    const show = this.$show();
    const visibility: 'public' | 'unlisted' = chosen;
    if (!show || this.$busy() || visibility === (show.visibility ?? 'unlisted'))
      return;
    this.$busy.set('visibility');
    this.setError(undefined);
    this.$state.set({ kind: 'show', show: { ...show, visibility } });
    try {
      const saved = await this.api.setShowVisibility({
        spaceID: show.spaceID,
        showID: show.id,
        visibility,
      });
      this.$state.set({ kind: 'show', show: saved });
    } catch (err) {
      this.$state.set({ kind: 'show', show });
      this.setError(
        planningErrorText(err, 'The visibility was not changed. Try again.'),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }

  protected async setLevel(choice: LevelChoice): Promise<void> {
    const show = this.$show();
    if (!show || this.$busy() || choice === levelChoiceOf(show.level)) return;
    const level = levelOfChoice(choice);
    this.$busy.set('level');
    this.setError(undefined);
    this.$state.set({
      kind: 'show',
      show: { ...show, level, demo: level.demo ?? false },
    });
    try {
      const saved = await this.api.editShow({
        spaceID: show.spaceID,
        showID: show.id,
        level,
      });
      this.$state.set({ kind: 'show', show: saved });
    } catch (err) {
      this.$state.set({ kind: 'show', show });
      this.setError(
        planningErrorText(err, 'The level was not changed. Try again.'),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }

  protected async publish(show: PlannedShow): Promise<void> {
    if (this.$busy()) return;
    this.$busy.set('publish');
    this.setError(undefined);
    try {
      const published = await this.api.publishShow({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.$state.set({ kind: 'show', show: published });
    } catch (err) {
      if (this.$show() !== show) return;
      const status = (err as { status?: number })?.status;
      const code = (err as { error?: { error?: { code?: string } } })?.error
        ?.error?.code;
      if (show.level.kind === 'video') {
        if (status === 409 && code === 'redemption_audience_exceeds_band') {
          this.setError(
            'This channel’s audience is larger than your available show credits cover. Your credit balance is unchanged.',
          );
          this.$redemptionHelp.set('band');
          return;
        }
        if (
          (status === 409 && code === 'redemption_audience_unverified') ||
          (status === 503 && code === 'redemption_audience_unavailable')
        ) {
          this.setError(
            'We couldn’t verify this channel’s current audience. Your credit balance is unchanged. Retry or request a manual check.',
          );
          this.$redemptionHelp.set('verification');
          return;
        }
      }
      this.setError(
        planningErrorText(
          err,
          'We could not tell whether the show was published. Reload the page to check.',
          'publish',
        ),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }

  protected async cancelShow(show: PlannedShow): Promise<void> {
    if (this.$busy()) return;
    this.setError(undefined);
    if (!(await this.dialogs.confirm(CANCEL_CONFIRM))) return;
    this.$busy.set('cancel');
    try {
      const cancelled = await this.api.cancelShow({
        spaceID: show.spaceID,
        showID: show.id,
      });
      this.$state.set({ kind: 'show', show: cancelled });
    } catch (err) {
      const e = cancelErrorText(err, show);
      this.setError(e.text, e.offerDelete);
    } finally {
      this.$busy.set(undefined);
    }
  }

  protected async deletePlan(show: PlannedShow): Promise<void> {
    if (this.$busy()) return;
    this.setError(undefined);
    if (!(await this.dialogs.confirm(DELETE_CONFIRM(show.code)))) return;
    this.$busy.set('delete');
    try {
      // Success also when the plan is already gone (delete_show.json).
      await this.api.deleteShow({ spaceID: show.spaceID, showID: show.id });
      this.$state.set({ kind: 'deleted' });
      const back = this.studioBackLink(show);
      await this.router.navigate([...back], {
        replaceUrl: true,
      });
    } catch (err) {
      this.setError(
        planningErrorText(
          err,
          'We could not tell whether the plan was deleted. Try again.',
        ),
      );
    } finally {
      this.$busy.set(undefined);
    }
  }
}
