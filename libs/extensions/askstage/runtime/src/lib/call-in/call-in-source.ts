import { HttpParams } from '@angular/common/http';
import { Injectable, InjectionToken, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, type Observable, takeUntil } from 'rxjs';

export interface CallInConsent {
  readonly wording: string;
  readonly text: string;
}

// A host must supply approved display text and the matching server wording ID.
// The product currently supplies neither.
export const ASKSTAGE_CALL_IN_CONSENT = new InjectionToken<CallInConsent>(
  'ASKSTAGE_CALL_IN_CONSENT',
);

export function readCallInConsent(): CallInConsent | undefined {
  const consent = inject(ASKSTAGE_CALL_IN_CONSENT, { optional: true });
  return consent &&
    consent.text.trim() &&
    /^[A-Za-z0-9_-]{1,128}$/.test(consent.wording) &&
    consent.wording.trim() === consent.wording
    ? consent
    : undefined;
}

export interface CallInScope {
  readonly code: string;
  current(): boolean;
}

export interface OfferCallInBody {
  readonly code: string;
  readonly questionID: string;
  readonly requestID: string;
  readonly wording: string;
}

export interface CallInStatus {
  readonly questionID: string;
  readonly requestID: string;
  readonly state: 'requested' | 'prompted' | 'accepted';
  readonly eligible: boolean;
}

export interface CallInOffer extends CallInStatus {
  readonly text: string;
  readonly name: string;
}

export interface CallInOffersPage {
  readonly offers: readonly CallInOffer[];
  readonly next?: string;
}

export interface CallInSource {
  offer(body: OfferCallInBody, signal: AbortSignal): Promise<CallInStatus>;
  own(
    code: string,
    signal: AbortSignal,
  ): Promise<{ readonly callIn: CallInStatus | null }>;
  offers(
    code: string,
    after: string | undefined,
    signal: AbortSignal,
  ): Promise<CallInOffersPage>;
}

export const ASKSTAGE_CALL_IN_SOURCE = new InjectionToken<CallInSource>(
  'ASKSTAGE_CALL_IN_SOURCE',
  { providedIn: 'root', factory: () => inject(SneatCallInSource) },
);

@Injectable({ providedIn: 'root' })
export class SneatCallInSource implements CallInSource {
  private readonly api = inject(SneatApiService);

  offer(
    { code, questionID, requestID, wording }: OfferCallInBody,
    signal: AbortSignal,
  ): Promise<CallInStatus> {
    return this.result(
      () =>
        this.api.post<CallInStatus>('askstage/offer_call_in', {
          code,
          questionID,
          requestID,
          wording,
        }),
      signal,
    );
  }

  own(code: string, signal: AbortSignal) {
    return this.result(
      () =>
        this.api.get<{ readonly callIn: CallInStatus | null }>(
          'askstage/my_call_in',
          new HttpParams().set('code', code),
        ),
      signal,
    );
  }

  offers(code: string, after: string | undefined, signal: AbortSignal) {
    const params =
      after === undefined
        ? new HttpParams()
        : new HttpParams().set('after', after);
    return this.result(
      () =>
        this.api.get<CallInOffersPage>(
          `askstage/host/${encodeURIComponent(code)}/call_in_offers`,
          params,
        ),
      signal,
    );
  }

  private result<T>(
    response: () => Observable<T>,
    signal: AbortSignal,
  ): Promise<T> {
    if (signal.aborted)
      return Promise.reject(
        new DOMException('Call-in request cancelled', 'AbortError'),
      );
    return firstValueFrom(
      response().pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }
}
