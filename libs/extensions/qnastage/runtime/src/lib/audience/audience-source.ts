// Where the audience page gets its data and sends its two actions.
//
// Reads (public, no sign-in): the three cached routes of Appendix P and the
// public note, read directly from the database (decisions 2a, 2b, 3).
// Writes (signed in): submit a typed question (T1), vote (T2) and withdraw
// one's own question (T4c), through sneat-go endpoints.
//
// The routes are on main since slice 4 (backend/api4qnastage, #13) and #15
// (withdrawn); their bodies and answers match the contract goldens in
// backend/api4qnastage/testdata/contract/. Refusals are translated by code
// (../api-errors.ts).

import { HttpParams } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import type { PublicShowAnswer } from '../public/public-page-api';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { doc, Firestore, onSnapshot } from 'firebase/firestore';
import {
  catchError,
  firstValueFrom,
  map,
  type Observable,
  throwError,
} from 'rxjs';
import type {
  ListAnswer,
  LiveAnswer,
  PageAnswer,
  StampAnswer,
} from '../board/board-answers';
import type { BoardTransport } from '../board/board-sync';
import { labelledErrorAnswer } from '../board/labelled-error';
import type { LiveSource } from '../board/live-poller';

export interface SubmitQuestionBody {
  readonly code: string;
  /**
   * Drawn once per question: every retry of the same question sends the same
   * ID and payload, so the server finds the question it already saved (T1).
   */
  readonly requestID: string;
  readonly text: string;
  readonly displayName: string;
}

export interface SubmitQuestionResult {
  readonly id: string;
}

export interface VoteBody {
  readonly code: string;
  readonly questionID: string;
}

/** vote.json: `{"voted":true}`, a repeat answers the same. */
export interface VoteResult {
  readonly voted: boolean;
}

/** The withdrawal's body (QuestionCommandBody). */
export interface WithdrawBody {
  readonly code: string;
  readonly questionID: string;
}

/**
 * withdraw_question.json: `{"status":"withdrawn"}` for a waiting question.
 * A question withdrawn after approval keeps approved, presenting or finished
 * (its text and name are erased). `rejected` always means a moderator
 * declined it.
 */
export interface WithdrawResult {
  readonly status: MyQuestionStatus;
}

/** The author's own question, as the server knows it now (people/{u}). */
export type MyQuestionStatus =
  | 'pending'
  | 'approved'
  | 'presenting'
  | 'finished'
  | 'rejected'
  | 'hidden'
  | 'withdrawn';

export interface MyQuestion {
  readonly id: string;
  readonly status: MyQuestionStatus;
  /** Only while pending: the author's own waiting text. Never for any other status. */
  readonly text?: string;
  /** RFC 3339, when it was sent (absent for a withdrawn one). */
  readonly at?: string;
}

/** `GET qnastage/my_questions?code=` (signed in): my_questions.json, my_questions_withdrawn.json. */
export interface MyQuestionsAnswer {
  readonly questions: readonly MyQuestion[];
}

/** A delivery of the public note, with where it came from. */
export interface StampDelivery {
  /** True while the listener serves from its own memory, not the database. */
  readonly fromCache: boolean;
}

export interface AudienceSource {
  board(code: string): BoardTransport & LiveSource;
  /** Watches the public note; returns the unsubscribe. Optional: without it the page polls. */
  watchStamp?(
    stampID: string,
    onStamp: (s: StampAnswer, d: StampDelivery) => void,
    onError: (err: unknown) => void,
  ): () => void;
  submitQuestion(body: SubmitQuestionBody): Promise<SubmitQuestionResult>;
  vote(body: VoteBody): Promise<VoteResult>;
  /** The author withdraws their own question (T4c), at any time. */
  withdrawQuestion(body: WithdrawBody): Promise<WithdrawResult>;
  /** The signed-in viewer's own questions in this show. */
  myQuestions(code: string): Promise<MyQuestionsAnswer>;
  /**
   * The show's public header (GET public_page/{code}), read for its
   * visibility. Optional: without it the page stays noindex.
   */
  showPage?(code: string): Promise<PublicShowAnswer>;
}

export const QNASTAGE_AUDIENCE_SOURCE = new InjectionToken<AudienceSource>(
  'QNASTAGE_AUDIENCE_SOURCE',
  { providedIn: 'root', factory: () => inject(SneatAudienceSource) },
);

