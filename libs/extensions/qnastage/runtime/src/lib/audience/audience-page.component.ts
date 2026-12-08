// The audience's show page at askstage.tv/show/{code}: the public question list
// (on air, up next by votes, answered), voting, and asking a typed question.
// Flow map:
//   stream shows askstage.tv/show/{code} ──▶ this page
//   home page ("Join a show", code form) ──Open the show──▶ this page
//   this page ──Vote while signed out──▶ /login#/{code} ──▶ back here
//   this page ──Send question while signed out──▶ draft kept in the tab
//     (sessionStorage) ──▶ /login#/{code} ──▶ back here: the same submit
//     continues with the same request ID (owner, 2026-11-15; review N1)
//   this page ──Send question──▶ stays; "Your questions" shows the server's status
//   this page ──Withdraw (own question)──▶ stays; the row reads "Withdrawn"
//   this page (unknown code or no connection) ──Enter another code──▶ home page

import {
  QNASTAGE_TEST_QUESTION_BOOSTS,
  QuestionBoostComponent,
  type BoostVisit,
} from './question-boost.component';
import { ApprovedClipComponent } from '../board/approved-clip.component';
import { ViewerWatchComponent } from '../room/viewer-watch.component';
import { OnStreamCaptionsComponent } from '../captions/on-stream-captions.component';
import { GuestBackstageComponent } from '../guest/guest-backstage.component';
import { FollowUpLinkComponent } from '../follow-up/follow-up-link.component';
import { ShareLinkComponent } from '../brand/share-link.component';
import { StreamPlayerComponent } from './stream-player.component';
import { CallerFollowUpComponent } from '../follow-up/caller-follow-up.component';
import { QNASTAGE_APP_HOME } from '../app-home';
import {
  afterNextRender,
  ChangeDetectorRef,
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  Injector,
  input,
  OnDestroy,
  effect,
  signal,
  untracked,
} from '@angular/core';
import { DOCUMENT, NgTemplateOutlet } from '@angular/common';
import { Meta, Title } from '@angular/platform-browser';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { distinctUntilChanged, merge, scan } from 'rxjs';
import { IonAvatar } from '@ionic/angular/ion-avatar';
import {
  QNASTAGE_PARTICIPANT_CLIPS,
  hasParticipantClipConfig,
} from './participant-clip-api';
import {
  ParticipantClipComponent,
  type ClipVisit,
} from './participant-clip.component';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonFooter } from '@ionic/angular/ion-footer';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import {
  AudienceCallInService,
  type AudienceCallInScope,
} from '../call-in/audience-call-in.service';
import { AudienceBroadcastConsentService } from '../call-in/audience-broadcast-consent.service';
import type { CallInScope } from '../call-in/call-in-source';
import {
  CallerPromptComponent,
  type CallerPromptScope,
} from '../call-in/caller-prompt.component';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonText } from '@ionic/angular/ion-text';
import { IonTextarea } from '@ionic/angular/ion-textarea';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { loginRedirectPath } from '@sneat/auth-core';
import { QnastageSiteFooterComponent } from '../brand/qnastage-site-footer.component';
import { QnastageWordmarkComponent } from '../brand/qnastage-wordmark.component';
import { showMeta } from '../brand/show-meta';
import {
  QNASTAGE_PUBLIC_PAGE_API,
  type AskShowStatus,
  type ShowVisibility,
} from '../public/public-page-api';
import { DYNAMIC_SHOW_TARGETS, publicShowUrl } from '../show-urls';
import {
  applyPageMeta,
  type HeadServices,
  resetPageMeta,
} from '../brand/page-meta';
import {
  DISPLAY_NAME_MAX_CHARS,
  QUESTION_TEXT_MAX_CHARS,
  VIDEO_QUESTION_MAX_SECONDS,
  WAITING_QUESTIONS_PER_PERSON,
} from '../board/board-answers';
import type { BoardRow } from '../board/board-sync';
import { errorText, isTryAgain, tryAgainDelayMs } from '../api-errors';
import { QNASTAGE_SUPPORT_EMAIL, reportHref } from '../report/report-link';
import { AudienceBoardService } from './audience-board.service';
import { audienceSections, votable } from './audience-sections';
import {
  QNASTAGE_AUDIENCE_SOURCE,
  QNASTAGE_AUDIENCE_VIEWER,
  type MyQuestionStatus,
} from './audience-source';
import {
  afterWithdraw,
  type HeldMyQuestions,
  type MyQuestionRow,
  myQuestionRows,
  waitingCount,
} from './my-questions';
import {
  buildIcs,
  countdown,
  countdownText,
  icsDataURL,
  initials,
  type QuestionDraft,
  startText,
  visitorTimeZone,
} from '../preshow/preshow';
import { QNASTAGE_TAB_DRAFTS, preShowOf } from '../preshow/preshow-source';
import { forgetViewerDrafts } from './viewer-drafts';
import {
  charCount,
  questionProblems,
  type Submission,
  submissionFor,
} from './question-form';

/** "Your questions" is read again at most this often after the board moves (it moves on approve and hide). */
const MINE_AFTER_CHANGE_MS = 3_000;
/** … and every 30 s while one of them is waiting. */
const MINE_WHILE_WAITING_MS = 30_000;
/** Automatic repeats of a "try again" answer before the page asks the visitor. */
const TRY_AGAIN_REPEATS = 3;
/** Shown when the question cannot be kept across the sign-in. */
export const DRAFT_NOT_KEPT_TEXT =
  'This browser cannot keep your question while you sign in. Copy it, sign in with the button at the top, then paste it and send.';
/** The counts' age is shown; past 30 s during the show the page says it is behind (Appendix P). */
const COUNTS_STALE_MS = 30_000;

type AudienceUserScope = { code: string; user: string | undefined };

