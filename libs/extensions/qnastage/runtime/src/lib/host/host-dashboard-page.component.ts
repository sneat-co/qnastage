// The host and moderator dashboard at /studio/show/{code}: the waiting queue
// (approve, decline), the question on air (mark answered, hide), the approved
// list by votes (present, hide), the answered list (hide) and the audience's
// questions switch (pause, reopen any number of times, close for good).
// Staff can privately review tagged clips when the queue supplies their metadata.
// Flow map:
//   side menu "Studio" / home "Hosting a show?" ──▶ /studio (My shows, or "Open a show by code") ──▶ this page
//   this page ──Back──▶ /studio
//   this page (signed out) ──Sign in──▶ /login#/studio/show/{code} ──▶ back here
//   this page (unknown code, not staff, or no connection) ──Enter another code──▶ /studio
//   this page ──Open the audience page──▶ /show/{code} (new tab)
//   every command ──▶ stays here; the lists refresh from the server
//   this page (staff confirmed) ──Open video room──▶ shared room panel ──Back──▶ dashboard

import { ApprovedClipComponent } from '../board/approved-clip.component';
import { FollowUpLinkComponent } from '../follow-up/follow-up-link.component';
import { ShareLinkComponent } from '../brand/share-link.component';
import { StreamWatchEditorComponent } from './stream-watch-editor.component';
import { ShowVisibilityComponent } from './show-visibility.component';
import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  computed,
  effect,
  inject,
  input,
  OnDestroy,
  signal,
  untracked,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { VERTICAL_STOPPED } from './video-picture';
