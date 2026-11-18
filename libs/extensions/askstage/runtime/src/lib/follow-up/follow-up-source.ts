import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil, type Observable } from 'rxjs';
import type { RoomAdmissionResponse } from '../room/room-admission-source';

export const defaultThanks = 'Thank you for joining the show!';
export interface RoomRef {
  readonly id: string;
  readonly name: string;
}
export interface FollowUpStatus {
  readonly canTransfer: boolean;
  readonly canFollowUp: boolean;
  readonly canEditThanks: boolean;
  readonly ownOnAir?: boolean;
  readonly leavingRoomID?: string;
  readonly stageVersion: number;
  readonly onAir: readonly RoomRef[];
  readonly rooms: readonly (RoomRef & { readonly waitingCount: number })[];
  readonly invitation?: {
    readonly roomID: string;
    readonly name: string;
  } | null;
  readonly thankYouMessage: string;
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
        'askstage/follow_up_status',
        new HttpParams().set('code', code),
      ),
    );
    if (
      !v ||
      typeof v.thankYouMessage !== 'string' ||
      ![v.canTransfer, v.canFollowUp, v.canEditThanks].every(
        (x) => typeof x === 'boolean',
      ) ||
      (v.ownOnAir !== undefined && typeof v.ownOnAir !== 'boolean') ||
      (v.leavingRoomID !== undefined &&
        (typeof v.leavingRoomID !== 'string' || !v.leavingRoomID)) ||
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
          Number.isSafeInteger(r.waitingCount) &&
          r.waitingCount >= 0,
      ) ||
      (v.invitation &&
        (typeof v.invitation.roomID !== 'string' ||
          !v.invitation.roomID ||
          typeof v.invitation.name !== 'string'))
    )
      throw Error('Invalid follow-up status');
    return v;
  }
  transfer(b: TransferBody, s: AbortSignal) {
    return result(s, () =>
      this.api.post<{ roomID: string }>('askstage/follow_up_transfer', b),
    );
  }
  enter(code: string, roomID: string, deviceID: string, s: AbortSignal) {
    return result(s, () =>
      this.api.post<RoomAdmissionResponse>('askstage/follow_up_enter', {
        code,
        roomID,
        deviceID,
      }),
    );
  }
  leave(code: string, roomID: string, s: AbortSignal) {
    return result(s, () =>
      this.api.post<{ ok: boolean }>('askstage/follow_up_leave', {
        code,
        roomID,
      }),
    );
  }
  grant(code: string, contactID: string, s: AbortSignal) {
    return result(s, () =>
      this.api.post<{ contactID: string; role: string }>(
        'askstage/grant_staff_role',
        { code, contactID, role: 'follow-upper' },
      ),
    );
  }
  thanks(code: string, message: string, s: AbortSignal) {
    return result(s, () =>
      this.api.post<{ ok: boolean }>('askstage/follow_up_thanks', {
        code,
        message,
      }),
    );
  }
}
