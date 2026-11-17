import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil } from 'rxjs';

export interface RoomAdmissionRequest {
  readonly code: string;
  readonly requestID: string;
}

export type RoomAdmissionResponse =
  | {
      readonly outcome: 'admitted';
      readonly token: string;
      readonly roomURL: string;
      readonly expiresAt: string;
    }
  | {
      readonly outcome: 'refused';
      readonly reason: string;
    }
  | {
      readonly outcome: 'pending';
      /** Whole seconds. The server omits this field when the wait is zero. */
      readonly retryAfter?: number;
    };

@Injectable({ providedIn: 'root' })
export class SneatRoomAdmissionSource {
  private readonly api = inject(SneatApiService);

  /** Requests one pass. Keep an admitted token in memory for the room join. */
  enter(
    { code, requestID }: RoomAdmissionRequest,
    signal?: AbortSignal,
  ): Promise<RoomAdmissionResponse> {
    if (signal?.aborted)
      return Promise.reject(
        new DOMException('Room entry cancelled', 'AbortError'),
      );
    const response = this.api.post<RoomAdmissionResponse>(
      'askstage/room_enter',
      {
        code,
        requestID,
      },
    );
    return firstValueFrom(
      signal ? response.pipe(takeUntil(fromEvent(signal, 'abort'))) : response,
    );
  }
}