import { HostCaptionsComponent } from '../captions/host-captions.component';
import { HostProgramMonitorComponent } from './host-program-monitor.component';
import { StreamStatusLineComponent } from './stream-status-line.component';
import { StreamLayoutControlsComponent } from './stream-layout-controls.component';
import { AlertController } from '@ionic/angular/alert-controller';
import { IonBackButton } from '@ionic/angular/ion-back-button';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonItemGroup } from '@ionic/angular/ion-item-group';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonText } from '@ionic/angular/ion-text';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { loginRedirectPath } from '@sneat/auth-core';
import { distinctUntilChanged, merge, scan } from 'rxjs';
import { AudienceBoardService } from '../audience/audience-board.service';
import { QNASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import type { BoardRow } from '../board/board-sync';
import { ModeratorClipReviewComponent } from './moderator-clip-review.component';
import { HostBoardService, type QuestionCommand } from './host-board.service';
import {
  agoText,
  approvedActions,
  showActions,
  canFinish,
  groupApproved,
  isOver,
  orderQueue,
  permissionsOf,
  queueActions,
  submissionsActions,
  takesLive,
  type DashboardContext,
  videoQuestionsUsedUp,
} from './host-dashboard';
import type { WaitingQuestion } from './host-source';
import {
  VideoStartPanelComponent,
  type VideoStartContext,
} from './video-start-panel.component';
import {
  HostBroadcastPanelComponent,
  type HostBroadcastContext,
} from './host-broadcast-panel.component';
import { HostViewersComponent } from './host-viewers.component';
import { HostGuestsComponent } from '../guest/host-guests.component';
import { ShowClockComponent } from './show-clock.component';
import { ShowRoomPanelComponent } from '../room/show-room-panel.component';
import { AudienceBroadcastConsentService } from '../call-in/audience-broadcast-consent.service';
import { HostCallInOffersComponent } from '../call-in/host-call-in-offers.component';
import { HostCallInTurnComponent } from '../call-in/host-call-in-turn.component';
import { type CallInScope, readCallInConsent } from '../call-in/call-in-source';
import { SneatRoomAdmissionSource } from '../room/room-admission-source';
import { createShowRoomEntry } from '../room/show-room-entry';
import { QNASTAGE_PUBLIC_PAGE_API } from '../public/public-page-api';
import { publicShowDisplay, publicShowPath, studioPagePath } from '../show-urls';

type Tab = 'queue' | 'approved';
type ShowRoomEntry = ReturnType<typeof createShowRoomEntry>;

@Component({
  selector: 'qnastage-host-dashboard-page',
  templateUrl: './host-dashboard-page.component.html',
  styleUrl: './host-dashboard-page.component.scss',
  providers: [AudienceBoardService, HostBoardService],
  viewProviders: [AudienceBroadcastConsentService],
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ApprovedClipComponent,
    ModeratorClipReviewComponent,
    FollowUpLinkComponent,
    ShareLinkComponent,
    StreamWatchEditorComponent,
    ShowVisibilityComponent,
    RouterLink,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonButtons,
    IonBackButton,
    IonButton,
    IonContent,
    IonCard,
    IonList,
    IonItem,
    IonItemGroup,
    IonItemDivider,
    IonLabel,
    IonNote,
    IonBadge,
    IonIcon,
    IonText,
    IonSegment,
    IonSegmentButton,
    IonSkeletonText,
    IonSpinner,
    ShowRoomPanelComponent,
    ShowClockComponent,
    HostViewersComponent,
    HostGuestsComponent,
    VideoStartPanelComponent,
    HostCaptionsComponent,
    HostProgramMonitorComponent,
    StreamStatusLineComponent,
    StreamLayoutControlsComponent,
    HostBroadcastPanelComponent,
    HostCallInOffersComponent,
    HostCallInTurnComponent,
  ],
})
export class HostDashboardPageComponent implements OnDestroy {
  /** Route params from /studio/p/{handle}/{code}. */
  readonly handle = input<string | undefined>(undefined);
  readonly code = input.required<string>();
  private readonly publicPages = inject(QNASTAGE_PUBLIC_PAGE_API, {
    optional: true,
  });
  private readonly $showSlug = signal<string | undefined>(undefined);
  protected readonly $backHref = computed(() =>
    this.handle() ? studioPagePath(this.handle()!) : '/studio',
  );
  protected readonly $publicShowPath = computed(() => {
    const h = this.handle();
    const s = this.$showSlug();
    return h && s ? publicShowPath(h, s) : undefined;
  });
  protected readonly $publicPath = computed(() => {
    const exact = this.$publicShowPath();
    if (exact) return exact;
    const h = this.handle();
    return h ? `/ask/${h}` : '/shows/';
  });
  protected readonly $publicDisplay = computed(() => {
    const h = this.handle();
    const s = this.$showSlug();
    return h && s
      ? publicShowDisplay(h, s)
      : h
        ? `askstage.tv/ask/${h}`
        : '';
  });
  protected readonly $shareHandle = computed(() => this.handle() ?? '');
  protected readonly $shareSlug = computed(() => this.$showSlug() ?? '');

  protected readonly board = inject(AudienceBoardService);
  protected readonly staff = inject(HostBoardService);
  private readonly alerts = inject(AlertController);
  private readonly router = inject(Router);
  private readonly viewer = inject(QNASTAGE_AUDIENCE_VIEWER);
  private readonly changeDetector = inject(ChangeDetectorRef);
  private readonly broadcastConsent = inject(AudienceBroadcastConsentService);