@Component({
  selector: 'qnastage-audience-page',
  templateUrl: './audience-page.component.html',
  styleUrl: './audience-page.component.scss',
  providers: [
    AudienceBoardService,
    AudienceCallInService,
    AudienceBroadcastConsentService,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ApprovedClipComponent,
    QuestionBoostComponent,
    FollowUpLinkComponent,
    ShareLinkComponent,
    StreamPlayerComponent,
    ViewerWatchComponent,
    OnStreamCaptionsComponent,
    NgTemplateOutlet,
    RouterLink,
    GuestBackstageComponent,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonButton,
    IonContent,
    IonFooter,
    IonCard,
    IonList,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonNote,
    IonAvatar,
    ParticipantClipComponent,
    IonBadge,
    IonIcon,
    IonText,
    IonInput,
    IonTextarea,
    IonSkeletonText,
    IonSpinner,
    QnastageWordmarkComponent,
    QnastageSiteFooterComponent,
    CallerPromptComponent,
    CallerFollowUpComponent,
  ],
})
export class AudiencePageComponent implements OnDestroy {
  protected readonly appHome = inject(QNASTAGE_APP_HOME);
  /** Route params for /ask/{handle}/{slug} (including /live and /next CTA shortcuts). */
  readonly handle = input<string>('');
  readonly slug = input<string>('');
  /** Optional direct show code (used in unit tests). */
  readonly code = input<string>('');

  private readonly publicPages = inject(QNASTAGE_PUBLIC_PAGE_API, {
    optional: true,
  });
  protected readonly $askStatus = signal<
    'idle' | 'loading' | AskShowStatus | 'missing'
  >('idle');
  private readonly $resolved = signal<
    | { readonly handle: string; readonly slug: string; readonly code: string }
    | undefined
  >(undefined);
  /** The resolved show code driving board/live/voting/rooms. */
  protected readonly $activeCode = computed(
    () => this.$resolved()?.code || this.code(),
  );
  protected readonly $displayHandle = computed(
    () => this.$resolved()?.handle || this.handle(),
  );
  protected readonly $displaySlug = computed(
    () => this.$resolved()?.slug || this.slug(),
  );
  protected readonly $displayAddress = computed(() => {
    const h = this.$displayHandle();
    const s = this.$displaySlug();
    return h && s ? `askstage.tv/ask/${h}/${s}` : '';
  });

  /** D22: the mailto report link, or undefined while no inbox is configured. */
  protected reportHref(questionID?: string): string | undefined {
    return reportHref(this.supportEmail, this.$activeCode(), questionID);
  }

  protected readonly board = inject(AudienceBoardService);
  private readonly source = inject(QNASTAGE_AUDIENCE_SOURCE);
  private readonly router = inject(Router);
  private readonly viewer = inject(QNASTAGE_AUDIENCE_VIEWER);
  /** The draft and a Subscribe tap survive the sign-in round trip (memory + this tab). */
  private readonly drafts = inject(QNASTAGE_TAB_DRAFTS);
  private readonly titleService = inject(Title);
  /**
   * public_page/{code}'s answer for one code: its visibility (unlisted when
   * the read fails), and the title, description and state that stand in
   * until the live board answers. Keyed by code, so nothing of one show is
   * read as another's.
   */
  private readonly $public = signal<
    | {
        code: string;
        slug?: string;
        askHandle?: string;
        visibility: ShowVisibility;
        title?: string;
        description?: string;
        state?: string;
      }
    | undefined
  >(undefined);
  /** The code whose head the edge rendered: the first one this page shows. */
  private edgeCode?: string;
  /** The edge's head is still in the document: no other code was shown since. */
  private edgeHeld = true;
  private readonly meta = inject(Meta);
  private readonly document = inject(DOCUMENT);
  private readonly supportEmail = inject(QNASTAGE_SUPPORT_EMAIL);
  protected readonly callIn = inject(AudienceCallInService);
  protected readonly broadcast = inject(AudienceBroadcastConsentService);
  private readonly changeDetector = inject(ChangeDetectorRef);

  protected readonly maxText = QUESTION_TEXT_MAX_CHARS;
  protected readonly maxName = DISPLAY_NAME_MAX_CHARS;
  protected readonly maxWaiting = WAITING_QUESTIONS_PER_PERSON;
  protected readonly fullAccountID = this.viewer.fullAccountID
    ? toSignal(this.viewer.fullAccountID)
    : () => undefined;
  private readonly clipConfig = inject(QNASTAGE_PARTICIPANT_CLIPS, {
    optional: true,
  });
  protected readonly selectedClip = signal<ClipVisit | undefined>(undefined);
  protected readonly clipVisit = computed(
    () => {
      const scope = this.$privateScope();
      const stamp = this.$live()?.stampID;
      const eligible = () =>
        !!stamp &&
        this.$live()?.stampID === stamp &&
        hasParticipantClipConfig(this.clipConfig) &&
        scope === this.$privateScope() &&
        !!scope.user &&
        this.fullAccountID() === scope.user &&
        this.$signedIn() &&
        this.$callInVisible() &&
        this.$live()?.header.code === scope.code &&
        !this.$ended() &&
        !this.$planning() &&
        this.$submissions() === 'open' &&
        this.clipConfig.eligible(scope.code, scope.user) === true;
      return eligible()
        ? { code: scope.code, scope, stamp, current: eligible }
        : undefined;
    },
    {
      // Counts and board versions change during recording. Only a different
      // show incarnation, viewer visit or loss of eligibility retires the take.
      equal: (a, b) => a?.scope === b?.scope && a?.stamp === b?.stamp,
    },
  );
  protected clipSent() {
    this.selectedClip.set(undefined);
    this.$sent.set(true);
    this.askMine(0);
  }
  protected readonly videoSeconds = VIDEO_QUESTION_MAX_SECONDS;
  protected readonly skeletonRows = [1, 2, 3];

