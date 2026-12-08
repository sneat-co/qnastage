// /shows/new?space=: plan a show. Title, agenda, the show type (Text Q&A,
// Video demo, Video AMA; the paid Video AMA by default, founder 2026-11-20)
// and the expected audience (small by default,
// P3), all sent with create_show. No date yet: these screens do not use the
// dating routes yet.
// Entry: /shows "Plan a show". Exits: Create → /{code} (replaceUrl), with a
// toast that shows the share link and a Copy button;
// Cancel → /shows?space=. A refusal stays here with its text.
// Which Space (never named "Space" here, owner 13:49Z): ?space=, else the
// only one, else the one last used on this device, else "Plan for" asks
// once. With none, the first Create makes one (organiser-space.ts); an
// invited member without an owner or admin role is asked to see the owner.

import { QNASTAGE_APP_HOME } from '../app-home';
import {
  defaultShowSlug,
  normalizeShowSlug,
  validateShowSlug,
} from '../show-urls';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  computed,
  effect,
  inject,
  input,
  linkedSignal,
  signal,
  untracked,
} from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { ShowChannelFieldsComponent } from './show-channel-fields.component';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTextarea } from '@ionic/angular/ion-textarea';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import {
  QNASTAGE_DEVICE_STORE,
  LAST_PLANNING_SPACE_KEY,
  OrganiserSpace,
  OrganiserSpaceError,
  silentSpace,
} from './organiser-space';
import { AUDIENCE_TEXT, singleShowTier } from './plan-labels';
import {
  AGENDA_MAX_BYTES,
  leftText,
  newPlanRequestID,
  planProblems,
  TITLE_MAX_BYTES,
} from './plan-form';
import { QNASTAGE_PLANNER } from './planner';
import {
  QNASTAGE_PLANNING_API,
  type AudienceSize,
  COUNTERS_OF,
  DEFAULT_CALLER_SECONDS,
  DEFAULT_VISIBILITY,
} from './planning-api';
import {
  QNASTAGE_DEMO_SLOTS_API,
  freeDemoAvailable,
  levelOfChoice,
  type DemoSlots,
  type LevelChoice,
} from './demo-slots';
import { DemoSlotsPanelComponent } from './demo-slots-panel.component';
import { ShowTypeListComponent } from './show-type-list.component';
import { QNASTAGE_PLANNING_DIALOGS } from './planning-dialogs';
import { planningErrorText } from './planning-errors';
import { PlanLookup } from './planning-routes';