  /** Undefined until sign-in state is known. */
  protected readonly $signedIn = toSignal(this.viewer.signedIn);
  private readonly $viewerID = toSignal(this.viewer.userID);
  // Count distinct stream transitions before signals can coalesce a quick
  // sign-out/sign-in back to the same identity. Duplicate auth emissions
  // must not close a room or bypass its pending retry deadline.
  private readonly $authGeneration = toSignal(
    merge(
      this.viewer.signedIn.pipe(distinctUntilChanged()),
      this.viewer.userID.pipe(distinctUntilChanged()),
    ).pipe(scan((generation) => generation + 1, 0)),
    { initialValue: 0 },
  );
  // Keep a distinct identity even when the route returns to the same code
  // before an effect can run. Room access loss does not change the poll scope.
  private readonly $staffScope = computed(() => {
    this.$authGeneration();
    return { code: this.code() };
  });
  // Open intent belongs to the exact entry approved when the button was pressed.
  private readonly $openedRoomEntry = signal<ShowRoomEntry | undefined>(
    undefined,
  );
  protected readonly $roomOpen = computed(
    () => this.$openedRoomEntry() === this.$roomEntry(),
  );
  private readonly roomAdmission = inject(SneatRoomAdmissionSource);
  private readonly $roomRetirement = signal(0);
  // Keep this actor/show's pending deadline while retiring local credentials.
  private readonly $roomRetry = computed(() => {
    this.$staffScope();
    this.staff.$accessGeneration();
    return { at: 0 };
  });
  /** The demo room was refused for a full pool or a spent account: offer a new demo. */
  protected readonly $demoRefused = signal(false);
  protected readonly $roomEntry = computed<ShowRoomEntry>(() => {
    const { code } = this.$staffScope();
    this.$roomRetirement();
    const entry: ShowRoomEntry = createShowRoomEntry(
      this.roomAdmission,
      code,
      () => this.$roomOpen() && this.canOpenRoom(entry),
      this.$roomRetry(),
      false,
      () => this.$demoRefused.set(true),
    );
    return entry;
  });
  private readonly $confirmedRoomEntry = signal<ShowRoomEntry | undefined>(
    undefined,
  );

  protected readonly skeletonRows = [1, 2, 3];
  protected readonly $tab = signal<Tab>('queue');
  private readonly $now = signal(Date.now());
  private readonly clockTimer = setInterval(
    () => this.$now.set(Date.now()),
    30_000,
  );

  protected readonly $answer = this.staff.$answer;
  /** Shown while live once the 9:16 feed stopped. */
  protected readonly verticalStopped = VERTICAL_STOPPED;
  protected readonly $role = computed(() => this.$answer()?.role);
  protected readonly $perm = computed(() => permissionsOf(this.$role()));
  protected readonly $title = computed(
    () => this.$answer()?.header.title || 'AskStage show',
  );
  // P6: the public fields from the highest version seen (BoardSync takes the
  // staff answer's fields too), so the dashboard and the list agree.
  protected readonly $state = computed(
    () => this.board.$view()?.state ?? this.$answer()?.state,
  );
  protected readonly $submissions = computed(
    () => this.board.$view()?.submissions ?? this.$answer()?.submissions,
  );
  protected readonly $over = computed(() => isOver(this.$state()));
  protected readonly $canOpenRoom = computed(() =>
    this.canOpenRoom(this.$roomEntry()),
  );

  protected readonly $videoVisible = signal(true);
  private readonly callInEnabled = !!readCallInConsent();
  private readonly $offerAuthority = computed(() => {
    this.$answer();
    return this.staff.authorityGeneration;
  });
  private readonly $hostBroadcastStage = computed<CallInScope>(() => {
    const staffScope = this.$staffScope();
    const authority = this.$offerAuthority();
    return {
      code: staffScope.code,
      current: () =>
        this.$staffScope() === staffScope &&
        this.$offerAuthority() === authority &&
        this.$role() === 'host' &&
        this.$canPrepareVideo(),
    };
  });

  private readonly $unresolvedHostBroadcastScope = signal<
    ReturnType<typeof this.$staffScope> | undefined
  >(undefined);
  protected readonly $hostBroadcastScopes = computed<
    readonly HostBroadcastContext[]
  >(() => {
    const scope = this.$staffScope();
    return [
      {
        code: scope.code,
        current: () =>
          this.$staffScope() === scope &&
          this.$signedIn() === true &&
          !!this.$viewerID() &&
          this.$videoVisible(),
        stage: () => this.$hostBroadcastStage(),
        retireRoom: () => this.retireRoomForBroadcastWithdrawal(),
        unresolvedStageWrite: () =>
          this.$unresolvedHostBroadcastScope() === scope,
        setUnresolvedStageWrite: (unresolved) => {
          if (this.$staffScope() === scope)
            this.$unresolvedHostBroadcastScope.set(
              unresolved ? scope : undefined,
            );
        },
      },
    ];
  });
  private readonly $broadcastRoomBlocked = computed(() =>
    this.broadcastConsent.blocksBackstage(this.$hostBroadcastScopes()[0]),
  );