  protected readonly $signedIn = toSignal(this.viewer.signedIn, {
    initialValue: false,
  });
  private readonly $userID = toSignal(this.viewer.userID);
  private readonly displayName = toSignal(this.viewer.displayName);
  private readonly $viewerGeneration = toSignal(
    merge(
      this.viewer.signedIn.pipe(distinctUntilChanged()),
      this.viewer.userID.pipe(distinctUntilChanged()),
    ).pipe(scan((generation) => generation + 1, 0)),
    { initialValue: 0 },
  );
  private readonly $privateScope = computed(() => {
    this.$viewerGeneration();
    return { code: this.$activeCode(), user: this.$userID() };
  });
  private readonly boostConfigured =
    inject(QNASTAGE_TEST_QUESTION_BOOSTS, { optional: true }) === true;
  protected readonly boostVisits = computed<readonly BoostVisit[]>(
    () => {
      const scope = this.$privateScope(),
        stamp = this.$live()?.stampID;
      if (
        !this.boostConfigured ||
        !scope.user ||
        !stamp ||
        !this.$signedIn() ||
        this.fullAccountID() !== scope.user ||
        this.$live()?.header.code !== scope.code
      )
        return [];
      return [
        {
          code: scope.code,
          user: scope.user,
          stamp,
          current: () =>
            !this.destroyed &&
            scope === this.$privateScope() &&
            this.$signedIn() &&
            this.fullAccountID() === scope.user &&
            this.$live()?.stampID === stamp,
        },
      ];
    },
    {
      equal: (a, b) =>
        a.length === b.length &&
        (!a.length || (a[0].current() && b[0].current())),
    },
  );
  private readonly $mineScope = signal<AudienceUserScope | undefined>(
    undefined,
  );
  protected readonly $callInVisible = signal(true);
  private readonly $turnHere = signal<
    | {
        scope: AudienceUserScope;
        questionID: string;
        promptID?: string;
      }
    | undefined
  >(undefined);
  private readonly $tabTurn = signal<
    | {
        scope: AudienceUserScope;
        key: string;
        remembered: boolean;
      }
    | undefined
  >(undefined);

  private async restoreTurn(scope: AudienceUserScope) {
    try {
      const data = JSON.stringify([scope.user, scope.code]);
      const digest = await crypto.subtle.digest(
        'SHA-256',
        new TextEncoder().encode(data),
      );
      if (this.destroyed || scope !== this.$privateScope() || !this.$signedIn())
        return;
      const key =
        'qnastage.turn.' +
        Array.from(new Uint8Array(digest), (b) =>
          b.toString(16).padStart(2, '0'),
        ).join('');
      const storage = this.document.defaultView?.sessionStorage;
      const legacy = 'qnastage.turn.' + data;
      const migrated = storage?.getItem(legacy) === '1';
      if (migrated) storage?.setItem(key, '1');
      storage?.removeItem(legacy);
      this.$tabTurn.set({
        scope,
        key,
        remembered: migrated || storage?.getItem(key) === '1',
      });
    } catch {
      // Participation is still remembered for this mounted page.
    }
  }

  protected rememberTurn(questionID: string, promptID?: string) {
    const scope = this.$privateScope();
    if (!scope.user || !this.$signedIn()) return;
    const previous = this.$turnHere();
    if (
      previous?.scope === scope &&
      previous.questionID === questionID &&
      (!promptID || previous.promptID === promptID)
    )
      return;
    this.$turnHere.set({ scope, questionID, promptID });
  }

  private readonly $confirmedCaller = signal<AudienceUserScope | undefined>(
    undefined,
  );

  protected restoreCaller(actor: { code: string; user: string }) {
    const scope = this.$privateScope();
    if (
      scope.code === actor.code &&
      scope.user === actor.user &&
      this.$signedIn()
    )
      this.$confirmedCaller.set(scope);
  }

  protected readonly $followUpScopes = computed(() => {
    const scope = this.$privateScope();
    if (!scope.user || !this.$signedIn() || !this.$callInVisible()) return [];
    const tab = this.$tabTurn();
    const remembered =
      this.$confirmedCaller() === scope ||
      this.$turnHere()?.scope === scope ||
      (tab?.scope === scope && tab.remembered);
    return remembered ? [scope] : [];
  });
  protected readonly $broadcastScope = computed<CallInScope>(() => {
    const scope = this.$privateScope();
    return {
      code: scope.code,
      current: () =>
        scope === this.$privateScope() &&
        !!scope.user &&
        this.$signedIn() &&
        this.$callInVisible() &&
        this.$live()?.header.code === scope.code,
    };
  });
  protected readonly $callInScope = computed<AudienceCallInScope>(() => {
    const scope = this.$broadcastScope();
    return {
      code: scope.code,
      withdrawn: (questionID) => this.$withdrawnHere().has(questionID),
      current: () =>
        scope.current() &&
        this.$state() === 'live' &&
        this.broadcast.canOffer(scope),
    };
  });
  private readonly $promptQuestionID = computed(
    () => this.callIn.$status()?.questionID,
  );
  protected readonly $promptScopes = computed<readonly CallerPromptScope[]>(
    () => {
      const scope = this.$callInScope();
      const broadcastScope = this.$broadcastScope();
      const questionID = this.$promptQuestionID();
      if (!questionID || !this.broadcast.canEnter(broadcastScope)) return [];
      const promptScope: CallerPromptScope = {
        code: scope.code,
        questionID,
        current: () =>
          scope.current() &&
          this.$promptScopes()[0] === promptScope &&
          !scope.withdrawn(questionID),
      };
      return [promptScope];
    },
  );

