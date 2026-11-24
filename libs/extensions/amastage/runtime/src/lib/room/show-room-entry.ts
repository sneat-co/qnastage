import { HttpErrorResponse } from '@angular/common/http';
import { errorCode, errorText } from '../api-errors';
import {
  MeetingEntryError,
  type IMeetingRoomEntry,
} from '@sneat/extension-meetingus-ui';
import type { SneatRoomAdmissionSource } from './room-admission-source';

export const NOT_A_VIEWER = 'This show is private.';
const NOT_OPENED = 'The host hasn’t opened this demo room yet.';

/** One identity/show's callback; panel reopen retains only the retry deadline. */
export function createShowRoomEntry(
  source: Pick<SneatRoomAdmissionSource, 'enter'>,
  code: string,
  isCurrent?: () => boolean,
  retry = { at: 0 },
  /** A viewer's entry: a refusal means the person is not an invited viewer. */
  viewer = false,
  /** Called when a free demo's room is refused for a full pool or a spent account. */
  onDemoRefused?: () => void,
): (signal: AbortSignal) => Promise<IMeetingRoomEntry> {
  return async (signal) => {
    checkActive(signal, isCurrent);
    if (retry.at > Date.now()) await wait(retry.at - Date.now(), signal);
    checkActive(signal, isCurrent);
    let pass;
    try {
      pass = await source.enter(
        { code, requestID: crypto.randomUUID() },
        signal,
      );
    } catch (error) {
      checkActive(signal, isCurrent);
      const status = error instanceof HttpErrorResponse ? error.status : 0;
      // A free demo's slot is taken when the host first enters: the host's
      // refusals name the next free time; a guest's names the closed room.
      const code = errorCode(error);
      if (code === 'demo_pool_full' || code === 'demo_account_used')
        onDemoRefused?.();
      if (
        code === 'demo_pool_full' ||
        code === 'demo_account_used' ||
        code === 'room_not_open'
      )
        throw new MeetingEntryError(
          'entry-refused',
          errorText(error, NOT_OPENED),
          false,
        );
      throw new MeetingEntryError(
        status === 401 || status === 403 || status === 404
          ? 'entry-refused'
          : 'provider-unavailable',
        status === 401
          ? 'Sign in before joining the video room.'
          : viewer && (status === 403 || status === 404)
            ? NOT_A_VIEWER
            : 'The video room is not available to you right now. Return to the dashboard or try again later.',
        status !== 401 && status !== 403 && status !== 404,
      );
    }
    checkActive(signal, isCurrent);
    // This boundary consumes JSON, not trusted TypeScript values. Never echo
    // errors/refusal strings: a provider error can contain the credential.
    if (
      pass?.outcome === 'admitted' &&
      !('reason' in pass) &&
      !('retryAfter' in pass) &&
      typeof pass.token === 'string' &&
      pass.token &&
      typeof pass.roomURL === 'string' &&
      pass.roomURL &&
      typeof pass.expiresAt === 'string' &&
      Date.parse(pass.expiresAt) > Date.now()
    ) {
      retry.at = 0;
      return { credential: pass.token, roomUrl: pass.roomURL };
    }
    if (
      pass?.outcome === 'pending' &&
      !('token' in pass) &&
      !('roomURL' in pass) &&
      !('expiresAt' in pass) &&
      !('reason' in pass)
    ) {
      const seconds = pass.retryAfter === undefined ? 1 : pass.retryAfter;
      // The existing server contract bounds pending waits to sixty seconds.
      if (Number.isInteger(seconds) && seconds >= 0 && seconds <= 60) {
        retry.at = Date.now() + Math.max(1, seconds) * 1000;
        throw new MeetingEntryError(
          'entry-refused',
          'Room entry is still pending. Try again shortly.',
          true,
        );
      }
    }
    if (
      pass?.outcome === 'refused' &&
      typeof pass.reason === 'string' &&
      pass.reason !== '' &&
      new TextEncoder().encode(pass.reason).length <= 64 &&
      !('token' in pass) &&
      !('roomURL' in pass) &&
      !('expiresAt' in pass) &&
      !('retryAfter' in pass)
    ) {
      const message =
        pass.reason === 'ended' || pass.reason === 'cancelled'
          ? 'This show is over. Return to the dashboard.'
          : viewer
            ? NOT_A_VIEWER
            : 'You cannot enter this video room. Return to the dashboard.';
      throw new MeetingEntryError('entry-refused', message, false);
    }
    throw new MeetingEntryError(
      'provider-unavailable',
      'We could not obtain a current room pass. Try again.',
      true,
    );
  };
}

function checkActive(signal: AbortSignal, isCurrent?: () => boolean): void {
  if (signal.aborted || isCurrent?.() === false)
    throw new DOMException('Room entry cancelled', 'AbortError');
}

function wait(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', abort);
      resolve();
    }, ms);
    function abort() {
      clearTimeout(timer);
      signal.removeEventListener('abort', abort);
      reject(new DOMException('Room entry cancelled', 'AbortError'));
    }
    signal.addEventListener('abort', abort, { once: true });
  });
}