  protected readonly $offerScopes = computed<readonly CallInScope[]>(() => {
    const entry = this.$roomEntry();
    const authority = this.$offerAuthority();
    return [
      {
        code: this.code(),
        current: () =>
          this.callInEnabled &&
          this.$videoVisible() &&
          this.isCurrentStaff(entry) &&
          this.$offerAuthority() === authority &&
          this.$role() === 'host' &&
          this.$state() === 'live',
      },
    ];
  });
  protected readonly $turnScopes = computed<readonly CallInScope[]>(() => {
    const entry = this.$roomEntry();
    const authority = this.$offerAuthority();
    return [
      {
        code: this.code(),
        current: () =>
          this.callInEnabled &&
          this.$videoVisible() &&
          this.isCurrentStaff(entry) &&
          this.$offerAuthority() === authority &&
          this.$role() === 'host' &&
          (this.$state() === 'live' || this.$over()),
      },
    ];
  });
  /** A video show (the board answer says so); only video shows have viewers. */
  protected readonly $isVideo = computed(() => !!this.$answer()?.video);
  protected readonly $canPrepareVideo = computed(
    () =>
      this.$videoVisible() &&
      this.isCurrentStaff(this.$roomEntry()) &&
      this.staff.$connected() &&
      this.$perm().runShow &&
      ['scheduled', 'live'].includes(this.$state() ?? ''),
  );
  // Stable identity: board polls update permissions/answers but must not erase an open form.
  protected readonly $videoContexts = computed<readonly VideoStartContext[]>(
    () => {
      const entry = this.$roomEntry();
      return [
        {
          code: this.code(),
          current: () => this.$canPrepareVideo() && this.isCurrentStaff(entry),
        },
      ];
    },
  );
  protected videoAttempted(): void {
    void this.staff.read();
  }
  ionViewWillEnter(): void {
    this.$videoVisible.set(true);
  }

  protected readonly $groups = computed(() =>
    groupApproved(this.board.$view()),
  );
  protected readonly $queue = computed(() => orderQueue(this.staff.$queue()));

  protected readonly $ctx = computed<DashboardContext>(() => ({
    role: this.$role(),
    state: this.$state(),
    submissions: this.$submissions(),
    onAir: this.board.$view()?.current,
    connected: this.staff.$connected(),
    busy: this.staff.$busy(),
    demoCaps: this.$answer()?.demoCaps,
  }));
  protected readonly $demo = computed(() => !!this.$answer()?.demo);
  protected readonly $guestsLeft = computed(
    () => this.$answer()?.demoCaps?.guestsLeft,
  );
  protected readonly $videoUsedUp = computed(() =>
    videoQuestionsUsedUp(this.$ctx()),
  );
  protected readonly $subActions = computed(() =>
    submissionsActions(this.$ctx()),
  );
  protected readonly $hasDate = computed(() => !!this.$answer()?.header.start);
  protected readonly $show = computed(() => showActions(this.$ctx()));
  protected readonly $startText = computed(() => {
    const start = this.$answer()?.header.start;
    const t = start ? Date.parse(start) : NaN;
    if (Number.isNaN(t)) return 'No date yet';
    return new Date(t).toLocaleString(undefined, {
      weekday: 'short',
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    });
  });

