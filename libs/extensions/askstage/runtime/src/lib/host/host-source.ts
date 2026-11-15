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
// STUBBED until the VM's HTTP slice builds them: every route name, request
// and answer below is this file's proposal. None exists on the backend yet.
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

/** The caller's role for this show (Appendix B). An organiser is answered as `host`. */
export type StaffRole = 'host' | 'moderator';

/** Question status (Appendix A, Question record). */
export type QuestionStatus =
  'pending' | 'approved' | 'rejected' | 'hidden' | 'presenting' | 'finished';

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
  /** Waiting questions, oldest first, at most 50. */
  readonly queue: readonly WaitingQuestion[];
  /** True when more than the 50 returned are waiting. */
  readonly queueMore?: boolean;
  /** RFC 3339: when the records were read. */
  readonly asOf: string;
}

/** Body of every question command. Every endpoint takes a request ID (Appendix T). */
export interface QuestionCommandBody {
  readonly code: string;
  readonly questionID: string;
  readonly requestID: string;
}

/**
 * Answer of every question command: the question's status after the step.
 * A command on a question that is no longer in the right status answers its
 * current status instead of an error (T3: "If Q(q) is no longer pending, it
 * returns its status").
 */
export interface QuestionCommandAnswer extends Partial<BoardLabels> {
  readonly status: QuestionStatus;
}

/** `POST askstage/set_submissions` body (T5 pause, close; "open" reopens a pause, never a close). */
export interface SubmissionsBody {
  readonly code: string;
  readonly submissions: Submissions;
  readonly requestID: string;
}

export interface SubmissionsAnswer extends Partial<BoardLabels> {
  readonly submissions: Submissions;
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

  private command(
    endpoint: string,
    body: QuestionCommandBody,
  ): Promise<QuestionCommandAnswer> {
    return firstValueFrom(this.api.post<QuestionCommandAnswer>(endpoint, body));
  }
}
