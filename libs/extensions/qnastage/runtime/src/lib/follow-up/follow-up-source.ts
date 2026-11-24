import { HttpErrorResponse, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil, type Observable } from 'rxjs';
import type { RoomAdmissionResponse } from '../room/room-admission-source';

export function isTemporaryFollowUpFailure(error: unknown): boolean {
  return (
    error instanceof HttpErrorResponse &&
    (error.status === 0 ||
      error.status === 408 ||
      error.status === 429 ||
      error.status >= 500)
  );
}

// Clear both the deadline and the parent listener as soon as the request settles.
export async function withFollowUpDeadline<T>(
  timeoutMs: number,
  parent: AbortSignal | undefined,
  request: (signal: AbortSignal) => Promise<T>,
): Promise<T> {
  const controller = new AbortController();
  if (parent?.aborted) throw new DOMException('Request aborted', 'AbortError');
  let abort: () => void;
  const interrupted = new Promise<never>((_, reject) => {
    abort = () => {
      reject(new DOMException('Request aborted', 'AbortError'));
      controller.abort();
    };
  });
  const cancel = () => abort();
  parent?.addEventListener('abort', cancel, { once: true });
  const timer = setTimeout(cancel, timeoutMs);
  try {
    // Keep navigation cleanup bounded even when a transport ignores cancellation.
    const attempt = async () => request(controller.signal);
    return await Promise.race([interrupted, attempt()]);
  } finally {
    clearTimeout(timer);
    parent?.removeEventListener('abort', cancel);
  }
}

/** Roles this screen grants through grant_staff_role. A show has at most 20 viewers. */
export type GrantableRole = 'follow-upper' | 'viewer';

export const defaultThanks = 'Thank you for joining the show!';
export interface RoomRef {
  readonly id: string;
  readonly name: string;
}
export interface FollowUpStatus {
  readonly canGrantFollowUpper?: boolean;
  /** A demo has no private follow-up rooms and allows 2 viewers. */
  readonly demo?: boolean;
  readonly callerTurnEnded?: boolean;
  readonly liveFollowUp?: boolean;
  readonly canTransfer: boolean;
  readonly canFollowUp: boolean;
  readonly canEditThanks: boolean;
  readonly placementVersion: number;
  readonly ownOnAir?: boolean;
  readonly leavingRoomID?: string;
  readonly stageVersion: number;
  readonly onAir: readonly RoomRef[];
  readonly rooms: readonly (RoomRef & { readonly invitedCount: number })[];
  readonly invitation?: {
    readonly roomID: string;
    readonly entryRequestID?: string;
    readonly name: string;
  } | null;
  readonly thankYouMessage: string;
}
export function hasFollowUpControls(status: FollowUpStatus): boolean {
  return !!(
    status.canTransfer ||
    status.canFollowUp ||
    status.canEditThanks ||
    status.canGrantFollowUpper
  );
}

export type TransferBody = {
  code: string;
  stageVersion: number;
  participantIDs: string[];
  requestID: string;
} & ({ roomID: string } | { newRoomName: string });
function result<T>(s: AbortSignal, read: () => Observable<T>) {
  s.throwIfAborted();
  return firstValueFrom(read().pipe(takeUntil(fromEvent(s, 'abort'))));
}
@Injectable({ providedIn: 'root' })
export class FollowUpSource {
  private readonly api = inject(SneatApiService);
  async status(code: string, s: AbortSignal) {
    const v = await result(s, () =>
      this.api.get<FollowUpStatus>(
        'qnastage/follow_up_status',
        new HttpParams().set('code', code),
      ),
    );
    if (
      !v ||
      typeof v.thankYouMessage !== 'string' ||
      ![v.canTransfer, v.canFollowUp, v.canEditThanks].every(
        (x) => typeof x === 'boolean',
      ) ||
      [
        v.canGrantFollowUpper,
        v.callerTurnEnded,
        v.liveFollowUp,
        v.ownOnAir,
      ].some((x) => x !== undefined && typeof x !== 'boolean') ||
      (v.leavingRoomID !== undefined &&
        (typeof v.leavingRoomID !== 'string' || !v.leavingRoomID)) ||
      !Number.isSafeInteger(v.placementVersion) ||
      v.placementVersion < 0 ||
      !Number.isSafeInteger(v.stageVersion) ||
      v.stageVersion < 0 ||
      !Array.isArray(v.onAir) ||
      !Array.isArray(v.rooms) ||
      !v.onAir.every(
        (p) =>
          typeof p?.id === 'string' &&
          p.id.length > 0 &&
          typeof p.name === 'string',
      ) ||
      !v.rooms.every(
        (r) =>
          typeof r?.id === 'string' &&
          r.id.length > 0 &&
          typeof r.name === 'string' &&
          Number.isSafeInteger(r.invitedCount) &&
          r.invitedCount >= 0,
      ) ||
      (v.invitation &&
        (typeof v.invitation.roomID !== 'string' ||
          !v.invitation.roomID ||
          typeof v.invitation.name !== 'string' ||
          (v.invitation.entryRequestID !== undefined &&
            typeof v.invitation.entryRequestID !== 'string')))
    )
      throw Error('Invalid follow-up status');
    return v;
  }
  transfer(b: TransferBody, s: AbortSignal) {
    return result(s, () =>
      this.api.post<{ roomID: string }>('qnastage/follow_up_transfer', b),
    );
  }
  enter(
    code: string,
    roomID: string,
    deviceID: string,
    placementVersion: number,
    s: AbortSignal,
  ) {
    return result(s, () =>
      this.api.post<RoomAdmissionResponse>('qnastage/follow_up_enter', {
        code,
        roomID,
        deviceID,
        placementVersion,
      }),
    );
  }
  leave(
    code: string,
    roomID: string,
    placementVersion: number,
    s: AbortSignal,
  ) {
    return result(s, () =>
      this.api.post<{ ok: boolean }>('qnastage/follow_up_leave', {
        code,
        placementVersion,
        roomID,
      }),
    );
  }
  grant(
    code: string,
    contactID: string,
    s: AbortSignal,
    role: GrantableRole = 'follow-upper',
  ) {
    return result(s, () =>
      this.api.post<{ contactID: string; role: string }>(
        'qnastage/grant_staff_role',
        { code, contactID, role },
      ),
    );
  }
  thanks(code: string, message: string, s: AbortSignal) {
    return result(s, () =>
      this.api.post<{ ok: boolean }>('qnastage/follow_up_thanks', {
        code,
        message,
      }),
    );
  }
}
