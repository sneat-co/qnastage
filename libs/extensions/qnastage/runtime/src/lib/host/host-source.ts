// Where the host and moderator dashboard gets its staff data and sends its
// commands. ONE file, like audience-source.ts, so it can be aligned with the
// backend's HTTP slice in a single edit.
//
// Source: backstage docs/qnastage/STORAGE_SHEETS.md (origin/main), Sheet A,
// Appendix A ("Controls", "Limits", "Indexes") and Appendix T, steps T3–T5.
// Roles (Sheet B, Appendix B): organisers (the Space's owner and admins) and
// hosts may do everything here; moderators may approve, reject and hide only.
// Granting: `host` is granted or removed only by the Space owner or admins;
// `moderator` by the owner, admins or the show's host. This page grants
// nothing.
//
// LANDED (slice 4, #13; contract goldens in backend/api4qnastage/testdata/
// contract/): host/{code}/board, approve_question, reject_question,
// hide_question, present_question, finish_question, set_submissions and
// end_show. Their bodies and answers below match the goldens field for field
// (the server refuses an unknown field). Command answers carry no `v` or
// `removedAt`: the dashboard re-reads the board after every command.
// STILL A STUB (its shape here is a proposal, not the contract):
// set_show_date by code (the landed one takes {spaceID, showID}).
// cancel_show (slice 8, #22) is the landed route: {spaceID, showID} → {show}
// (cancel_show.json). The board answers neither ID, so the dashboard does not
// offer Cancel; the planning screens do.
// The dashboard sends the show code, as the audience page does, and the
// server resolves it to the show (Sheet D's code claim) and checks the role.
//
// The approved list itself is NOT read here: the dashboard reads the same
// public board answers as the audience (live, list/{V}, page/{k}/{V}) through
// audience-source.ts, so staff see exactly what the audience sees.

import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import type {
  BoardLabels,
  BoardMode,
  LiveHeader,
  ShowState,
  StreamWatch,
  Submissions,
} from '../board/board-answers';
import type {
  DemoCaps,
  ShowAnswer,
  ShowRefBody,
  StreamMode,
} from '../planning/planning-api';

/** The caller's role for this show (Appendix B). An organiser is answered as `host`. */
export type StaffRole = 'host' | 'moderator';

/** Question status (Appendix A, Question record). */
export type QuestionStatus =
  | 'pending'
  | 'approved'
  | 'rejected'
  | 'hidden'
  | 'presenting'
  | 'finished'
  | 'withdrawn';

/** One waiting question (`status` = pending), from the question record. */
export interface WaitingQuestion {
  readonly id: string;
  /** Up to 300 characters (Appendix A, Limits). */
  readonly text: string;
  /** The author's display name, up to 40 characters. Never the account ID. */
  readonly name: string;
  /** RFC 3339. */
  readonly submittedAt: string;
  /** Omitted on text questions. Only the authenticated staff board supplies this. */
  readonly video?: WaitingVideo | null;
}

export interface ReviewedMediaTags {
  readonly clipTag: string;
  readonly stillTag: string;
}

export interface WaitingVideo extends ReviewedMediaTags {
  readonly seconds: number;
  readonly textSource: 'viewer' | 'ai';
  readonly aiText?: string;
}

export type StreamLayoutPreset =
  'automatic' | 'side-by-side' | 'speaker-focus' | 'question-focus';

/**
 * `GET qnastage/host/{code}/board` (signed in; host, moderator or organiser).
 * Uncached. Read in one read-only transaction: the code claim, `S`, `C`, `O`
 * and the waiting queue (index `status` + `submittedAt`, Appendix A), so the
 * labels and the public fields are from one moment (S5) and the dashboard can
 * hand them to BoardSync like a delivery of the public note.
 */
