// The audience's show page at askstage.tv/{code}: the public question list
// (on air, up next by votes, answered), voting, and asking a typed question.
// Flow map:
//   stream shows askstage.tv/{code} ──▶ this page
//   home page ("Join a show", code form) ──Open the show──▶ this page
//   this page ──Vote while signed out──▶ /login#/{code} ──▶ back here
//   this page ──Send question while signed out──▶ draft kept in the tab
//     (sessionStorage) ──▶ /login#/{code} ──▶ back here: the same submit
//     continues with the same request ID (owner, 2026-11-15; review N1)
//   this page ──Send question──▶ stays; "Your questions" shows the server's status
//   this page ──Withdraw (own question)──▶ stays; the row reads "Withdrawn"
//   this page (unknown code or no connection) ──Enter another code──▶ home page

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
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
import { IonAvatar } from '@ionic/angular/ion-avatar';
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
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonText } from '@ionic/angular/ion-text';
import { IonTextarea } from '@ionic/angular/ion-textarea';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { loginRedirectPath } from '@sneat/auth-core';
import { AskstageSiteFooterComponent } from '../brand/askstage-site-footer.component';
import { AskstageWordmarkComponent } from '../brand/askstage-wordmark.component';
import {
  SHOW_META_IMAGE,
  SITE_META_DEFAULTS,
  showMeta,
} from '../brand/show-meta';
import {
  DISPLAY_NAME_MAX_CHARS,
  QUESTION_TEXT_MAX_CHARS,
  VIDEO_QUESTION_MAX_SECONDS,
  WAITING_QUESTIONS_PER_PERSON,
} from '../board/board-answers';
import type { BoardRow } from '../board/board-sync';
import { errorText, isTryAgain, tryAgainDelayMs } from '../api-errors';
import { AudienceBoardService } from './audience-board.service';
import { audienceSections, votable } from './audience-sections';
import {
  ASKSTAGE_AUDIENCE_SOURCE,
  ASKSTAGE_AUDIENCE_VIEWER,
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
  publicSubscriberCount,
  type QuestionDraft,
  startText,
  visitorTimeZone,
} from '../preshow/preshow';
import {
  ASKSTAGE_PRESHOW_SOURCE,
  ASKSTAGE_TAB_DRAFTS,
  preShowOf,
} from '../preshow/preshow-source';
import {
  clearPendingSubmit,
  loadPendingSubmit,
  clearSignInFor,
  noteSignInFor,
  savePendingSubmit,
  type SignInAction,
} from './pending-submit';
import { AskstageSignInWatch, forgetViewerDrafts } from './viewer-drafts';
import {
  charCount,
  newRequestID,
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
export const SUBSCRIBE_NOT_KEPT_TEXT =
  'This browser cannot keep your Subscribe tap while you sign in. Sign in with the button at the top, then tap Subscribe.';
export const DRAFT_NOT_KEPT_TEXT =
  'This browser cannot keep your question while you sign in. Copy it, sign in with the button at the top, then paste it and send.';
/** The counts' age is shown; past 30 s during the show the page says it is behind (Appendix P). */
const COUNTS_STALE_MS = 30_000;

@Component({
  selector: 'askstage-audience-page',
  templateUrl: './audience-page.component.html',
  styleUrl: './audience-page.component.scss',
  providers: [AudienceBoardService],
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    NgTemplateOutlet,
    RouterLink,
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
    IonBadge,
    IonIcon,
    IonText,
    IonInput,
    IonTextarea,
    IonSkeletonText,
    IonSpinner,
    AskstageWordmarkComponent,
    AskstageSiteFooterComponent,
  ],
})
export class AudiencePageComponent implements OnDestroy {
  /** The show code, from the route (askstage.tv/{code}). */
  readonly code = input.required<string>();

  protected readonly board = inject(AudienceBoardService);
  private readonly source = inject(ASKSTAGE_AUDIENCE_SOURCE);
  private readonly router = inject(Router);
  private readonly viewer = inject(ASKSTAGE_AUDIENCE_VIEWER);
  private readonly preShowSource = inject(ASKSTAGE_PRESHOW_SOURCE);
  /** The draft and a Subscribe tap survive the sign-in round trip (memory + this tab). */
  private readonly signInWatch = inject(AskstageSignInWatch);
  private readonly drafts = inject(ASKSTAGE_TAB_DRAFTS);
  private readonly titleService = inject(Title);
  private readonly meta = inject(Meta);
  private readonly document = inject(DOCUMENT);

  protected readonly maxText = QUESTION_TEXT_MAX_CHARS;
  protected readonly maxName = DISPLAY_NAME_MAX_CHARS;
  protected readonly maxWaiting = WAITING_QUESTIONS_PER_PERSON;
  protected readonly videoSeconds = VIDEO_QUESTION_MAX_SECONDS;
  protected readonly skeletonRows = [1, 2, 3];