/** Collection of the public notes (decision 2b), read without signing in. */
export const SHOW_STAMPS_COLLECTION = 'ext/qnastage/showStamps';

@Injectable({ providedIn: 'root' })
export class SneatAudienceSource implements AudienceSource {
  private readonly api = inject(SneatApiService);
  private readonly firestore = inject(Firestore, { optional: true });

  board(code: string): BoardTransport & LiveSource {
    const base = `qnastage/board/${encodeURIComponent(code)}`;
    const get = <T>(path: string) =>
      firstValueFrom(this.api.getAsAnonymous<T>(`${base}/${path}`));
    const labelled = <T extends ListAnswer | PageAnswer>(
      path: string,
      kind: 'list' | 'page',
    ) =>
      firstValueFrom(
        this.api.getAsAnonymous<T>(`${base}/${path}`).pipe(
          catchError((err: unknown) => {
            const a = labelledErrorAnswer<T>(err, kind);
            return a ? [a] : throwError(() => err);
          }),
        ),
      );
    return {
      live: () => get<LiveAnswer>('live'),
      list: (v) => labelled<ListAnswer>(`list/${v}`, 'list'),
      page: (k, v) => labelled<PageAnswer>(`page/${k}/${v}`, 'page'),
    };
  }

  watchStamp(
    stampID: string,
    onStamp: (s: StampAnswer, d: StampDelivery) => void,
    onError: (err: unknown) => void,
  ): () => void {
    if (!this.firestore) {
      onError(new Error('no database connection'));
      return () => undefined;
    }
    return onSnapshot(
      doc(this.firestore, SHOW_STAMPS_COLLECTION, stampID),
      // Metadata changes too: fromCache going false is the listener reconnecting (P5).
      { includeMetadataChanges: true },
      (snap) => {
        const s = snap.data() as StampAnswer | undefined;
        if (s) onStamp(s, { fromCache: snap.metadata.fromCache });
      },
      onError,
    );
  }

  submitQuestion(body: SubmitQuestionBody): Promise<SubmitQuestionResult> {
    return firstValueFrom(
      this.api.post<SubmitQuestionResult>('qnastage/submit_question', body),
    );
  }

  vote(body: VoteBody): Promise<VoteResult> {
    return firstValueFrom(this.api.post<VoteResult>('qnastage/vote', body));
  }

  withdrawQuestion(body: WithdrawBody): Promise<WithdrawResult> {
    return firstValueFrom(
      this.api.post<WithdrawResult>('qnastage/withdraw_question', body),
    );
  }

  showPage(code: string): Promise<PublicShowAnswer> {
    return firstValueFrom(
      this.api.getAsAnonymous<PublicShowAnswer>(
        `qnastage/public_page/${encodeURIComponent(code)}`,
      ),
    );
  }

  myQuestions(code: string): Promise<MyQuestionsAnswer> {
    return firstValueFrom(
      this.api.get<MyQuestionsAnswer>(
        'qnastage/my_questions',
        new HttpParams({ fromObject: { code } }),
      ),
    );
  }
}

/** Who is looking at the page: signed in or not, and their name for a question. */
export interface AudienceViewer {
  /** Verified session has a non-anonymous account. Missing in a guest-only composition. */
  readonly fullAccountID?: Observable<string | undefined>;
  readonly signedIn: Observable<boolean>;
  /** Who is signed in: private page state (own questions, votes, the draft) is reset when it changes. */
  readonly userID: Observable<string | undefined>;
  readonly displayName: Observable<string | undefined>;
}

export const QNASTAGE_AUDIENCE_VIEWER = new InjectionToken<AudienceViewer>(
  'QNASTAGE_AUDIENCE_VIEWER',
  {
    providedIn: 'root',
    factory: () => {
      const auth = inject(SneatAuthStateService);
      return {
        fullAccountID: auth.authUser.pipe(
          map((u) => (u?.isAnonymous === false ? u.uid : undefined)),
        ),
        signedIn: auth.authStatus.pipe(map((s) => s === 'authenticated')),
        userID: auth.authUser.pipe(map((u) => u?.uid ?? undefined)),
        displayName: auth.authUser.pipe(
          map((u) => u?.displayName ?? undefined),
        ),
      };
    },
  },
);
