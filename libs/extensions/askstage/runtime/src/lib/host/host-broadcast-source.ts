import { HttpParams } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil, timeout } from 'rxjs';

const REQUEST_MS = 12_000;
const WORDING_ID = /^[A-Za-z0-9_-]{1,128}$/;
const TOKEN = /^hb1-[0-9a-f]{64}$/;

export interface HostBroadcastWording {
  readonly wording: string;
  readonly text: string;
}

export const ASKSTAGE_HOST_BROADCAST_WORDING =
  new InjectionToken<HostBroadcastWording>('ASKSTAGE_HOST_BROADCAST_WORDING');

export function readHostBroadcastWording(): HostBroadcastWording | undefined {
  const copy = inject(ASKSTAGE_HOST_BROADCAST_WORDING, { optional: true });
  return typeof copy?.text === 'string' &&
    copy.text.trim() &&
    typeof copy.wording === 'string' &&
    WORDING_ID.test(copy.wording)
    ? copy
    : undefined;
}

export interface HostBroadcastSelection {
  readonly consent: 'absent' | 'yes' | 'withdrawn';
  readonly selected: boolean;
}

export interface HostBroadcastStatus extends HostBroadcastSelection {
  readonly wording: string;
  readonly token: string;
}

export interface HostBroadcastEnter {
  readonly code: string;
  readonly wording: string;
  readonly token: string;
  readonly affirmative: true;
}

export function hostBroadcastStatus(answer: unknown): HostBroadcastStatus {
  const status = answer as Partial<HostBroadcastStatus> | null;
  if (
    !status ||
    (status.consent !== 'absent' &&
      status.consent !== 'yes' &&
      status.consent !== 'withdrawn') ||
    typeof status.selected !== 'boolean' ||
    typeof status.wording !== 'string' ||
    !WORDING_ID.test(status.wording) ||
    typeof status.token !== 'string' ||
    !TOKEN.test(status.token)
  ) {
    throw Error('Invalid host broadcast status');
  }
  return {
    consent: status.consent,
    selected: status.selected,
    wording: status.wording,
    token: status.token,
  };
}

export function hostBroadcastEntered(answer: unknown): boolean {
  const status = answer as Partial<HostBroadcastSelection> | null;
  return status?.consent === 'yes' && status.selected === true;
}

export interface HostBroadcastSource {
  status(code: string, signal: AbortSignal): Promise<unknown>;
  enter(body: HostBroadcastEnter, signal: AbortSignal): Promise<unknown>;
}

export const ASKSTAGE_HOST_BROADCAST_SOURCE =
  new InjectionToken<HostBroadcastSource>('ASKSTAGE_HOST_BROADCAST_SOURCE', {
    providedIn: 'root',
    factory: () => inject(SneatHostBroadcastSource),
  });

@Injectable({ providedIn: 'root' })
export class SneatHostBroadcastSource implements HostBroadcastSource {
  private readonly api = inject(SneatApiService);

  async status(code: string, signal: AbortSignal): Promise<unknown> {
    signal.throwIfAborted();
    return firstValueFrom(
      this.api
        .get(
          'askstage/host_broadcast_status',
          new HttpParams().set('code', code),
        )
        .pipe(
          takeUntil(fromEvent(signal, 'abort')),
          timeout({ first: REQUEST_MS }),
        ),
    );
  }

  async enter(
    { code, wording, token, affirmative }: HostBroadcastEnter,
    signal: AbortSignal,
  ): Promise<unknown> {
    signal.throwIfAborted();
    if (affirmative !== true)
      throw Error('Host broadcast consent was not confirmed');
    return firstValueFrom(
      this.api
        .post(
          'askstage/host_broadcast_enter',
          {
            code,
            wording,
            token,
            affirmative: true,
          },
          { retryUnauthorizedOnce: false },
        )
        .pipe(
          takeUntil(fromEvent(signal, 'abort')),
          timeout({ first: REQUEST_MS }),
        ),
    );
  }
}
