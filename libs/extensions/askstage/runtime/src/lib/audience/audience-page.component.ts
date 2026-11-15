// The audience's show page at askstage.tv/{code}: the public question list
// (on air, up next by votes, answered), voting, and asking a typed question.
// Flow map:
//   stream shows askstage.tv/{code} ──▶ this page
//   home page ("Join a show", code form) ──Open the show──▶ this page
//   this page ──Sign in / Vote while signed out──▶ /login#/{code} ──▶ back here
//   this page ──Send question──▶ stays; the question shows under "Your questions"
//   this page (unknown code or no connection) ──Enter another code──▶ home page

import { ChangeDetectionStrategy, Component, computed, inject, input, OnDestroy, effect, signal } from '@angular/core';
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
import { AudienceBoardService } from './audience-board.service';
import { ASKSTAGE_AUDIENCE_SOURCE, ASKSTAGE_AUDIENCE_VIEWER } from './audience-source';
import { charCount, newRequestID, questionProblems } from './question-form';

/** A question this visitor sent in this page session, waiting for approval. */
interface MyQuestion {
  readonly id: string;
  readonly text: string;
}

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

  protected readonly $signedIn = toSignal(this.viewer.signedIn, { initialValue: false });
  private readonly displayName = toSignal(this.viewer.displayName);

  protected readonly $text = signal('');
  protected readonly $name = signal('');
  protected readonly $sending = signal(false);
  protected readonly $sendError = signal<string | undefined>(undefined);
  protected readonly $mine = signal<readonly MyQuestion[]>([]);
  /** Votes this visitor made: a vote cannot be taken back (decision 4). */
  protected readonly $voted = signal<ReadonlySet<string>>(new Set());
  protected readonly $voting = signal<string | undefined>(undefined);
  protected readonly $voteError = signal<string | undefined>(undefined);

  protected readonly $view = this.board.$view;
  protected readonly $live = this.board.$live;
  protected readonly $state = computed(() => this.$view()?.state ?? this.$live()?.state);
  protected readonly $submissions = computed(() => this.$view()?.submissions ?? this.$live()?.submissions);
  protected readonly $ended = computed(() => {
    const s = this.$state();
    return s === 'ending' || s === 'ended' || s === 'cancelled';
  });
  protected readonly $title = computed(() => this.$live()?.header.title || 'AskStage show');
  protected readonly $notFound = computed(() => this.board.$liveError() && !this.$live());

  private readonly rows = computed(() => this.$view()?.rows ?? []);
  protected readonly $onAir = computed(() => {
    const cur = this.$view()?.current;
    return this.rows().filter((r) => r.id === cur || r.status === 'p');
  });
  protected readonly $upNext = computed(() => {
    const cur = this.$view()?.current;
    return this.rows()
      .filter((r) => r.id !== cur && !r.status)
      .sort((a, b) => (b.votes ?? 0) - (a.votes ?? 0) || a.n - b.n);
  });
  protected readonly $answered = computed(() => {
    const cur = this.$view()?.current;
    return this.rows()
      .filter((r) => r.id !== cur && r.status === 'f')
      .sort((a, b) => b.n - a.n);
  });
  /** My questions that are not on the public list yet (waiting for approval). */
  protected readonly $waiting = computed(() => {
    const listed = new Set(this.rows().map((r) => r.id));
    return this.$mine().filter((q) => !listed.has(q.id));
  });

  protected readonly $textCount = computed(() => charCount(this.$text()));
  protected readonly $problems = computed(() =>
    questionProblems(this.$text(), this.$name(), this.$waiting().length),
  );

  constructor() {
    effect(() => this.board.open(this.code()));
    effect(() => {
      const name = this.displayName();
      if (name && !this.$name()) this.$name.set([...name].slice(0, DISPLAY_NAME_MAX_CHARS).join(''));
    });
  }

  ngOnDestroy(): void {
    this.board.close();
  }

  protected scrollToAsk(): void {
    globalThis.document?.getElementById('ask')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }

  protected signIn(): void {
    this.router.navigateByUrl(loginRedirectPath(this.router.url)).catch(console.error);
  }

  protected onText(ev: Event): void {
    this.$text.set(String((ev as CustomEvent).detail?.value ?? ''));
    this.$sendError.set(undefined);
  }

  protected onName(ev: Event): void {
    this.$name.set(String((ev as CustomEvent).detail?.value ?? ''));
  }

  protected async send(): Promise<void> {
    if (this.$sending() || this.$problems().length) return;
    this.$sending.set(true);
    this.$sendError.set(undefined);
    const text = this.$text().trim();
    try {
      const res = await this.source.submitQuestion({
        code: this.code(),
        requestID: newRequestID(),
        text,
        displayName: this.$name().trim(),
      });
      this.$mine.update((m) => [...m, { id: res.id, text }]);
      this.$text.set('');
    } catch (err) {
      this.$sendError.set(errorText(err, 'Your question was not sent. Check your connection and try again.'));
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
    try {
      await this.source.vote({ code: this.code(), questionID: row.id });
      this.$voted.update((s) => new Set([...s, row.id]));
    } catch (err) {
      this.$voteError.set(errorText(err, 'Your vote was not counted. Try again.'));
    } finally {
      this.$voting.set(undefined);
    }
  }

  protected votesOf(row: BoardRow): number {
    // Counts come from the cached `live` answer (about 15 s behind); the
    // visitor's own vote shows as the pressed button meanwhile.
    return row.votes ?? 0;
  }
}

function errorText(err: unknown, fallback: string): string {
  const msg = (err as { error?: { message?: string } })?.error?.message;
  return typeof msg === 'string' && msg ? msg : fallback;
}
