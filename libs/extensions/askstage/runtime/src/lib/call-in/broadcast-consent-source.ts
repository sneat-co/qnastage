import { HttpParams } from '@angular/common/http';
import { Injectable, InjectionToken, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil, timeout } from 'rxjs';

const REQUEST_MS = 12000;

export interface BroadcastConsentSource {
  read(code: string, signal: AbortSignal): Promise<unknown>;
  withdraw(code: string, signal: AbortSignal): Promise<unknown>;
}

export const ASKSTAGE_BROADCAST_CONSENT_SOURCE =
  new InjectionToken<BroadcastConsentSource>(
    'ASKSTAGE_BROADCAST_CONSENT_SOURCE',
    {
      providedIn: 'root',
      factory: () => inject(SneatBroadcastConsentSource),
    },
  );

@Injectable({ providedIn: 'root' })
export class SneatBroadcastConsentSource implements BroadcastConsentSource {
  private readonly api = inject(SneatApiService);

  async read(code: string, signal: AbortSignal): Promise<unknown> {
    signal.throwIfAborted();
    return firstValueFrom(
      this.api
        .get(
          'askstage/my_broadcast_consent',
          new HttpParams().set('code', code),
        )
        .pipe(
          takeUntil(fromEvent(signal, 'abort')),
          timeout({ first: REQUEST_MS }),
        ),
    );
  }

  async withdraw(code: string, signal: AbortSignal): Promise<unknown> {
    signal.throwIfAborted();
    return firstValueFrom(
      this.api
        .post('askstage/withdraw_broadcast_consent', { code })
        .pipe(
          takeUntil(fromEvent(signal, 'abort')),
          timeout({ first: REQUEST_MS }),
        ),
    );
  }
}