  protected readonly $text = signal('');
  protected readonly $name = signal('');
  protected readonly $sending = signal(false);
  protected readonly $sendError = signal<string | undefined>(undefined);
  protected readonly $sent = signal(false);
  /** The question being sent: kept, with its request ID, until the server confirms it (M5). */
  private submission?: Submission;
  /** The server's answer about this viewer's questions in this show (B1). */
  private readonly $mineHeld = signal<HeldMyQuestions | undefined>(undefined);
  private mineTimer?: ReturnType<typeof setTimeout>;
  private mineDueAt = 0;
  private mineAsking = false;
  /** A read was asked for while one was in flight: it follows at once (no 30 s lag after a hide). */
  private mineAgain = false;
  /** Own questions this page withdrew, labelled by what the author did (N3). */
  private readonly $withdrawnHere = signal<ReadonlySet<string>>(new Set());
  /** The own question whose withdrawal waits for "Yes, withdraw". */
  protected readonly $confirmWithdraw = signal<string | undefined>(undefined);
  protected readonly $withdrawing = signal<string | undefined>(undefined);
  protected readonly $withdrawError = signal<string | undefined>(undefined);
  /** Votes this visitor made: a vote cannot be taken back (decision 4). A session hint only. */
  protected readonly $voted = signal<ReadonlySet<string>>(new Set());
  protected readonly $voting = signal<string | undefined>(undefined);
  protected readonly $voteError = signal<string | undefined>(undefined);
  /** Ticks every 5 s for the counts' age. */
  protected readonly $now = signal(Date.now());
  private readonly ticker = setInterval(() => this.$now.set(Date.now()), 5_000);
  private destroyed = false;
  private readonly injector = inject(Injector);
  /** The hinted button still to be focused once it renders. */
  private readonly $focusPending = signal<'send' | undefined>(undefined);
  /** After a sign-in started by Send: the button to tap now (round 5). */
  protected readonly $signedInHint = signal<'send' | undefined>(undefined);
  /** The viewer seen last: signed in → signed out is an explicit sign-out. */
  private lastUserID?: string;

  protected readonly $view = this.board.$view;
  protected readonly $live = this.board.$live;
  protected readonly $state = computed(
    () => this.$view()?.state ?? this.$live()?.state,
  );
  protected readonly $submissions = computed(
    () => this.$view()?.submissions ?? this.$live()?.submissions,
  );
  protected readonly $ended = computed(() => {
    const s = this.$state();
    return s === 'ending' || s === 'ended' || s === 'cancelled';
  });
  // ---- Show states (owner, 06:47Z): planning → scheduled → live → ended; cancelled from scheduled.
  protected readonly $planning = computed(() => this.$state() === 'planning');
  protected readonly $scheduled = computed(() => this.$state() === 'scheduled');
  protected readonly $cancelled = computed(() => this.$state() === 'cancelled');
  /** Before the show: the pre-show block (date, countdown, agenda, people, subscribe). */
  protected readonly $before = computed(
    () => this.$planning() || this.$scheduled(),
  );
  /** Ask and vote: open in advance from Publish, never in planning or after a cancel. */
  protected readonly $canTakePart = computed(() => {
    const s = this.$state();
    return s === 'scheduled' || s === 'live';
  });
  protected readonly $preShow = computed(() => preShowOf(this.$live()));
  protected readonly $startMs = computed(() => {
    const at = this.$live()?.header.start;
    const ms = at ? Date.parse(at) : NaN;
    return Number.isNaN(ms) ? undefined : ms;
  });
  protected readonly $startText = computed(() => {
    const ms = this.$startMs();
    return ms === undefined ? undefined : startText(ms);
  });
  protected readonly timeZone = visitorTimeZone();
  /** Ticks every second for the countdown while the show is before its start. */
  protected readonly $clock = signal(Date.now());
  private readonly secondTicker = setInterval(() => {
    if (this.$before()) this.$clock.set(Date.now());
  }, 1_000);
  protected readonly $countdown = computed(() => {
    const ms = this.$startMs();
    const c = ms === undefined ? undefined : countdown(ms, this.$clock());
    return c && countdownText(c);
  });
  protected readonly $icsURL = computed(() => {
    const ms = this.$startMs();
    if (ms === undefined || !this.$scheduled()) return undefined;
    const h = this.$displayHandle();
    const s = this.$displaySlug();
    return icsDataURL(
      buildIcs(
        {
          code: this.$activeCode(),
          title: this.$title(),
          startMs: ms,
          description: this.$preShow().description,
          url: h && s ? publicShowUrl(h, s) : 'https://askstage.tv/shows/',
        },
        this.$clock(),
      ),
    );
  });
  protected readonly initials = initials;
  /** Whether a signed-out visitor may send (the per-show switch; default: sign-in required). */
  protected readonly $anonymousOK = computed(
    () => this.$preShow().anonymousQuestions,
  );

  protected readonly $title = computed(
    () => this.$live()?.header.title || 'AskStage show',
  );
  protected readonly $notFound = computed(
    () =>
      this.$askStatus() === 'missing' ||
      (this.board.$liveError() && !this.$live()),
  );

  private readonly sections = computed(() => audienceSections(this.$view()));
  protected readonly $onAir = computed(() => this.sections().onAir);
  protected readonly $upNext = computed(() => this.sections().upNext);
  protected readonly boostRows = computed(() => [
    ...this.$upNext(),
    ...this.$onAir(),
    ...this.$answered(),
  ]);
  protected readonly $answered = computed(() => this.sections().answered);
  protected readonly votable = votable;

  /** "Your questions", from the server only; text only while pending and fresh (B1). */
  protected readonly $mine = computed(() =>
    myQuestionRows(
      this.$mineHeld(),
      this.$view()?.removed ?? 0,
      this.$withdrawnHere(),
    ),
  );
  protected readonly $waitingCount = computed(() =>
    waitingCount(this.$mineHeld()),
  );
  private readonly $hasOpen = computed(() =>
    (this.$mineHeld()?.answer.questions ?? []).some(
      (q) =>
        q.status === 'pending' ||
        q.status === 'approved' ||
        q.status === 'presenting',
    ),
  );