@Component({
  selector: 'qnastage-new-show-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    RouterLink,
    IonButton,
    IonButtons,
    IonCard,
    IonContent,
    IonHeader,
    IonInput,
    ShowChannelFieldsComponent,
    ShowTypeListComponent,
    DemoSlotsPanelComponent,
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
    IonSpinner,
    IonTextarea,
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
        <header class="head"><h1>Plan a show</h1></header>
        @let mode = $mode();
        @if (mode === 'account-failed') {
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
        } @else if (mode === 'missing-team') {
          <p role="alert">This team is unavailable for single-show checkout.</p>
          <a
            routerLink="/purchases"
            [queryParams]="{ plan: 'single', tier: checkoutTier() }"
            >Choose your team</a
          >
        } @else if (mode === 'ask-owner') {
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
        } @else {
          <ion-card>
            <ion-item-divider color="light">
              <ion-label><h2>The show</h2></ion-label>
            </ion-item-divider>
            <ion-list>
              @if (mode === 'pick' || $chosen()) {
                <ion-item data-test="plan-for">
                  <ion-select
                    data-test="plan-for-select"
                    label="Plan for"
                    interface="popover"
                    placeholder="Choose"
                    [value]="$spaceID()"
                    [disabled]="$sending()"
                    (ionChange)="$chosen.set($any($event).detail.value)"
                  >
                    @for (s of $spaces() ?? []; track s.id) {
                      <ion-select-option [value]="s.id">{{
                        s.title
                      }}</ion-select-option>
                    }
                  </ion-select>
                </ion-item>
              }
              <ion-item>
                <ion-input
                  data-test="title"
                  label="Title"
                  [helperText]="$titleLeft()"
                  labelPlacement="stacked"
                  placeholder="AMA: home studios"
                  [value]="$title()"
                  [disabled]="$sending()"
                  (ionInput)="$title.set($any($event).detail.value ?? '')"
                />
              </ion-item>
              <ion-item>
                <ion-input
                  data-test="show-slug"
                  [label]="
                    'Show URL (askstage.tv/ask/' +
                    ($pageHandle() || 'your-page') +
                    '/)'
                  "
                  helperText="Defaults to today's date (YYYY-MM-DD). Edit anytime before publishing."
                  labelPlacement="stacked"
                  placeholder="2026-12-20"
                  [value]="$slug()"
                  [disabled]="$sending()"
                  (ionInput)="$slug.set($any($event).detail.value ?? '')"
                />
              </ion-item>
              <ion-item>
                <ion-textarea
                  data-test="agenda"
                  label="Agenda"
                  [helperText]="$agendaLeft()"
                  labelPlacement="stacked"
                  placeholder="What the show is about (optional)"
                  [autoGrow]="true"
                  [rows]="3"
                  [value]="$agenda()"
                  [disabled]="$sending()"
                  (ionInput)="$agenda.set($any($event).detail.value ?? '')"
                />
              </ion-item>
            </ion-list>
          </ion-card>

          <ion-card data-test="show-type-card">
            <ion-item-divider color="light">
              <ion-label><h2>Show type</h2></ion-label>
            </ion-item-divider>
            <qnastage-show-type-list
              [value]="$level()"
              [slots]="$slots()"
              [disabled]="$sending()"
              (valueChange)="$level.set($event)"
            />
            <ion-list lines="none">
              <ion-item>
                <ion-note class="ion-text-wrap hint">
                  @if ($level() === 'demo' && $slots() && !$freeDemo()) {
                    No free demo is available to you now, so the demo costs €5
                    and you pay when you publish.
                  } @else if ($level() === 'video') {
                    When you publish, we check whether your team can run a show
                    at this audience tier.
                  }
                  You can change the show type until you publish.
                </ion-note>
              </ion-item>
              @if ($level() === 'video') {
                <qnastage-show-channel-fields
                  [(platform)]="$platform"
                  [(handle)]="$handle"
                  [disabled]="$sending()"
                />
              }
            </ion-list>
          </ion-card>

          @if ($level() === 'demo' && $slots(); as slots) {
            <qnastage-demo-slots-panel [slots]="slots" />
          }

          <ion-card>
            <ion-item-divider color="light">
              <ion-label><h2>Expected audience</h2></ion-label>
            </ion-item-divider>
            <ion-list lines="none">
              <ion-item>
                <ion-segment
                  data-test="audience"
                  [value]="$audience()"
                  [disabled]="$sending()"
                  (ionChange)="$audience.set($any($event).detail.value)"
                >
                  <ion-segment-button value="small"
                    ><ion-label>{{
                      audienceText.small.label
                    }}</ion-label></ion-segment-button
                  >
                  <ion-segment-button value="large"
                    ><ion-label>{{
                      audienceText.large.label
                    }}</ion-label></ion-segment-button
                  >
                </ion-segment>
              </ion-item>
              <ion-item>
                <ion-note class="ion-text-wrap hint">{{
                  audienceText[$audience()].hint
                }}</ion-note>
              </ion-item>
            </ion-list>
          </ion-card>

          @if ($shownProblems().length || $error()) {
            <ion-list
              lines="none"
              data-test="problems"
              animate.enter="enter"
              animate.leave="leave"
            >
              @for (p of $shownProblems(); track p) {
                <ion-item animate.enter="enter"
                  ><ion-label class="ion-text-wrap problem">{{
                    p
                  }}</ion-label></ion-item
                >
              }
              @if ($error(); as e) {
                <ion-item
                  ><ion-label class="ion-text-wrap problem" data-test="error">{{
                    e
                  }}</ion-label></ion-item
                >
              }
            </ion-list>
          }
          <div class="actions">
            <ion-button
              data-test="create"
              [disabled]="$sending() || !$canCreate()"
              (click)="create()"
            >
              @if ($sending()) {
                <ion-spinner name="dots" />
              } @else {
                Create the plan
              }
            </ion-button>
            <ion-button
              fill="clear"
              data-test="cancel"
              [disabled]="$sending()"
              [routerLink]="
                checkoutTier()
                  ? '/purchases'
                  : $pageHandle()
                    ? ['/studio/p', $pageHandle()]
                    : '/studio'
              "
              [queryParams]="
                checkoutTier()
                  ? { space: $spaceID(), tier: checkoutTier(), plan: 'single' }
                  : { space: $spaceID() }
              "
              >Cancel</ion-button
            >
          </div>
        }
      </div>
    </ion-content>
  `,
})
export class NewShowPageComponent {
  protected readonly appHome = inject(QNASTAGE_APP_HOME);
  private readonly api = inject(QNASTAGE_PLANNING_API);
  private readonly dialogs = inject(QNASTAGE_PLANNING_DIALOGS);
  private readonly lookup = inject(PlanLookup);
  private readonly router = inject(Router);
  private readonly planner = inject(QNASTAGE_PLANNER);
  private readonly organiserSpace = inject(OrganiserSpace);
  private readonly device = inject(QNASTAGE_DEVICE_STORE);

  /** Route param from /studio/p/{handle}/new-show. */
  readonly handle = input<string | undefined>(undefined);
  /** Legacy/fallback space input for tests or checkout. */
  readonly space = input<string | undefined>(undefined);
  readonly singleTier = input<string>();
  private readonly $resolvedHandleSpace = signal<
    { readonly handle: string; readonly spaceID: string } | undefined
  >(undefined);
  protected readonly $pageHandle = computed(
    () => this.handle() || this.$resolvedAskHandle() || '',
  );
  private readonly $resolvedAskHandle = signal<string | undefined>(undefined);

  protected readonly audienceText = AUDIENCE_TEXT;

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
  /** The user's pick in "Plan for", when several Spaces need asking. */
  protected readonly $chosen = signal<string | undefined>(undefined);
  private readonly remembered = this.device.get(LAST_PLANNING_SPACE_KEY);
  protected readonly $spaceID = computed(() => {
    const spaces = this.$spaces();
    const fromHandle = this.$resolvedHandleSpace();
    if (
      fromHandle &&
      fromHandle.handle === this.handle() &&
      (!spaces?.length || spaces.some((s) => s.id === fromHandle.spaceID))
    ) {
      return fromHandle.spaceID;
    }
    if (!spaces?.length) return undefined;
    const chosen = this.$chosen();
    if (chosen && spaces.some((s) => s.id === chosen)) return chosen;
    return silentSpace(spaces, this.space(), this.remembered);
  });
  /**
   * loading: the user record is not read yet; account-failed: it could not
   * be read (nothing is ever created then); ask-owner: an invited member
   * with no owner or admin role; auto: no Space at all, Create makes one;
   * pick: several, none chosen yet; ready.
   */
  protected readonly $mode = computed(() => {
    const account = this.$account();
    if (account === 'failed') return 'account-failed';
    if (account !== 'ready') return 'loading';
    const spaces = this.$spaces();
    const members = this.$memberSpaces();
    if (spaces === undefined || members === undefined) return 'loading';
    const requested = this.space();
    if (
      this.checkoutTier() &&
      requested &&
      !spaces.some((s) => s.id === requested)
    )
      return 'missing-team';
    if (!spaces.length) return members ? 'ask-owner' : 'auto';
    return this.$spaceID() ? 'ready' : 'pick';
  });
  private readonly $userID = toSignal(this.planner.userID);
  protected readonly $canCreate = computed(
    () => !!this.$userID() && ['auto', 'ready'].includes(this.$mode()),
  );

  protected readonly $title = signal('');
  protected readonly $slug = signal(defaultShowSlug());
  protected readonly $platform = signal('youtube');
  protected readonly $handle = signal('');
  protected readonly $agenda = signal('');
  /** `?level=demo` preselects the demo (the link after a refused demo room). */
  readonly level = input<string>();
  protected readonly $level = linkedSignal<LevelChoice>(() =>
    this.initialLevel(),
  );
  private readonly demoSlotsApi = inject(QNASTAGE_DEMO_SLOTS_API);
  /** The demo slots; unknown until read (or when the read fails). */
  protected readonly $slots = signal<DemoSlots | undefined>(undefined);
  protected readonly $freeDemo = computed(() =>
    freeDemoAvailable(this.$slots()),
  );
  protected readonly $audience = signal<AudienceSize>('small');
  protected readonly $sending = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);
  private readonly $tried = signal(false);
  protected readonly $titleLeft = computed(() =>
    leftText(this.$title(), TITLE_MAX_BYTES),
  );
  protected readonly $agendaLeft = computed(() =>
    leftText(this.$agenda(), AGENDA_MAX_BYTES),
  );
  protected readonly $shownProblems = computed(() => {
    if (!this.$tried()) return [];
    const base = planProblems({
      title: this.$title(),
      description: this.$agenda(),
    });
    const slugErr = validateShowSlug(this.$slug());
    return slugErr ? [...base, slugErr] : base;
  });

  /**
   * Drawn once for this form and renewed when its identity/lifetime changes. A retry after a lost answer sends the same one,
   * and the server answers the plan it already made (create_show_repeat.json).
   */
  private requestID = newPlanRequestID();
  private generation = 0;
  private navigatingGeneration?: number;

  constructor() {
    const destroyRef = inject(DestroyRef);
    destroyRef.onDestroy(() => this.invalidate());
    let previous: string | undefined;
    this.planner.userID
      .pipe(takeUntilDestroyed(destroyRef))
      .subscribe((uid) => {
        if (previous !== uid) {
          this.slotsUser = undefined;
          this.invalidate();
          // Never show one account's demo slots to another.
          this.$slots.set(undefined);
        }
        previous = uid;
        if (uid) void this.loadSlots(uid);
      });
    // Resolve /studio/p/{handle}/new-show to its Space ID + channels.
    effect(() => {
      const h = this.handle();
      const readStudio = this.api.getStudioAskPage;
      if (!h || !readStudio) return;
      untracked(() => {
        const gen = this.generation;
        void readStudio
          .call(this.api, h)
          .then((state) => {
            if (this.generation !== gen || this.handle() !== h) return;
            this.$resolvedHandleSpace.set({
              handle: h,
              spaceID: state.spaceID,
            });
            if (state.askPage?.handle) {
              this.$resolvedAskHandle.set(state.askPage.handle);
            }
            const primary = state.channels[0];
            if (primary && !this.$handle().trim()) {
              this.$platform.set(primary.platform);
              this.$handle.set(primary.handle);
            }
          })
          .catch(() => undefined);
      });
    });
    // Pre-fill channel platform & handle from the selected AskStage page when
    // the organiser hasn't typed a channel handle yet.
    effect(() => {
      const sid = this.$spaceID();
      const readState = this.api.getSpaceAskPageState;
      if (!sid || !readState) return;
      untracked(() => {
        const gen = this.generation;
        void readState
          .call(this.api, sid)
          .then((state) => {
            if (this.generation !== gen || this.$spaceID() !== sid) return;
            if (state.askPage?.handle) {
              this.$resolvedAskHandle.set(state.askPage.handle);
            }
            if (this.$handle().trim()) return;
            const primary = state.channels[0];
            if (!primary) return;
            this.$platform.set(primary.platform);
            this.$handle.set(primary.handle);
          })
          .catch(() => undefined);
      });
    });
  }

  private slotsUser?: string;
  private async loadSlots(uid: string): Promise<void> {
    this.slotsUser = uid;
    let slots: DemoSlots | undefined;
    try {
      slots = await this.demoSlotsApi.demoSlots();
    } catch {
      slots = undefined;
    }
    // A slow answer for a user who has since signed out or switched is dropped.
    if (this.slotsUser === uid) this.$slots.set(slots);
  }

  private initialLevel(): LevelChoice {
    if (this.checkoutTier()) return 'video';
    // The paid video show is selected by default (founder, 2026-11-20:
    // "Last option (selected by default) is the current paid").
    if (this.level() === 'demo') return 'demo';
    return this.level() === 'text' ? 'text' : 'video';
  }

  protected checkoutTier(): string | undefined {
    return singleShowTier(this.singleTier());
  }

  private invalidate(): void {
    this.generation++;
    this.requestID = newPlanRequestID();
    this.$platform.set('youtube');
    this.$handle.set('');
    this.$title.set('');
    this.$slug.set(defaultShowSlug());
    this.$agenda.set('');
    this.$chosen.set(undefined);
    this.$level.set(this.initialLevel());
    this.$audience.set('small');
    this.$tried.set(false);
    this.$error.set(undefined);
    this.$sending.set(false);
  }

  ionViewWillLeave(): void {
    // The successful create navigates away itself before offering its link.
    // Other cached-page departures retire pending work immediately.
    if (this.navigatingGeneration !== this.generation) this.invalidate();
  }

  protected async create(): Promise<void> {
    const generation = this.generation;
    const current = () => generation === this.generation;
    const mode = this.$mode();
    if (!this.$canCreate() || this.$sending()) return;
    this.$tried.set(true);
    this.$error.set(undefined);
    const draft = { title: this.$title(), description: this.$agenda() };
    const slugErr = validateShowSlug(this.$slug());
    if (planProblems(draft).length || slugErr) return;
    const normalizedSlug = normalizeShowSlug(this.$slug());
    const channel =
      this.$level() === 'video' && this.$handle().trim()
        ? {
            platform: this.$platform().trim().toLowerCase(),
            handle: this.$handle().trim(),
          }
        : undefined;
    if (channel && !channel.platform) {
      this.$error.set('Enter the platform for this channel.');
      return;
    }
    this.$sending.set(true);
    let spaceID = this.$spaceID();
    if (mode === 'auto') {
      try {
        spaceID = (await this.organiserSpace.ensure()).id;
      } catch (err) {
        if (!current()) return;
        this.$error.set(
          err instanceof OrganiserSpaceError
            ? 'We could not set up your shows. Try again.'
            : planningErrorText(
                err,
                'We could not set up your shows. Check the connection and try again.',
              ),
        );
        this.$sending.set(false);
        return;
      }
    }
    if (!current()) return;
    if (!spaceID) {
      this.$sending.set(false);
      return;
    }
    try {
      const description = draft.description.trim();
      const show = await this.api.createShow({
        spaceID,
        requestID: this.requestID,
        title: draft.title.trim(),
        slug: normalizedSlug,
        ...(description ? { description } : {}),
        ...(channel ? { channel } : {}),
        settings: {
          visibility: DEFAULT_VISIBILITY,
          callerSeconds: DEFAULT_CALLER_SECONDS,
          counters: COUNTERS_OF[this.$audience()],
        },
        level: levelOfChoice(this.$level()),
      });
      if (!current()) return;
      this.device.set(LAST_PLANNING_SPACE_KEY, show.spaceID);
      this.lookup.hold(show);
      this.navigatingGeneration = generation;
      const targetHandle = this.$pageHandle() || show.askHandle;
      const targetCommands = targetHandle
        ? ['/studio/p', targetHandle, show.code]
        : ['/studio'];
      const navigated = await this.router.navigate(targetCommands, {
        replaceUrl: true,
        ...(this.checkoutTier()
          ? {
              queryParams: {
                singleTier: this.checkoutTier(),
                space: show.spaceID,
                show: show.id,
              },
            }
          : {}),
      });
      if (!current() || !navigated) return;
      // The link is the first thing an organiser wants (review suggestion 1).
      const shareTarget =
        targetHandle && show.slug
          ? `ask/${targetHandle}/${show.slug}`
          : show.code;
      this.dialogs.shareLink(shareTarget).catch(console.error);
    } catch (err) {
      if (!current()) return;
      this.$error.set(
        planningErrorText(
          err,
          'We could not tell whether the plan was made. Send it again: it will not be made twice.',
        ),
      );
    } finally {
      if (this.navigatingGeneration === generation)
        this.navigatingGeneration = undefined;
      if (current()) this.$sending.set(false);
    }
  }
}