  protected readonly $signedIn = toSignal(this.viewer.signedIn, {
    initialValue: false,
  });
  private readonly $userID = toSignal(this.viewer.userID);
  private readonly displayName = toSignal(this.viewer.displayName);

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
    return icsDataURL(
      buildIcs(
        {
          code: this.code(),
          title: this.$title(),
          startMs: ms,
          description: this.$preShow().description,
          url: `https://askstage.tv/${this.code()}`,
        },
        this.$clock(),
      ),
    );
  });
  protected readonly $subscriberCount = computed(() =>
    publicSubscriberCount(
      this.$preShow().subscribers,
      this.$preShow().hideSubscriberCount,
    ),
  );
  protected readonly initials = initials;
  /** Whether a signed-out visitor may send (the per-show switch; default: sign-in required). */
  protected readonly $anonymousOK = computed(
    () => this.$preShow().anonymousQuestions,
  );
  protected readonly $subscribed = signal<boolean | undefined>(undefined);
  protected readonly $subscribing = signal(false);
  protected readonly $subscribeError = signal<string | undefined>(undefined);

  protected readonly $title = computed(
    () => this.$live()?.header.title || 'AskStage show',
  );
  protected readonly $notFound = computed(
    () => this.board.$liveError() && !this.$live(),
  );

  private readonly sections = computed(() => audienceSections(this.$view()));
  protected readonly $onAir = computed(() => this.sections().onAir);
  protected readonly $upNext = computed(() => this.sections().upNext);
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
      // A public page: per-show title, description and Open Graph tags.
      const m = showMeta({
        code: this.code(),
        title: this.$live()?.header.title,
        description: this.$preShow().description,
        state: this.$state(),
        notFound: this.$notFound(),
      });
      untracked(() => this.applyMeta(m));
    });
    effect(() => {
      const code = this.code();
      untracked(() => {
        // Private state belongs to one show: nothing carries to the next (review B1 / m7).
        this.resetPrivate(true);
        this.board.open(code);
      });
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
        // signed out on a show with anonymous questions (round 2, M3). A
        // draft typed signed out is decided by continueAfterSignIn below.
        const kept = this.drafts.draft(this.code(), user);
        if (!user || kept?.uid === user) this.restoreSubmission(kept);
        // Which action, if any, started this sign-in here (round 3, item 4).
        // Taken app-wide at the moment of the sign-in (round 4, item 2).
        const started = user ? this.signInWatch.claim(this.code()) : undefined;
        if (user) {
          this.askMine(0);
          this.continueAfterSignIn(user, started);
        }
        // A question typed before the sign-in continues now (N1), only if
        // its own Submit started the sign-in.
        this.resumePending(started);
      });
    });
    effect(() => {
      // The subscription is read once the show is known to be scheduled.
      if (this.$scheduled() && this.$userID())
        untracked(() => void this.readSubscription());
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
    this.destroyed = true;
    clearInterval(this.ticker);
    clearInterval(this.secondTicker);
    if (this.mineTimer) clearTimeout(this.mineTimer);
    this.board.close();
    // Leaving the show page: index.html's defaults come back, and nothing
    // of this show stays in <head> (#14 review).
    this.titleService.setTitle(SITE_META_DEFAULTS.title);
    const d = SITE_META_DEFAULTS.description;
    this.meta.updateTag(
      { name: 'description', content: d },
      'name="description"',
    );
    this.meta.updateTag(
      { property: 'og:title', content: SITE_META_DEFAULTS.title },
      'property="og:title"',
    );
    this.meta.updateTag(
      { property: 'og:description', content: d },
      'property="og:description"',
    );
    this.meta.removeTag('property="og:url"');
    this.meta.removeTag('name="robots"');
    this.document.head.querySelector('link[rel="canonical"]')?.remove();
  }

  private applyMeta(m: ReturnType<typeof showMeta>): void {
    this.titleService.setTitle(m.title);
    const tags: readonly (readonly ['name' | 'property', string, string])[] = [
      ['name', 'description', m.description],
      ['property', 'og:title', m.title],
      ['property', 'og:description', m.description],
      ['property', 'og:url', m.url],
      ['property', 'og:type', 'website'],
      ['property', 'og:image', SHOW_META_IMAGE],
      ['name', 'twitter:card', 'summary_large_image'],
    ];
    for (const [attr, key, content] of tags)
      this.meta.updateTag({ [attr]: key, content }, `${attr}="${key}"`);
    if (m.noindex) this.meta.updateTag({ name: 'robots', content: 'noindex' });
    else this.meta.removeTag('name="robots"');
    let link = this.document.head.querySelector<HTMLLinkElement>(
      'link[rel="canonical"]',
    );
    if (!m.canonical) {
      link?.remove();
      return;
    }
    if (!link) {
      link = this.document.createElement('link');
      link.rel = 'canonical';
      this.document.head.appendChild(link);
    }
    link.href = m.url;
  }

  private resetPrivate(newShow: boolean): void {
    if (this.mineTimer) clearTimeout(this.mineTimer);
    this.mineTimer = undefined;
    this.mineAgain = false;
    this.$mineHeld.set(undefined);
    this.$withdrawnHere.set(new Set());
    this.$confirmWithdraw.set(undefined);
    this.$withdrawError.set(undefined);
    this.$voted.set(new Set());
    this.$voteError.set(undefined);
    this.$sendError.set(undefined);
    this.$sent.set(false);
    this.submission = undefined;
    this.$subscribed.set(undefined);
    this.$subscribeError.set(undefined);
    if (newShow) {
      // A draft kept for this show in this tab comes back (sign-in round trip,
      // or a reload after an unknown outcome).
      const d = this.drafts.draft(this.code(), this.$userID());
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
    return !this.destroyed && code === this.code() && user === this.$userID();
  }

  /**
   * After the sign-in round trip: the typed draft comes back and a Subscribe
   * tap completes (owner, 06:09Z, 06:10Z). A Submit pressed while signed out
   * continues in resumePending(), with the SAME request ID (review N1).
   * `started`: the action that started this sign-in in this tab, recently
   * (round 3, item 4); without it nothing runs by itself.
   */
  private continueAfterSignIn(
    user: string,
    started: SignInAction | undefined,
  ): void {
    const code = this.code();
    const d = this.drafts.draft(code, user);
    if (d) {
      this.$text.set(d.text);
      // An empty kept name never overwrites the signed-in name (#12 review 5).
      if (d.name) this.$name.set(d.name);
      if (d.uid === undefined) {
        // Typed signed out: from now on it is this viewer's (round 3, item 2).
        // Its request ID carries over only for the Submit that started the
        // sign-in; otherwise it is a plain draft, sent as a new question.
        const requestID = started === 'submit' ? d.requestID : undefined;
        this.drafts.saveDraft(code, {
          text: d.text,
          name: d.name,
          uid: user,
          ...(requestID ? { requestID } : {}),
        });
        this.submission = undefined;
        if (requestID) this.restoreSubmission({ ...d, requestID });
      } else this.restoreSubmission(d);
    }
    const intent = this.drafts.subscribeIntent(code);
    if (intent) {
      if (started === 'subscribe')
        void this.setSubscribed(true, intent.requestID);
      // A tap from another visit or person is not done for this viewer.
      else this.drafts.saveSubscribeIntent(code, undefined);
    }
  }

  private async readSubscription(): Promise<void> {
    const code = this.code();
    const user = this.$userID();
    try {
      const a = await this.preShowSource.subscription(code);
      if (this.sameViewer(code, user) && this.$subscribed() === undefined)
        this.$subscribed.set(a.subscribed);
    } catch {
      // The button stays; a tap tries again.
    }
  }

  protected subscribeTap(): void {
    if (!this.$signedIn()) {
      // Signed out: sign in, then come back subscribed. If the tab cannot
      // keep the tap, say so and stay (#12 review 3).
      const kept =
        this.drafts.saveSubscribeIntent(this.code(), {
          requestID: newRequestID(),
        }) && noteSignInFor(this.code(), 'subscribe');
      if (!kept) {
        this.drafts.saveSubscribeIntent(this.code(), undefined);
        clearSignInFor();
        this.$subscribeError.set(SUBSCRIBE_NOT_KEPT_TEXT);
        return;
      }
      this.signIn('subscribe');
      return;
    }
    void this.setSubscribed(!this.$subscribed(), newRequestID());
  }

  private async setSubscribed(on: boolean, requestID: string): Promise<void> {
    if (this.$subscribing()) return;
    const code = this.code();
    const user = this.$userID();
    this.$subscribing.set(true);
    this.$subscribeError.set(undefined);
    try {
      const a = on
        ? await this.preShowSource.subscribe(code, requestID)
        : await this.preShowSource.unsubscribe(code, requestID);
      if (!this.sameViewer(code, user)) return;
      this.$subscribed.set(a.subscribed);
      this.drafts.saveSubscribeIntent(code, undefined);
    } catch (err) {
      // A failed tap is not kept to be tried again later (round 3, item 3).
      this.drafts.saveSubscribeIntent(code, undefined);
      if (this.sameViewer(code, user))
        this.$subscribeError.set(
          errorText(
            err,
            on
              ? 'We could not confirm the subscription. Try again.'
              : 'We could not confirm that. Try again.',
          ),
        );
    } finally {
      this.$subscribing.set(false);
    }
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
    const code = this.code();
    const user = this.$userID();
    const askedAtRemoved = this.$view()?.removed ?? 0;
    this.mineAsking = true;
    try {
      const answer = await this.source.myQuestions(code);
      // A late answer for another show or viewer is dropped.
      if (this.destroyed || code !== this.code() || user !== this.$userID())
        return;
      this.$mineHeld.set({ answer, askedAtRemoved });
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

  /**
   * The draft kept for this show before a sign-in (N1): back in the composer,
   * with its request ID. Signed in, the same submit continues at once.
   */
  private resumePending(started: SignInAction | undefined): void {
    const p = loadPendingSubmit(this.code());
    if (!p) return;
    this.$text.set(p.text);
    this.$name.set(p.displayName);
    const user = this.$userID();
    if (user && started !== 'submit') {
      // Signed in, but not by this question's own Submit (another visit or
      // person, or too long ago): it stays a visible draft for this viewer to
      // send, as a new question. Nothing is sent by itself (round 3, item 4).
      clearPendingSubmit();
      this.submission = undefined;
      return;
    }
    this.submission = {
      requestID: p.requestID,
      text: p.text,
      displayName: p.displayName,
    };
    if (user) void this.send();
  }

  protected scrollToAsk(): void {
    const ask = globalThis.document?.getElementById('ask');
    ask?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    // Keyboard and screen-reader focus follows to the question field (#12 review 8).
    const field = ask?.querySelector('ion-textarea') as
      (HTMLElement & { setFocus?: () => Promise<void> }) | null | undefined;
    void field?.setFocus?.();
  }

  /**
   * Opens the sign-in. Only Submit and Subscribe pass `from` (after noting
   * themselves); any other sign-in (the header button, Vote) clears a note
   * left earlier, so nothing kept runs after it (round 4, item 1).
   */
  protected signIn(from?: SignInAction): void {
    if (!from) clearSignInFor();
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
  private keepDraft(requestID?: string): void {
    const uid = this.$userID();
    if (!requestID && !uid) {
      // Edited signed out: a kept Submit no longer matches what is typed, so
      // it is dropped with its note; the text stays a draft (round 4, item 3).
      const p = loadPendingSubmit(this.code());
      if (
        p &&
        (p.text !== this.$text().trim() ||
          p.displayName !== this.$name().trim())
      ) {
        clearPendingSubmit();
        clearSignInFor();
      }
    }
    const prev = this.drafts.draft(this.code(), uid);
    const text = this.$text();
    const name = this.$name();
    const kept =
      requestID ??
      (prev?.text === text && prev?.name === name ? prev.requestID : undefined);
    this.drafts.saveDraft(this.code(), {
      text,
      name,
      ...(kept ? { requestID: kept } : {}),
      ...(uid ? { uid } : {}),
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
    const code = this.code();
    if (!this.$userID() && !this.$anonymousOK()) {
      // Sign-in at submit (owner, 06:09Z; review N1): the draft and its
      // request ID wait in the tab (the sign-in may reload the page), and the
      // same submit continues on return.
      this.keepDraft(sub.requestID);
      if (
        !savePendingSubmit({ code, ...sub }) ||
        !noteSignInFor(code, 'submit')
      ) {
        // This browser keeps nothing for the tab (private mode, blocked
        // storage): say so, and do not leave the page (review #6 m4). Nothing
        // half-kept stays behind (round 4, item 4).
        clearPendingSubmit();
        clearSignInFor();
        this.$sendError.set(DRAFT_NOT_KEPT_TEXT);
        return;
      }
      this.signIn('submit');
      return;
    }
    this.$sending.set(true);
    this.$sendError.set(undefined);
    this.$sent.set(false);
    // Any attempt takes over the kept submit; it stays in memory, and its
    // request ID stays in the tab draft until the server confirms it.
    clearPendingSubmit();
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
    const code = this.code();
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
    const code = this.code();
    const user = this.$userID();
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
          if (!this.sameViewer(code, user)) return;
        }
      }
      if (code !== this.code() || user !== this.$userID()) return;
      this.$withdrawnHere.update((s) => new Set([...s, q.id]));
      this.$mineHeld.update((h) => afterWithdraw(h, q.id, status));
      this.$confirmWithdraw.set(undefined);
      this.askMine(0);
    } catch (err) {
      // The viewer changed meanwhile: not shown to the next one (round 3, item 1).
      if (this.sameViewer(code, user))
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
