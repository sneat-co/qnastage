// Where the audience page gets its data and sends its two actions.
//
// Reads (public, no sign-in): the three cached routes of Appendix P and the
// public note, read directly from the database (decisions 2a, 2b, 3).
// Writes (signed in): submit a typed question (T1) and vote (T2), through
// sneat-go endpoints.
//
// The read side is on main since slice 2 (facade4askstage LiveByCode,
// ListByCode, PageByCode); the HTTP routes are the VM's next (HTTP) slice.
// STUBBED until that slice: the route prefix, the write endpoint names and
// their bodies, and the signed-in "my questions" read. Agreed with the VM
// (2026-11-15 04:43Z): submit and vote take the show `code` and the server
// resolves it; "my questions" reads the caller's entries from people/{u},
// with no new storage.

import { HttpParams } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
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

export interface VoteResult {
  readonly alreadyVoted?: boolean;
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
}

/** STUB: `GET askstage/my_questions?code=` (signed in), the VM's HTTP slice. */
export interface MyQuestionsAnswer {
  readonly questions: readonly MyQuestion[];
}

/** A delivery of the public note, with where it came from. */
export interface StampDelivery {
  /** True while the listener serves from its own memory, not the database. */
  readonly fromCache: boolean;
}

/**
 * Call-in (owner, 2026-11-15 07:24Z). No caller screen is built yet; these
 * are the client's needs, STUBBED here for the caller-screens lane.
 * - Full broadcast consent is given at "Offer to call in" and stored per
 *   show (the attendee record's `consents.broadcast`, VM side). The 30 s
 *   prompt then shows a one-line reminder and "Go on air".
 * - "I need a moment": once per offer, +30 s, and the host is told. The
 *   room keeps the deadline for the same promptID (sneat-work#89), so the
 *   client asks AskStage to RE-ISSUE the prompt and AskStage sends the room
 *   a new promptID with a fresh 30 s deadline, enforcing "once" itself.
 *   POST askstage/request_moment {code, promptID, requestID}
 *     → {promptID, expiresAt}; 409 already used for this offer, or the
 *     prompt is no longer open.
 */
export interface MomentAnswer {
  readonly promptID: string;
  /** RFC 3339: the new deadline. */
  readonly expiresAt: string;
}

/** PLACEHOLDER: the consent wording still needs the owner's approval. */
export const BROADCAST_CONSENT_PLACEHOLDER =
  '[PLACEHOLDER, wording not approved] If the host puts you on air, your camera, microphone and name are broadcast live in this show and its recording.';
export const ON_AIR_REMINDER_PLACEHOLDER =
  '[PLACEHOLDER, wording not approved] You agreed to be broadcast live.';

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
  /** The signed-in viewer's own questions in this show. */
  myQuestions(code: string): Promise<MyQuestionsAnswer>;
  /** STUB: "I need a moment" (see above); optional until the caller screens use it. */
  requestMoment?(
    code: string,
    promptID: string,
    requestID: string,
  ): Promise<MomentAnswer>;
}

export const ASKSTAGE_AUDIENCE_SOURCE = new InjectionToken<AudienceSource>(
  'ASKSTAGE_AUDIENCE_SOURCE',
  { providedIn: 'root', factory: () => inject(SneatAudienceSource) },
);

/** Collection of the public notes (decision 2b), read without signing in. */
export const SHOW_STAMPS_COLLECTION = 'ext/askstage/showStamps';

@Injectable({ providedIn: 'root' })
export class SneatAudienceSource implements AudienceSource {
  private readonly api = inject(SneatApiService);
  private readonly firestore = inject(Firestore, { optional: true });

  board(code: string): BoardTransport & LiveSource {
    const base = `askstage/board/${encodeURIComponent(code)}`;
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
      this.api.post<SubmitQuestionResult>('askstage/submit_question', body),
    );
  }

  vote(body: VoteBody): Promise<VoteResult> {
    return firstValueFrom(this.api.post<VoteResult>('askstage/vote', body));
  }

  requestMoment(
    code: string,
    promptID: string,
    requestID: string,
  ): Promise<MomentAnswer> {
    return firstValueFrom(
      this.api.post<MomentAnswer>('askstage/request_moment', {
        code,
        promptID,
        requestID,
      }),
    );
  }

  myQuestions(code: string): Promise<MyQuestionsAnswer> {
    return firstValueFrom(
      this.api.get<MyQuestionsAnswer>(
        'askstage/my_questions',
        new HttpParams({ fromObject: { code } }),
      ),
    );
  }
}

/** Who is looking at the page: signed in or not, and their name for a question. */
export interface AudienceViewer {
  readonly signedIn: Observable<boolean>;
  /** Who is signed in: private page state (own questions, votes, the draft) is reset when it changes. */
  readonly userID: Observable<string | undefined>;
  readonly displayName: Observable<string | undefined>;
}

export const ASKSTAGE_AUDIENCE_VIEWER = new InjectionToken<AudienceViewer>(
  'ASKSTAGE_AUDIENCE_VIEWER',
  {
    providedIn: 'root',
    factory: () => {
      const auth = inject(SneatAuthStateService);
      return {
        signedIn: auth.authStatus.pipe(map((s) => s === 'authenticated')),
        userID: auth.authUser.pipe(map((u) => u?.uid ?? undefined)),
        displayName: auth.authUser.pipe(
          map((u) => u?.displayName ?? undefined),
        ),
      };
    },
  },
);