  /** Seconds since the counts were read, or undefined before the first counts. */
  protected readonly $countsAge = computed(() => {
    const at = this.$view()?.countsAsOf;
    return at === undefined
      ? undefined
      : Math.max(0, Math.round((this.$now() - at) / 1000));
  });
  protected readonly $countsStale = computed(() => {
    const age = this.$countsAge();
    return (
      this.$state() === 'live' &&
      age !== undefined &&
      age * 1000 > COUNTS_STALE_MS
    );
  });

  protected readonly $textCount = computed(() => charCount(this.$text()));
  protected readonly $nameCount = computed(() => charCount(this.$name()));
  protected readonly $problems = computed(() =>
    questionProblems(this.$text(), this.$name()),
  );

  constructor() {
    effect(() => {
      const scope = this.$privateScope();
      if (scope.user && this.$signedIn()) void this.restoreTurn(scope);
    });
    effect(() => {
      const turn = this.$turnHere();
      const tab = this.$tabTurn();
      if (
        !tab ||
        !turn ||
        turn.scope !== tab.scope ||
        turn.scope !== this.$privateScope()
      )
        return;
      try {
        this.document.defaultView?.sessionStorage.setItem(tab.key, '1');
      } catch {
        // The current caller can still see follow-up during this visit.
      }
    });
    effect(() => {
      const scope = this.$callInScope();
      const questionID = this.callIn.acceptedTurnQuestion(scope);
      if (questionID) untracked(() => this.rememberTurn(questionID));
    });
    effect(() => {
      // Re-run when the page changes what it shows (the show answers, the
      // state moves): the Send button exists only for a live show.
      const next = this.$focusPending();
      this.$view();
      this.$live();
      this.$state();
      if (next) untracked(() => this.focusWhenShown(next));
    });
    effect(() => {
      const handle = this.handle();
      const slug = this.slug();
      if (!handle || !slug) {
        untracked(() => {
          this.$resolved.set(undefined);
          this.$askStatus.set('idle');
        });
        return;
      }
      untracked(() => void this.resolveAskShow(handle, slug));
    });
    effect(() => {
      // A public page: per-show title, description and Open Graph tags.
      const code = this.$activeCode();
      const handle = this.$displayHandle();
      const slug = this.$displaySlug();
      const key = handle && slug ? `${handle}/${slug}` : code;
      if (!key) return;
      this.edgeCode ??= key;
      if (key !== this.edgeCode) this.edgeHeld = false;
      const pub = this.$public();
      const own = code && pub?.code === code ? pub : undefined;
      const live = this.$live();
      const liveOwn = code && live?.header.code === code ? live : undefined;
      if (!own && !this.$notFound() && this.edgeHeld) return;
      const m = showMeta({
        code,
        handle: handle || own?.askHandle,
        slug: slug || own?.slug,
        title: liveOwn?.header.title ?? own?.title,
        description:
          (liveOwn
            ? this.$preShow().description || liveOwn.header.description
            : '') || own?.description,
        state: liveOwn ? this.$state() : own?.state,
        visibility: own?.visibility,
        notFound: this.$notFound(),
      });
      untracked(() => this.applyMeta(m));
    });
    effect(() => {
      const code = this.$activeCode();
      if (!code) {
        untracked(() => this.board.close());
        return;
      }
      untracked(() => {
        // Private state belongs to one show: nothing carries to the next (review B1 / m7).
        this.resetPrivate(true);
        if (this.$public()?.code !== code) this.readVisibility(code);
        this.board.open(code);
        if (this.$userID()) this.askMine(0);
      });
    });
    effect(() => {
      const scope = this.$broadcastScope();
      const active = scope.current();
      untracked(() => this.broadcast.open(active ? scope : undefined));
    });
    effect(() => {
      const scope = this.$callInScope();
      const active = this.callIn.consent && scope.current();
      untracked(() => this.callIn.open(active ? scope : undefined));
    });
    effect(() => {
      const user = this.$userID();
      untracked(() => {
        if (this.lastUserID && this.lastUserID !== user) {
          // A sign-out, or a switch to another account: nothing typed or
          // tapped by the previous viewer passes to the next one, nor is sent
          // after their sign-in (review #6 m3; #12 review 1).
          forgetViewerDrafts(this.drafts);
          this.$text.set('');
          this.$name.set('');
        }
        this.lastUserID = user;
        // …and to one viewer: another sign-in starts clean.
        this.resetPrivate(false);
        // The kept request ID survives that reset for the same viewer, also
        // signed out on a show with anonymous questions (round 2, M3).
        const kept = this.drafts.draft(this.$activeCode(), user);
        if (!user || kept?.uid === user) this.restoreSubmission(kept);
        if (user) {
          this.askMine(0);
          this.afterSignIn(user);
        }
      });
    });
    effect(() => {
      // The board moved (approve, hide, …): read "your questions" again soon,
      // but only while one of them can still change (no reads for viewers
      // with no open question; each read is a signed-in server request).
      const v = this.$view()?.observed;
      if (
        v !== undefined &&
        untracked(() => this.$userID() && this.$hasOpen())
      ) {
        untracked(() => this.askMine(MINE_AFTER_CHANGE_MS));
      }
    });
    effect(() => {
      const name = this.displayName();
      if (name && !untracked(() => this.$name()))
        this.$name.set([...name].slice(0, DISPLAY_NAME_MAX_CHARS).join(''));
    });
  }

  ngOnDestroy(): void {
    this.broadcast.close();
    this.callIn.close();
    this.destroyed = true;
    clearInterval(this.ticker);
    clearInterval(this.secondTicker);
    if (this.mineTimer) clearTimeout(this.mineTimer);
    this.board.close();
    // Leaving the show page: index.html's defaults come back, and nothing
    // of this show stays in <head> (#14 review).
    resetPageMeta(this.head());
  }