export interface HostBoardAnswer extends BoardLabels {
  readonly header: LiveHeader;
  readonly role: StaffRole;
  readonly state: ShowState;
  readonly submissions: Submissions;
  /** `C.current`: the question on air. */
  readonly current?: string;
  /** Board-wide: approved questions go on air through the paid take. */
  readonly canTakeLive?: boolean;
  /** The question on air can be taken live now (presenting, original text, not taken). */
  readonly currentCanTakeLive?: boolean;
  readonly currentTakenLive?: boolean;
  readonly mode: BoardMode;
  readonly stampID: string;
  /**
   * The controls revision (controls.rev), staff-only: set_submissions sends it
   * back, and a change from an older revision is refused 409 `stale`.
   */
  readonly rev: number;
  /** Waiting questions, oldest first, at most 50. */
  readonly queue: readonly WaitingQuestion[];
  /** True when more than the 50 returned are waiting. */
  readonly queueMore?: boolean;
  /** RFC 3339: when the records were read. */
  readonly asOf: string;
  /** True for a video show (it can have viewers). */
  readonly video?: boolean;
  /** Host role only: public or unlisted (AP-6d), for Studio's switch. */
  readonly visibility?: 'public' | 'unlisted';
  /** A video show's stream.watch, never cached; left out when none is set. */
  readonly watch?: readonly StreamWatch[];
  /** True for a demo (a 10-minute video show with caps). */
  readonly demo?: boolean;
  /** Once live: `none` means nothing is streamed out. */
  readonly streamMode?: StreamMode;
  /** RFC 3339, once live: the live clock starts here. */
  readonly liveAt?: string;
  /** Minutes the show may run from `liveAt`. */
  readonly grantedMinutes?: number;
  /** A live demo's caps; the host's controls say what is left. */
  readonly demoCaps?: DemoCaps;
  /** `failed` once the vertical (9:16) feed stopped; the main stream stays live. */
  readonly verticalStatus?: 'failed';
  readonly streamLayoutAvailable?: boolean;
  readonly currentStreamLayout?: StreamLayoutPreset;
  readonly streamQuestionFocusAvailable?: boolean;
  /** The live stream's instance IDs, for the Studio status line (A15). */
  readonly streamInstances?: {
    readonly landscape: string;
    readonly portrait?: string;
  };
}

/** Body of every question command (QuestionCommandBody; requestID optional on the server). */
export interface QuestionCommandBody {
  readonly code: string;
  readonly questionID: string;
  readonly requestID: string;
}

/**
 * Answer of every question command (approve_question.json, present_question.json):
 * `{"status"}`, the question's status after the step. A wrong-state step is
 * refused 409 `invalid_state`.
 */
export interface QuestionCommandAnswer {
  readonly status: QuestionStatus;
}

/**
 * `POST qnastage/set_submissions` body (SetSubmissionsBody; T5 pause, close;
 * "open" reopens a pause, never a close). `rev` is the board's `rev` and is
 * required: from an older revision the server answers 409 `stale`.
 */
export interface SubmissionsBody {
  readonly code: string;
  readonly rev: number;
  readonly submissions: Submissions;
  readonly requestID: string;
}

/** set_submissions.json: `{"submissions"}`. */
export interface SubmissionsAnswer {
  readonly submissions: Submissions;
}

/** Body of the stubbed show commands (set date, end). */
export interface ShowCommandBody {
  readonly code: string;
  readonly requestID: string;
}

/**
 * Answer of a show command: the show's state after the step (end_show.json:
 * `{"state":"ending"}`). A show in the wrong state for the step is refused
 * 409 `invalid_state`.
 */
export interface ShowCommandAnswer {
  readonly state: ShowState;
}

