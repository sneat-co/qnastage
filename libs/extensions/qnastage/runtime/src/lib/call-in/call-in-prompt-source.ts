import { HttpParams } from '@angular/common/http';
import { Injectable, InjectionToken, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, type Observable, takeUntil } from 'rxjs';

export type PromptAudience = 'host' | 'caller';

export interface CallInPrompt {
  readonly questionID: string;
  readonly promptID: string;
  readonly expiresAt: string;
  readonly extended: boolean;
  readonly expired: boolean;
}

export interface CallInPromptAnswer {
  readonly serverTime: string;
  readonly stageRev: number;
  readonly prompt: CallInPrompt | null;
}

export interface CallInPromptBody {
  readonly code: string;
  readonly questionID: string;
  readonly promptID: string;
  readonly rev: number;
}

export interface CallInPromptSource {
  read(
    audience: PromptAudience,
    code: string,
    signal: AbortSignal,
  ): Promise<CallInPromptAnswer>;
  send(
    audience: PromptAudience,
    body: CallInPromptBody,
    signal: AbortSignal,
  ): Promise<CallInPromptAnswer>;
}

export const QNASTAGE_CALL_IN_PROMPT_SOURCE =
  new InjectionToken<CallInPromptSource>('QNASTAGE_CALL_IN_PROMPT_SOURCE', {
    providedIn: 'root',
    factory: () => inject(SneatCallInPromptSource),
  });

@Injectable({ providedIn: 'root' })
export class SneatCallInPromptSource implements CallInPromptSource {
  private readonly api = inject(SneatApiService);

  read(audience: PromptAudience, code: string, signal: AbortSignal) {
    const path =
      audience === 'host'
        ? `qnastage/host/${encodeURIComponent(code)}/call_in_prompt`
        : 'qnastage/my_call_in_prompt';
    const params =
      audience === 'host'
        ? new HttpParams()
        : new HttpParams().set('code', code);
    return this.response(
      () => this.api.get<CallInPromptAnswer>(path, params),
      signal,
    );
  }

  send(
    audience: PromptAudience,
    { code, questionID, promptID, rev }: CallInPromptBody,
    signal: AbortSignal,
  ) {
    const path =
      audience === 'host'
        ? 'qnastage/prompt_call_in'
        : 'qnastage/extend_call_in_prompt';
    return this.response(
      () =>
        this.api.post<CallInPromptAnswer>(path, {
          code,
          questionID,
          promptID,
          rev,
        }),
      signal,
    );
  }

  private response(
    request: () => Observable<CallInPromptAnswer>,
    signal: AbortSignal,
  ) {
    if (signal.aborted)
      return Promise.reject(
        new DOMException('Call-in request cancelled', 'AbortError'),
      );
    return firstValueFrom(
      request().pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }
}