  private async resolveAskShow(handle: string, slug: string): Promise<void> {
    this.$askStatus.set('loading');
    const current = () =>
      !this.destroyed && this.handle() === handle && this.slug() === slug;
    if (!this.publicPages?.askShow) {
      if (current()) this.$askStatus.set('missing');
      return;
    }
    try {
      const res = await this.publicPages.askShow(handle, slug);
      if (!current()) return;
      if (res.status !== 'found' || !res.show?.code) {
        this.$resolved.set(undefined);
        this.$askStatus.set(
          res.status === 'no_live_show' || res.status === 'no_upcoming_show'
            ? res.status
            : 'missing',
        );
        return;
      }
      const canonicalSlug = res.show.slug || slug;
      this.$public.set({
        code: res.show.code,
        visibility: res.show.visibility ?? 'unlisted',
        title: res.show.title,
        description: res.show.description,
        state: res.show.state,
      });
      this.$resolved.set({
        handle: res.show.askHandle || handle,
        slug: canonicalSlug,
        code: res.show.code,
      });
      this.$askStatus.set('found');
      if (DYNAMIC_SHOW_TARGETS.has(slug) && res.show.slug) {
        void this.router.navigate(
          ['/ask', res.show.askHandle || handle, res.show.slug],
          { replaceUrl: true },
        );
      }
    } catch {
      if (current()) {
        this.$resolved.set(undefined);
        this.$askStatus.set('missing');
      }
    }
  }

  /**
   * The show's visibility (public_page/{code}): only a public show's page is
   * indexable. Unknown until read, and on any failure: the page stays noindex.
   */
  private readVisibility(code: string): void {
    const read = this.source.showPage?.(code);
    // No read, or a failed one: unlisted, so the page stays noindex.
    const done = (
      answer: Omit<NonNullable<ReturnType<typeof this.$public>>, 'code'>,
    ) => {
      if (!this.destroyed && this.$activeCode() === code)
        this.$public.set({ code, ...answer });
    };
    if (!read) {
      done({ visibility: 'unlisted' });
      return;
    }
    read
      .then((a) =>
        done({
          slug: a.show.slug,
          askHandle: a.show.askHandle,
          visibility: a.show.visibility ?? 'unlisted',
          title: a.show.title,
          description: a.show.description,
          state: a.show.state,
        }),
      )
      .catch(() => done({ visibility: 'unlisted' }));
  }

  private head(): HeadServices {
    return {
      title: this.titleService,
      meta: this.meta,
      document: this.document,
    };
  }

  private applyMeta(m: ReturnType<typeof showMeta>): void {
    applyPageMeta(this.head(), m);
  }

  private resetPrivate(newShow: boolean): void {
    if (this.mineTimer) clearTimeout(this.mineTimer);
    this.mineTimer = undefined;
    this.mineAgain = false;
    this.$mineHeld.set(undefined);
    this.$mineScope.set(undefined);
    this.$withdrawnHere.set(new Set());
    this.$confirmWithdraw.set(undefined);
    this.$withdrawError.set(undefined);
    this.$voted.set(new Set());
    this.$voteError.set(undefined);
    this.$sendError.set(undefined);
    this.$sent.set(false);
    this.submission = undefined;
    this.$signedInHint.set(undefined);
    this.$focusPending.set(undefined);
    if (newShow) {
      // A draft kept for this show in this tab comes back (sign-in round trip,
      // or a reload after an unknown outcome).
      const d = this.drafts.draft(this.$activeCode(), this.$userID());
      this.$text.set(d?.text ?? '');
      if (d?.name) this.$name.set(d.name);
      this.restoreSubmission(d);
    }
  }

  /**
   * A kept draft with a request ID is the same question sent before: the
   * next Send reuses that ID, so an unknown outcome followed by a reload never
   * posts twice (#12 review 5).
   */
  private restoreSubmission(d: QuestionDraft | undefined): void {
    if (d?.requestID)
      this.submission = {
        requestID: d.requestID,
        text: d.text.trim(),
        displayName: d.name.trim(),
      };
  }

  /** The answer still belongs to this page's show and viewer. */
  private sameViewer(code: string, user: string | undefined): boolean {
    return !this.destroyed && code === this.$activeCode() && user === this.$userID();
  }

  /**
   * After any sign-in (round 5: nothing runs by itself). The draft typed
   * signed out comes back in the question box as this viewer's own; if Send
   * was pressed before the sign-in, focus goes to Send and a short line says
   * one tap posts it. Nothing is sent without a tap made signed in.
   */
  private afterSignIn(user: string): void {
    const code = this.$activeCode();
    if (!code) return;
    const d = this.drafts.draft(code, user);
    if (d) {
      this.$text.set(d.text);
      // An empty kept name never overwrites the signed-in name (#12 review 5).
      if (d.name) this.$name.set(d.name);
      if (d.uid === undefined) {
        // Typed signed out: from now on it is this viewer's (round 3, item 2).
        // Nothing was sent, so it is a new question: no request ID carries over.
        this.drafts.saveDraft(code, { text: d.text, name: d.name, uid: user });
        this.submission = undefined;
        if (d.pressedSend) this.showSignedInHint('send');
      } else this.restoreSubmission(d);
    }
  }

  private showSignedInHint(next: 'send'): void {
    this.$signedInHint.set(next);
    // Focus follows to the button the hint names once it is on the page
    // (the focus effect in the constructor; #12 round 5 minor).
    this.$focusPending.set(next);
  }