export interface HostSource {
  board(code: string): Promise<HostBoardAnswer>;
  /** T3. Moderator or above. Pending → approved; refused above 5,000 approved. */
  approve(
    body: QuestionCommandBody & Partial<ReviewedMediaTags>,
  ): Promise<QuestionCommandAnswer>;
  /** T4. Moderator or above. Pending → rejected; frees the author's waiting place. */
  reject(body: QuestionCommandBody): Promise<QuestionCommandAnswer>;
  /**
   * T4b. Moderator or above. Approved, presenting or finished → hidden;
   * strips the text from the public list. Hiding the presenting question
   * takes it off air (clears `current`) in the same step.
   */
  hide(body: QuestionCommandBody): Promise<QuestionCommandAnswer>;
  /**
   * T5 present. Host or organiser. Approved → presenting; sets the question
   * on air. With another question on air, that one is finished in the same
   * step (no 409).
   */
  present(body: QuestionCommandBody): Promise<QuestionCommandAnswer>;
  takeLive?(body: QuestionCommandBody): Promise<QuestionCommandAnswer>;
  /** T5 finish. Host or organiser. Presenting → finished; never reopens. */
  finish(body: QuestionCommandBody): Promise<QuestionCommandAnswer>;
  /**
   * T5 pause, close; "open" reopens a pause. Host or organiser. Stops
   * submissions only; voting stays open. A pause reopens any number of
   * times; a close is final ("open" after a close answers `closed`).
   */
  setSubmissions(body: SubmissionsBody): Promise<SubmissionsAnswer>;

  // ---- Show states (owner, 2026-11-15): planning → scheduled → live →
  // ended; cancelled only from scheduled; no way back from any state. All
  // host or organiser. STUBS: every route and shape below is a proposal; the
  // backend has only EndShow (T7, facade4qnastage/end.go) today, and where a
  // planning show is stored is pending the owner's layout (VM 06:55Z).
  // Shared refusals: 401 signed out; 403 not a host or organiser; 404 no such
  // show; 429 too many changes.

  /**
   * `POST qnastage/cancel_show` (ShowRefBody → ShowAnswer; cancel_show.json),
   * Space owner or admin only. A published free text show that has not gone
   * live → cancelled, final: the show page says Cancelled and lists no
   * questions. A show already cancelled answers as it is. Refusals: 409
   * `invalid_state` (a plan, live, ended, or not a free text show); 404
   * `show_not_found` (not an owner or admin, or no such show).
   */
  cancel(body: ShowRefBody): Promise<ShowAnswer>;
  /**
   * `POST qnastage/end_show` (ShowCommandBody → ShowCommandAnswer), T7
   * EndShow. Live → ending, then ended after the count. Refusals: 409 not
   * live.
   */
  end(body: ShowCommandBody): Promise<ShowCommandAnswer>;
}

export const QNASTAGE_HOST_SOURCE = new InjectionToken<HostSource>(
  'QNASTAGE_HOST_SOURCE',
  { providedIn: 'root', factory: () => inject(SneatHostSource) },
);

@Injectable({ providedIn: 'root' })
export class SneatHostSource implements HostSource {
  private readonly api = inject(SneatApiService);

  board(code: string): Promise<HostBoardAnswer> {
    return firstValueFrom(
      this.api.get<HostBoardAnswer>(
        `qnastage/host/${encodeURIComponent(code)}/board`,
      ),
    );
  }

  approve(
    body: QuestionCommandBody & Partial<ReviewedMediaTags>,
  ): Promise<QuestionCommandAnswer> {
    return this.command('qnastage/approve_question', body);
  }

  reject(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('qnastage/reject_question', body);
  }

  hide(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('qnastage/hide_question', body);
  }

  takeLive(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('qnastage/take_question_live', body);
  }

  present(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('qnastage/present_question', body);
  }

  finish(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('qnastage/finish_question', body);
  }

  setSubmissions(body: SubmissionsBody): Promise<SubmissionsAnswer> {
    return firstValueFrom(
      this.api.post<SubmissionsAnswer>('qnastage/set_submissions', body),
    );
  }

  cancel(body: ShowRefBody): Promise<ShowAnswer> {
    return this.post('qnastage/cancel_show', body);
  }

  end(body: ShowCommandBody): Promise<ShowCommandAnswer> {
    return this.post('qnastage/end_show', body);
  }

  private post<T>(endpoint: string, body: unknown): Promise<T> {
    return firstValueFrom(this.api.post<T>(endpoint, body));
  }

  private command(
    endpoint: string,
    body: QuestionCommandBody,
  ): Promise<QuestionCommandAnswer> {
    return firstValueFrom(this.api.post<QuestionCommandAnswer>(endpoint, body));
  }
}
