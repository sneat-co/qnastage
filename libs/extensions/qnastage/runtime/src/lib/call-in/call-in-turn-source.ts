import { HttpParams } from '@angular/common/http';
import { Injectable, InjectionToken, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil } from 'rxjs';
import type { CallInPromptBody, PromptAudience } from './call-in-prompt-source';

export interface CallInTurn {
  readonly questionID: string;
  readonly promptID: string;
  readonly endsAt: string;
  readonly expired: boolean;
}

export interface CallInTurnAnswer {
  readonly serverTime: string;
  readonly stageRev: number;
  readonly turn: CallInTurn | null;
  readonly rolesCleanupPending?: true;
}

export type CallInTurnAction = 'accept' | 'stop' | 'leave';

export interface CallInTurnSource {
  read(
    audience: PromptAudience,
    code: string,
    signal: AbortSignal,
  ): Promise<CallInTurnAnswer>;
  send(
    action: CallInTurnAction,
    body: CallInPromptBody,
    signal: AbortSignal,
  ): Promise<CallInTurnAnswer>;
}

export const QNASTAGE_CALL_IN_TURN_SOURCE =
  new InjectionToken<CallInTurnSource>('QNASTAGE_CALL_IN_TURN_SOURCE', {
    providedIn: 'root',
    factory: () => inject(SneatCallInTurnSource),
  });

@Injectable({ providedIn: 'root' })
export class SneatCallInTurnSource implements CallInTurnSource {
  private readonly api = inject(SneatApiService);

  async read(audience: PromptAudience, code: string, signal: AbortSignal) {
    signal.throwIfAborted();
    const path =
      audience === 'host'
        ? `qnastage/host/${encodeURIComponent(code)}/call_in_turn`
        : 'qnastage/my_call_in_turn';
    const params =
      audience === 'host'
        ? new HttpParams()
        : new HttpParams().set('code', code);
    return firstValueFrom(
      this.api
        .get<CallInTurnAnswer>(path, params)
        .pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }

  async send(
    action: CallInTurnAction,
    { code, questionID, promptID, rev }: CallInPromptBody,
    signal: AbortSignal,
  ) {
    signal.throwIfAborted();
    return firstValueFrom(
      this.api
        .post<CallInTurnAnswer>(`qnastage/${action}_call_in`, {
          code,
          questionID,
          promptID,
          rev,
        })
        .pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }
}