  /** Focuses the hinted button after the render that shows it; retried on every later change until it exists. */
  private focusWhenShown(next: 'send'): void {
    afterNextRender(
      () => {
        if (this.destroyed || this.$focusPending() !== next) return;
        const sel = '#ask .send-button';
        const el = globalThis.document?.querySelector(
          sel,
        ) as HTMLElement | null;
        if (!el) return;
        this.$focusPending.set(undefined);
        el.focus();
      },
      { injector: this.injector },
    );
  }

  /** Reads "your questions" after `delay` ms, unless a read is already due sooner. */
  private askMine(delay: number): void {
    if (this.destroyed || !this.$userID()) return;
    const due = Date.now() + delay;
    if (this.mineTimer && this.mineDueAt <= due) return;
    if (this.mineTimer) clearTimeout(this.mineTimer);
    this.mineDueAt = due;
    this.mineTimer = setTimeout(() => {
      this.mineTimer = undefined;
      void this.readMine();
    }, delay);
  }

  private async readMine(): Promise<void> {
    if (this.mineAsking) {
      this.mineAgain = true;
      return;
    }
    const scope = this.$privateScope();
    const { code } = scope;
    const askedAtRemoved = this.$view()?.removed ?? 0;
    this.mineAsking = true;
    try {
      const answer = await this.source.myQuestions(code);
      // A late answer for another show or viewer is dropped.
      if (!this.destroyed && scope === this.$privateScope()) {
        this.$mineHeld.set({ answer, askedAtRemoved });
        this.$mineScope.set(scope);
      }
    } catch {
      // Keeps the previous answer; the next board change or the 30 s read tries again.
    } finally {
      this.mineAsking = false;
    }
    if (this.mineAgain) {
      this.mineAgain = false;
      this.askMine(0);
    } else if (this.$waitingCount()) this.askMine(MINE_WHILE_WAITING_MS);
  }

  protected scrollToAsk(): void {
    const ask = globalThis.document?.getElementById('ask');
    ask?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    // Keyboard and screen-reader focus follows to the question field (#12 review 8).
    const field = ask?.querySelector('ion-textarea') as
      (HTMLElement & { setFocus?: () => Promise<void> }) | null | undefined;
    void field?.setFocus?.();
  }

  ionViewWillEnter(): void {
    this.$callInVisible.set(true);
  }

  ionViewWillLeave(): void {
    this.selectedClip.set(undefined);
    this.$callInVisible.set(false);
    this.callIn.close();
    this.broadcast.close();
    // Ionic can detach this view before the leave event.
    this.changeDetector.detectChanges();
  }

  protected canOffer(questionID: string): boolean {
    return (
      !this.broadcast.$busy() &&
      this.approvedForOffer(questionID) &&
      this.callIn.canOffer(questionID)
    );
  }

  protected toggleOffer(questionID: string): void {
    if (!this.canOffer(questionID)) return;
    if (this.callIn.$confirming() === questionID) this.callIn.cancel();
    else this.callIn.ask(questionID);
  }

  private approvedForOffer(questionID: string): boolean {
    const held = this.$mineHeld();
    return (
      this.$mineScope() === this.$privateScope() &&
      held !== undefined &&
      held.askedAtRemoved >= (this.$view()?.removed ?? 0) &&
      this.$mine().some(
        (q) => q.id === questionID && q.status === 'approved' && q.withdrawable,
      )
    );
  }

  protected broadcastCheckBlocked(): boolean {
    return (
      this.broadcast.$busy() ||
      (this.$callInScope().current() &&
        (this.callIn.$busy() ||
          (!!this.callIn.$retry() && !this.callIn.$unsupported())))
    );
  }

  protected checkBroadcastConsent(scope: CallInScope): void {
    if (!this.broadcastCheckBlocked()) void this.broadcast.check(scope);
  }

  protected async checkOfferStatus(): Promise<void> {
    const scope = this.$broadcastScope();
    if (await this.callIn.check()) await this.broadcast.confirmOffer(scope);
  }

  protected async submitOffer(questionID: string): Promise<void> {
    if (!this.canOffer(questionID)) return;
    const scope = this.$broadcastScope();
    if (
      await this.callIn.submit(questionID, () =>
        this.approvedForOffer(questionID),
      )
    ) {
      await this.broadcast.confirmOffer(scope);
    }
  }

  private unresolvedOffer(scope: CallInScope): boolean {
    return (
      this.$broadcastScope() === scope &&
      this.callIn.hasUnresolvedOffer(this.$callInScope())
    );
  }

  protected canWithdrawBroadcast(scope: CallInScope): boolean {
    return this.broadcast.canWithdraw(scope, this.unresolvedOffer(scope));
  }

  protected withdrawBroadcast(scope: CallInScope): void {
    void this.broadcast.withdraw(scope, this.unresolvedOffer(scope), () => {
      this.callIn.close();
      this.changeDetector.detectChanges();
    });
  }

  protected signIn(): void {
    this.router
      .navigateByUrl(loginRedirectPath(this.router.url))
      .catch(console.error);
  }

  protected onText(ev: Event): void {
    this.$text.set(String((ev as CustomEvent).detail?.value ?? ''));
    this.$sendError.set(undefined);
    this.$sent.set(false);
    this.keepDraft();
  }

  protected onName(ev: Event): void {
    this.$name.set(String((ev as CustomEvent).detail?.value ?? ''));
    this.keepDraft();
  }

  /** The draft as typed, kept in memory and this tab; a changed text drops a pending request ID. */
  private keepDraft(requestID?: string, pressedSend = false): boolean {
    const uid = this.$userID();
    const prev = this.drafts.draft(this.$activeCode(), uid);
    const text = this.$text();
    const name = this.$name();
    const kept =
      requestID ??
      (prev?.text === text && prev?.name === name ? prev.requestID : undefined);
    return this.drafts.saveDraft(this.$activeCode(), {
      text,
      name,
      ...(kept ? { requestID: kept } : {}),
      ...(uid ? { uid } : {}),
      ...(pressedSend ? { pressedSend: true } : {}),
    });
  }