  constructor() {
    effect(() => {
      const code = this.code();
      const handle = this.handle();
      const api = this.publicPages;
      const demo = this.$demo();
      untracked(() => {
        this.$showSlug.set(undefined);
        if (!code || !handle || !api || demo) return;
        void api
          .show(code)
          .then((res) => {
            if (this.code() === code && res.show.slug) {
              this.$showSlug.set(res.show.slug);
            }
          })
          .catch(() => undefined);
      });
    });
    effect(() => {
      // Changing identity/show or losing access closes the media view.
      // Restored access requires another explicit Open/Join action.
      this.$staffScope();
      this.staff.$problem();
      this.$over();
      this.closeRoom();
    });
    effect(() => {
      if (this.$broadcastRoomBlocked()) {
        untracked(() => this.retireRoomEntry());
      }
    });
    effect(() => {
      const scope = this.$staffScope();
      untracked(() => {
        if (this.$unresolvedHostBroadcastScope() !== scope)
          this.$unresolvedHostBroadcastScope.set(undefined);
      });
      this.$confirmedRoomEntry.set(undefined);
      this.board.close();
      if (!this.$signedIn()) {
        this.staff.close();
        return;
      }
      // The public list opens only once the server has accepted this person
      // as staff, so a refused dashboard reads nothing else.
      let boardOpen = false;
      this.staff.open(scope.code, (fields) => {
        // The route or auth signal can change before this effect reopens the board.
        if (scope !== this.$staffScope() || this.$signedIn() !== true) return;
        this.$confirmedRoomEntry.set(this.$roomEntry());
        if (!boardOpen) {
          boardOpen = true;
          this.board.open(scope.code);
        }
        this.board.seen(fields);
      });
    });
  }

  ionViewWillLeave(): void {
    this.$videoVisible.set(false);
    this.broadcastConsent.close();
    // Ionic caches routed pages and detaches their change detectors before
    // this event. Destroy the child now: a signal-only update could leave
    // admission or media alive until the cached page becomes visible again.
    this.closeRoom();
    this.changeDetector.detectChanges();
  }

  ngOnDestroy(): void {
    clearInterval(this.clockTimer);
    this.broadcastConsent.close();
    this.staff.close();
    this.board.close();
  }

  private isCurrentStaff(entry: ShowRoomEntry): boolean {
    return (
      this.$signedIn() === true &&
      this.$roomEntry() === entry &&
      this.$confirmedRoomEntry() === entry &&
      this.$answer() !== undefined
    );
  }

  private canOpenRoom(entry: ShowRoomEntry): boolean {
    return (
      this.$videoVisible() &&
      this.isCurrentStaff(entry) &&
      !this.$over() &&
      !this.$broadcastRoomBlocked()
    );
  }

  protected openRoomForVideo(): void {
    const entry = this.$roomEntry();
    if (this.canOpenRoom(entry)) this.openRoom(entry);
  }

  protected openRoom(entry: ShowRoomEntry): void {
    if (this.canOpenRoom(entry)) {
      this.$demoRefused.set(false);
      this.$openedRoomEntry.set(entry);
    }
  }

  private retireRoomEntry(): void {
    const wasCurrent = this.isCurrentStaff(this.$roomEntry());
    this.closeRoom();
    this.$roomRetirement.update((generation) => generation + 1);
    if (wasCurrent) this.$confirmedRoomEntry.set(this.$roomEntry());
  }

  private retireRoomForBroadcastWithdrawal(): void {
    this.retireRoomEntry();
    // Destroy the active panel and abort its admission before sending withdrawal.
    this.changeDetector.detectChanges();
  }

  protected closeRoom(): void {
    this.$openedRoomEntry.set(undefined);
  }

  protected clipReviewKey(q: WaitingQuestion): string {
    return JSON.stringify([
      this.code(),
      this.$authGeneration(),
      this.staff.authorityGeneration,
      q.id,
      q.video?.clipTag,
      q.video?.stillTag,
      q.video?.seconds,
      q.video?.textSource,
      q.video?.aiText,
      q.text,
    ]);
  }

