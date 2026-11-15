// Where the host and moderator dashboard gets its staff data and sends its
// commands. ONE file, like audience-source.ts, so it can be aligned with the
// backend's HTTP slice in a single edit.
//
// Source: backstage docs/askstage/STORAGE_SHEETS.md (origin/main), Sheet A,
// Appendix A ("Controls", "Limits", "Indexes") and Appendix T, steps T3–T5.
// Roles (Sheet B, Appendix B): organisers (the Space's owner and admins) and
// hosts may do everything here; moderators may approve, reject and hide only.
// Granting: `host` is granted or removed only by the Space owner or admins;
// `moderator` by the owner, admins or the show's host. This page grants
// nothing.
//
// LANDED (slice 4, #13; contract goldens in backend/api4askstage/testdata/
// contract/): host/{code}/board, approve_question, reject_question,
// hide_question, present_question, finish_question, set_submissions and
// end_show. Their bodies and answers below match the goldens field for field
// (the server refuses an unknown field). Command answers carry no `v` or
// `removedAt`: the dashboard re-reads the board after every command.
// STILL STUBS (their shapes here are proposals, not the contract):
// set_show_date, publish_show, start_show, and delete_show by code (the
// landed set_show_date, publish_show and delete_show take {spaceID, showID}
// and belong to the planning screens).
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
  Submissions,
} from '../board/board-answers';
import type { ShowAnswer, ShowRefBody } from '../planning/planning-api';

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
}

/**
 * `GET askstage/host/{code}/board` (signed in; host, moderator or organiser).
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
 * `POST askstage/set_submissions` body (SetSubmissionsBody; T5 pause, close;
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

/** Body of the stubbed show commands (set date, publish, start, delete, end). */
export interface ShowCommandBody {
  readonly code: string;
  readonly requestID: string;
}

/** `POST askstage/set_show_date` body. */
export interface SetDateBody extends ShowCommandBody {
  /** RFC 3339: the planned start. */
  readonly start: string;
}

/**
 * Answer of a show command: the show's state after the step (end_show.json:
 * `{"state":"ending"}`). A show in the wrong state for the step is refused
 * 409 `invalid_state`. `start` is only in the stubbed set_show_date answer.
 */
export interface ShowCommandAnswer {
  readonly state: ShowState;
  /** RFC 3339: the planned start after the step, if any. */
  readonly start?: string;
}

/** `POST askstage/delete_show` answer. */
export interface DeleteShowAnswer {
  readonly deleted: true;
}

export interface HostSource {
  board(code: string): Promise<HostBoardAnswer>;
  /** T3. Moderator or above. Pending → approved; refused above 5,000 approved. */
  approve(body: QuestionCommandBody): Promise<QuestionCommandAnswer>;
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
  // backend has only EndShow (T7, facade4askstage/end.go) today, and where a
  // planning show is stored is pending the owner's layout (VM 06:55Z).
  // Shared refusals: 401 signed out; 403 not a host or organiser; 404 no such
  // show; 429 too many changes.

  /**
   * `POST askstage/set_show_date` (SetDateBody → ShowCommandAnswer).
   * Planning only. Sets or changes the planned start; does NOT publish (the
   * answer stays `planning`). Refusals: 400 not a valid future time; 409 the
   * show is no longer planning.
   */
  setDate(body: SetDateBody): Promise<ShowCommandAnswer>;
  /**
   * `POST askstage/publish_show` (ShowCommandBody → ShowCommandAnswer).
   * Planning → scheduled: the public pre-show page appears. Payment for a
   * pay-as-you-go show, or a show from a pack or subscription, is taken in
   * this step by Paymentus (no money code here). Refusals: 409 no date yet,
   * or not planning; 402 payment not taken (message says why).
   */
  publish(body: ShowCommandBody): Promise<ShowCommandAnswer>;
  /**
   * `POST askstage/start_show` (ShowCommandBody → ShowCommandAnswer).
   * Scheduled → live. Refusals: 409 not scheduled (planning, cancelled or
   * already started).
   */
  start(body: ShowCommandBody): Promise<ShowCommandAnswer>;
  /**
   * `POST askstage/cancel_show` (ShowRefBody → ShowAnswer; cancel_show.json),
   * Space owner or admin only. A published free text show that has not gone
   * live → cancelled, final: the show page says Cancelled and lists no
   * questions. A show already cancelled answers as it is. Refusals: 409
   * `invalid_state` (a plan, live, ended, or not a free text show); 404
   * `show_not_found` (not an owner or admin, or no such show).
   */
  cancel(body: ShowRefBody): Promise<ShowAnswer>;
  /**
   * `POST askstage/delete_show` (ShowCommandBody → DeleteShowAnswer).
   * Planning only: removes the show. Refusals: 409 not planning.
   */
  deleteShow(body: ShowCommandBody): Promise<DeleteShowAnswer>;
  /**
   * `POST askstage/end_show` (ShowCommandBody → ShowCommandAnswer), T7
   * EndShow. Live → ending, then ended after the count. Refusals: 409 not
   * live.
   */
  end(body: ShowCommandBody): Promise<ShowCommandAnswer>;
}

export const ASKSTAGE_HOST_SOURCE = new InjectionToken<HostSource>(
  'ASKSTAGE_HOST_SOURCE',
  { providedIn: 'root', factory: () => inject(SneatHostSource) },
);

@Injectable({ providedIn: 'root' })
export class SneatHostSource implements HostSource {
  private readonly api = inject(SneatApiService);

  board(code: string): Promise<HostBoardAnswer> {
    return firstValueFrom(
      this.api.get<HostBoardAnswer>(
        `askstage/host/${encodeURIComponent(code)}/board`,
      ),
    );
  }

  approve(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('askstage/approve_question', body);
  }

  reject(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('askstage/reject_question', body);
  }

  hide(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('askstage/hide_question', body);
  }

  present(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('askstage/present_question', body);
  }

  finish(body: QuestionCommandBody): Promise<QuestionCommandAnswer> {
    return this.command('askstage/finish_question', body);
  }

  setSubmissions(body: SubmissionsBody): Promise<SubmissionsAnswer> {
    return firstValueFrom(
      this.api.post<SubmissionsAnswer>('askstage/set_submissions', body),
    );
  }

  setDate(body: SetDateBody): Promise<ShowCommandAnswer> {
    return this.post('askstage/set_show_date', body);
  }

  publish(body: ShowCommandBody): Promise<ShowCommandAnswer> {
    return this.post('askstage/publish_show', body);
  }

  start(body: ShowCommandBody): Promise<ShowCommandAnswer> {
    return this.post('askstage/start_show', body);
  }

  cancel(body: ShowRefBody): Promise<ShowAnswer> {
    return this.post('askstage/cancel_show', body);
  }

  deleteShow(body: ShowCommandBody): Promise<DeleteShowAnswer> {
    return this.post('askstage/delete_show', body);
  }

  end(body: ShowCommandBody): Promise<ShowCommandAnswer> {
    return this.post('askstage/end_show', body);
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