  protected async send(): Promise<void> {
    if (this.$sending() || this.$problems().length) return;
    // The same question keeps its request ID on every retry (M5), and across
    // the sign-in (N1).
    const sub = submissionFor(
      this.submission,
      this.$text().trim(),
      this.$name().trim(),
    );
    this.submission = sub;
    const code = this.$activeCode();
    if (!this.$userID() && !this.$anonymousOK()) {
      // Sign-in at submit (owner, 06:09Z; signup-at-submit): the draft is
      // kept in the tab (the sign-in may reload the page) and comes back in
      // the question box after the sign-in; one tap on Send posts it. Nothing
      // is sent by itself (round 5).
      if (!this.keepDraft(undefined, true)) {
        // This browser keeps nothing for the tab (private mode, blocked
        // storage): say so, and do not leave the page (review #6 m4).
        this.$sendError.set(DRAFT_NOT_KEPT_TEXT);
        return;
      }
      this.submission = undefined;
      this.signIn();
      return;
    }
    this.$signedInHint.set(undefined);
    this.$sending.set(true);
    this.$sendError.set(undefined);
    this.$sent.set(false);
    // The request ID stays in the tab draft until the server confirms it (M3).
    this.keepDraft(sub.requestID);
    const user = this.$userID();
    try {
      for (let attempt = 0; ; attempt++) {
        try {
          await this.source.submitQuestion({
            code,
            requestID: sub.requestID,
            text: sub.text,
            displayName: sub.displayName,
          });
          break;
        } catch (err) {
          if (
            attempt >= TRY_AGAIN_REPEATS ||
            !isTryAgain(err) ||
            this.destroyed
          )
            throw err;
          await new Promise((r) => setTimeout(r, tryAgainDelayMs(err)));
          // The viewer or show changed during the wait: no repeat for them (round 2, B1).
          if (!this.sameViewer(code, user)) return;
        }
      }
      if (!this.sameViewer(code, user)) return;
      this.submission = undefined;
      this.drafts.saveDraft(code, undefined);
      this.$text.set('');
      this.$sent.set(true);
      this.askMine(0);
    } catch (err) {
      if (!this.sameViewer(code, user)) return;
      this.$sendError.set(
        errorText(
          err,
          'We could not confirm that your question arrived. Send it again: it will not be posted twice.',
        ),
      );
    } finally {
      this.$sending.set(false);
    }
  }

  protected async vote(row: BoardRow): Promise<void> {
    if (!this.$signedIn()) {
      this.signIn();
      return;
    }
    if (this.$voted().has(row.id) || this.$voting()) return;
    this.$voting.set(row.id);
    this.$voteError.set(undefined);
    const code = this.$activeCode();
    const user = this.$userID();
    try {
      for (let attempt = 0; ; attempt++) {
        try {
          await this.source.vote({ code, questionID: row.id });
          break;
        } catch (err) {
          if (
            attempt >= TRY_AGAIN_REPEATS ||
            !isTryAgain(err) ||
            this.destroyed
          )
            throw err;
          await new Promise((r) => setTimeout(r, tryAgainDelayMs(err)));
          // The viewer or show changed during the wait: no repeat for them (round 2, B1).
          if (!this.sameViewer(code, user)) return;
        }
      }
      if (this.sameViewer(code, user))
        this.$voted.update((s) => new Set([...s, row.id]));
    } catch (err) {
      if (this.sameViewer(code, user))
        this.$voteError.set(
          errorText(
            err,
            'We could not confirm your vote. Try again: it counts once.',
          ),
        );
    } finally {
      this.$voting.set(undefined);
    }
  }

  /** First step of a withdrawal: the row asks "Withdraw this question?". */
  protected askWithdraw(id: string): void {
    this.$withdrawError.set(undefined);
    this.$confirmWithdraw.set(id);
  }

  protected cancelWithdraw(): void {
    this.$confirmWithdraw.set(undefined);
  }

  /** The author withdraws their own question (T4c, withdraw_question; N3). */
  protected async withdraw(q: MyQuestionRow): Promise<void> {
    if (this.$withdrawing() || !q.withdrawable) return;
    this.$withdrawing.set(q.id);
    this.$withdrawError.set(undefined);
    const scope = this.$privateScope();
    const { code } = scope;
    const current = () => !this.destroyed && scope === this.$privateScope();
    try {
      let status: MyQuestionStatus = q.status;
      for (let attempt = 0; ; attempt++) {
        try {
          ({ status } = await this.source.withdrawQuestion({
            code,
            questionID: q.id,
          }));
          break;
        } catch (err) {
          if (
            attempt >= TRY_AGAIN_REPEATS ||
            !isTryAgain(err) ||
            this.destroyed
          )
            throw err;
          await new Promise((r) => setTimeout(r, tryAgainDelayMs(err)));
          // The viewer or show changed during the wait: no repeat for them (round 2, B1).
          if (!current()) return;
        }
      }
      if (!current()) return;
      this.$withdrawnHere.update((s) => new Set([...s, q.id]));
      this.callIn.confirmedWithdrawal(q.id);
      this.$mineHeld.update((h) => afterWithdraw(h, q.id, status));
      this.$confirmWithdraw.set(undefined);
      this.askMine(0);
    } catch (err) {
      // The viewer changed meanwhile: not shown to the next one (round 3, item 1).
      if (current())
        this.$withdrawError.set(
          errorText(
            err,
            'We could not confirm the withdrawal. Try again: it is done once.',
          ),
        );
    } finally {
      this.$withdrawing.set(undefined);
    }
  }

  protected votesOf(row: BoardRow): number {
    // Counts come from the cached `live` answer (about 15 s behind); the
    // visitor's own vote shows as the pressed button meanwhile.
    return row.votes ?? 0;
  }
}
