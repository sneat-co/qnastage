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
import { NgTemplateOutlet } from '@angular/common';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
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
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { loginRedirectPath } from '@sneat/auth-core';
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
  clearPendingSubmit,
  loadPendingSubmit,
  savePendingSubmit,
} from './pending-submit';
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
    IonTitle,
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
    IonBadge,
    IonIcon,
    IonText,
    IonInput,
    IonTextarea,
    IonSkeletonText,
    IonSpinner,
  ],
})
export class AudiencePageComponent implements OnDestroy {
  /** The show code, from the route (askstage.tv/{code}). */
  readonly code = input.required<string>();

  protected readonly board = inject(AudienceBoardService);
  private readonly source = inject(ASKSTAGE_AUDIENCE_SOURCE);
  private readonly router = inject(Router);
  private readonly viewer = inject(ASKSTAGE_AUDIENCE_VIEWER);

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
        // …and to one viewer: another sign-in starts clean.
        this.resetPrivate(false);
        if (user) this.askMine(0);
        // A question typed before the sign-in continues now (N1).
        this.resumePending();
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
    this.destroyed = true;
    clearInterval(this.ticker);
    if (this.mineTimer) clearTimeout(this.mineTimer);
    this.board.close();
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
    if (newShow) this.$text.set('');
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
  private resumePending(): void {
    const p = loadPendingSubmit(this.code());
    if (!p) return;
    this.$text.set(p.text);
    this.$name.set(p.displayName);
    this.submission = {
      requestID: p.requestID,
      text: p.text,
      displayName: p.displayName,
    };
    if (this.$userID()) void this.send();
  }

  protected scrollToAsk(): void {
    globalThis.document
      ?.getElementById('ask')
      ?.scrollIntoView({ behavior: 'smooth', block: 'start' });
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
  }

  protected onName(ev: Event): void {
    this.$name.set(String((ev as CustomEvent).detail?.value ?? ''));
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
    if (!this.$userID()) {
      // Signed out: the visitor typed first; sign in now. The sign-in may
      // reload the page, so the draft waits in the tab (N1).
      if (!savePendingSubmit({ code, ...sub }))
        console.warn('AskStage: the draft could not be kept for the sign-in');
      this.signIn();
      return;
    }
    this.$sending.set(true);
    this.$sendError.set(undefined);
    this.$sent.set(false);
    // Any signed-in attempt takes over the kept draft; it stays in memory.
    clearPendingSubmit();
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
        }
      }
      if (code !== this.code()) return;
      this.submission = undefined;
      this.$text.set('');
      this.$sent.set(true);
      this.askMine(0);
    } catch (err) {
      if (code !== this.code()) return;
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
        }
      }
      if (code === this.code())
        this.$voted.update((s) => new Set([...s, row.id]));
    } catch (err) {
      if (code === this.code())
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
        }
      }
      if (code !== this.code() || user !== this.$userID()) return;
      this.$withdrawnHere.update((s) => new Set([...s, q.id]));
      this.$mineHeld.update((h) => afterWithdraw(h, q.id, status));
      this.$confirmWithdraw.set(undefined);
      this.askMine(0);
    } catch (err) {
      if (code === this.code())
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
