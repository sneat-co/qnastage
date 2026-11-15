// Where the audience page gets its data and sends its two actions.
//
// Reads (public, no sign-in): the three cached routes of Appendix P and the
// public note, read directly from the database (decisions 2a, 2b, 3).
// Writes (signed in): submit a typed question (T1) and vote (T2), through
// sneat-go endpoints.
//
// STUBBED until slice 2 wires them: the route prefix, the two write endpoint
// names and their bodies. The backend's SubmitQuestionRequest and VoteRequest
// (facade4askstage) take a ShowRef {spaceID, happeningID}, which a visitor
// who only knows the show code does not have; this page sends the code.

import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { SneatAuthStateService } from '@sneat/auth-core';
import { doc, Firestore, onSnapshot } from 'firebase/firestore';
import { firstValueFrom, map, type Observable } from 'rxjs';
import type { ListAnswer, LiveAnswer, PageAnswer, StampAnswer } from '../board/board-answers';
import type { BoardTransport } from '../board/board-sync';
import type { LiveSource } from '../board/live-poller';

export interface SubmitQuestionBody {
  readonly code: string;
  /** Drawn at random for each submit, so a retried submit finds the same question. */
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

export interface AudienceSource {
  board(code: string): BoardTransport & LiveSource;
  /** Watches the public note; returns the unsubscribe. Optional: without it the page polls. */
  watchStamp?(
    stampID: string,
    onStamp: (s: StampAnswer) => void,
    onError: (err: unknown) => void,
  ): () => void;
  submitQuestion(body: SubmitQuestionBody): Promise<SubmitQuestionResult>;
  vote(body: VoteBody): Promise<VoteResult>;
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
    return {
      live: () => get<LiveAnswer>('live'),
      list: (v) => get<ListAnswer>(`list/${v}`),
      page: (k, v) => get<PageAnswer>(`page/${k}/${v}`),
    };
  }

  watchStamp(
    stampID: string,
    onStamp: (s: StampAnswer) => void,
    onError: (err: unknown) => void,
  ): () => void {
    if (!this.firestore) {
      onError(new Error('no database connection'));
      return () => undefined;
    }
    return onSnapshot(
      doc(this.firestore, SHOW_STAMPS_COLLECTION, stampID),
      (snap) => {
        const s = snap.data() as StampAnswer | undefined;
        if (s) onStamp(s);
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
}

/** Who is looking at the page: signed in or not, and their name for a question. */
export interface AudienceViewer {
  readonly signedIn: Observable<boolean>;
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
        displayName: auth.authUser.pipe(map((u) => u?.displayName ?? undefined)),
      };
    },
  },
);