  protected readonly clipReviewCurrent = (id: string, key: string): boolean => {
    const q = this.$queue().find((item) => item.id === id);
    return (
      !!q &&
      !!q.video &&
      this.$videoVisible() &&
      this.$connectedForReview() &&
      this.isCurrentStaff(this.$roomEntry()) &&
      this.clipReviewKey(q) === key &&
      !this.$over()
    );
  };

  protected readonly $connectedForReview = computed(
    () => this.staff.$connected() && this.$signedIn() === true,
  );

  protected queueActions(q: WaitingQuestion) {
    return queueActions(this.$ctx(), q);
  }

  protected approvedActions(row: BoardRow) {
    const a = approvedActions(this.$ctx(), row);
    // Never act on a question whose text the page is withholding (P1).
    return row.text === undefined ? { ...a, hide: false, present: false } : a;
  }

  protected canFinish(row: BoardRow | undefined): boolean {
    return canFinish(this.$ctx(), row);
  }

  protected ago(q: WaitingQuestion): string {
    return agoText(q.submittedAt, this.$now());
  }

  protected onTab(ev: Event): void {
    const v = (ev as CustomEvent).detail?.value;
    if (v === 'queue' || v === 'approved') this.$tab.set(v);
  }

  protected run(command: QuestionCommand, id: string): void {
    void this.staff.command(command, id);
  }

  /** A question whose text its author removed is presented plainly: the backend refuses a paid take of it. */
  protected takesLive(row: BoardRow): boolean {
    return takesLive(this.staff.$answer()?.canTakeLive, row);
  }

  protected takeLive(id: string): void {
    void this.staff.command('present', id, undefined, true);
  }

  protected confirmHide(row: BoardRow): Promise<void> {
    const onAir = row.id === this.board.$view()?.current;
    return this.confirm(
      onAir ? 'Hide the question on air?' : 'Hide this question?',
      onAir
        ? `“${row.text ?? ''}” goes off air and leaves the audience's list at once. It cannot be shown again.`
        : `“${row.text ?? ''}” leaves the audience's list at once and cannot be shown again.`,
      'Hide',
      () => {
        const current = this.board
          .$view()
          ?.rows.find(({ id }) => id === row.id);
        return current !== undefined && this.approvedActions(current).hide;
      },
      () => this.staff.command('hide', row.id),
    );
  }

  protected confirmClose(): Promise<void> {
    return this.confirm(
      'Close questions?',
      'Nobody can send a new question for the rest of this show. Voting stays open until the show ends.',
      'Close questions',
      () => this.$subActions().close,
      () => this.staff.setSubmissions('closed'),
    );
  }

  protected confirmEnd(): Promise<void> {
    return this.confirm(
      'End the show?',
      'Nothing can be put on air after this. Votes are counted; you can still hide a question.',
      'End show',
      () => this.$show().end,
      () => this.staff.showCommand('end'),
    );
  }

  private async confirm(
    header: string,
    message: string,
    ok: string,
    allowed: () => boolean,
    run: () => Promise<unknown>,
  ): Promise<void> {
    const entry = this.$roomEntry();
    const generation = this.staff.authorityGeneration;
    const canConfirm = () =>
      this.isCurrentStaff(entry) &&
      this.staff.authorityGeneration === generation &&
      allowed();
    if (!canConfirm()) return;
    const alert = await this.alerts.create({
      header,
      message,
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        {
          text: ok,
          role: 'destructive',
          handler: () => {
            if (canConfirm()) void run().catch(console.error);
          },
        },
      ],
    });
    if (canConfirm()) await alert.present();
  }

  protected pause(): void {
    void this.staff.setSubmissions('paused');
  }

  protected resume(): void {
    void this.staff.setSubmissions('open');
  }

  protected signIn(): void {
    this.router
      .navigateByUrl(loginRedirectPath(this.router.url))
      .catch(console.error);
  }

  protected retry(): void {
    void this.staff.read();
    this.board.reconnect();
  }
}
