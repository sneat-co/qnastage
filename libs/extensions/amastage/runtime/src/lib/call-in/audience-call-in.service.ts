import { Injectable, inject, signal } from '@angular/core';
import { errorCode, errorText } from '../api-errors';
import {
  AMASTAGE_CALL_IN_SOURCE,
  type CallInScope,
  type CallInStatus,
  readCallInConsent,
} from './call-in-source';

export interface AudienceCallInScope extends CallInScope {
  withdrawn(questionID: string): boolean;
}

interface Session {
  readonly scope: AudienceCallInScope;
  readonly abort: AbortController;
  refreshAfterWithdrawal: boolean;
}

interface Attempt {
  readonly questionID: string;
  readonly requestID: string;
}

const unknownOffer =
  'We could not confirm your offer. Check its status or try again.';
const existingOffer =
  'Showing an existing offer. We could not confirm the request you just sent.';

@Injectable()
export class AudienceCallInService {
  readonly consent = readCallInConsent();
  private readonly source = this.consent
    ? inject(AMASTAGE_CALL_IN_SOURCE)
    : undefined;
  private session?: Session;
  private readonly $submitting = signal(false);
  readonly $status = signal<CallInStatus | null | undefined>(undefined);
  readonly $problem = signal<string | undefined>(undefined);
  readonly $busy = signal(false);
  readonly $confirming = signal<string | undefined>(undefined);
  readonly $retry = signal<Attempt | undefined>(undefined);
  readonly $unsupported = signal(false);

  open(scope: AudienceCallInScope | undefined): void {
    if (this.session?.scope === scope) return;
    this.close();
    if (!scope || !this.source || !scope.current()) return;
    this.session = {
      scope,
      abort: new AbortController(),
      refreshAfterWithdrawal: false,
    };
    void this.check();
  }

  close(): void {
    this.session?.abort.abort();
    this.session = undefined;
    this.$submitting.set(false);
    this.$status.set(undefined);
    this.$problem.set(undefined);
    this.$busy.set(false);
    this.$confirming.set(undefined);
    this.$retry.set(undefined);
    this.$unsupported.set(false);
  }

  private current(session: Session): boolean {
    return this.session === session && session.scope.current();
  }

  acceptedTurnQuestion(scope: AudienceCallInScope): string | undefined {
    const session = this.session,
      status = this.$status();
    return session &&
      session.scope === scope &&
      this.current(session) &&
      status?.state === 'accepted'
      ? status.questionID
      : undefined;
  }

  hasUnresolvedOffer(scope: AudienceCallInScope): boolean {
    const session = this.session;
    return (
      !!session &&
      session.scope === scope &&
      this.current(session) &&
      (this.$submitting() || !!this.$retry())
    );
  }

  canOffer(questionID: string): boolean {
    const retry = this.$retry();
    return (
      !!this.session &&
      this.current(this.session) &&
      !this.session.scope.withdrawn(questionID) &&
      this.$status() === null &&
      !this.$busy() &&
      (!retry || retry.questionID === questionID)
    );
  }

  ask(questionID: string): void {
    if (this.canOffer(questionID) && !this.$retry())
      this.$confirming.set(questionID);
  }

  cancel(): void {
    this.$confirming.set(undefined);
  }

  confirmedWithdrawal(questionID: string): void {
    const session = this.session;
    if (!session || !this.current(session)) return;
    if (this.$confirming() === questionID) this.cancel();
    if (this.$retry()?.questionID === questionID) this.$retry.set(undefined);
    const visible = this.$status();
    if (visible?.questionID === questionID) this.showStatus(session, visible);
    if (this.$busy()) session.refreshAfterWithdrawal = true;
    else void this.check();
  }

  async check(): Promise<boolean> {
    const session = this.session;
    if (!session || !this.current(session) || this.$busy()) return false;
    const attempt = this.$retry();
    this.$busy.set(true);
    try {
      const read = await this.read(session, attempt);
      return read && !!attempt && this.confirmed(session, attempt);
    } finally {
      this.settled(session);
    }
  }

  async submit(questionID: string, approved: () => boolean): Promise<boolean> {
    const session = this.session;
    const retry = this.$retry();
    if (
      !session ||
      !this.canOffer(questionID) ||
      !approved() ||
      (!retry && this.$confirming() !== questionID)
    )
      return false;
    this.cancel();
    this.$busy.set(true);
    const attempt = retry ?? { questionID, requestID: crypto.randomUUID() };
    this.$submitting.set(true);
    try {
      // An explicit retry first checks whether the earlier offer took effect.
      if (retry) {
        if (!(await this.read(session, retry))) return false;
        if (this.$status() !== null) return this.confirmed(session, attempt);
      }
      if (
        !this.current(session) ||
        session.scope.withdrawn(questionID) ||
        !approved()
      )
        return false;
      return await this.send(session, attempt);
    } finally {
      if (this.current(session)) this.$submitting.set(false);
      this.settled(session);
    }
  }

  private confirmed(session: Session, attempt: Attempt): boolean {
    const status = this.$status();
    return (
      this.current(session) &&
      !session.scope.withdrawn(attempt.questionID) &&
      status?.questionID === attempt.questionID &&
      status.requestID === attempt.requestID
    );
  }

  private settled(session: Session): void {
    if (!this.current(session)) return;
    this.$busy.set(false);
    if (session.refreshAfterWithdrawal) {
      session.refreshAfterWithdrawal = false;
      void this.check();
    }
  }

  private showStatus(
    session: Session,
    status: CallInStatus | null,
    attempt?: Attempt,
  ): void {
    // The read may still include a slot for a question whose withdrawal this
    // page confirmed. Keep the slot occupied until the server returns null.
    this.$status.set(
      status && session.scope.withdrawn(status.questionID)
        ? { ...status, eligible: false }
        : status,
    );
    this.$problem.set(
      status &&
        attempt &&
        !session.scope.withdrawn(attempt.questionID) &&
        (status.questionID !== attempt.questionID ||
          status.requestID !== attempt.requestID)
        ? existingOffer
        : undefined,
    );
    if (status) this.$retry.set(undefined);
  }

  private async read(session: Session, attempt?: Attempt): Promise<boolean> {
    if (!this.source) return false;
    try {
      const { callIn } = await this.source.own(
        session.scope.code,
        session.abort.signal,
      );
      if (!this.current(session)) return false;
      this.showStatus(session, callIn, attempt);
      this.$unsupported.set(false);
      return true;
    } catch (error) {
      if (!this.current(session)) return false;
      const code = errorCode(error);
      const http = (error as { status?: number })?.status;
      this.$status.set(undefined);
      this.cancel();
      if (code === 'invalid_state' || code === 'show_ended')
        this.$unsupported.set(true);
      if (
        http === 401 ||
        http === 403 ||
        code === 'unauthenticated' ||
        code === 'forbidden'
      ) {
        this.$retry.set(undefined);
      }
      this.$problem.set(
        errorText(error, 'Call-in status is unavailable. Try again.'),
      );
      return false;
    }
  }

  private async send(session: Session, attempt: Attempt): Promise<boolean> {
    if (!this.source || !this.consent) return false;
    this.$problem.set(undefined);
    try {
      const status = await this.source.offer(
        { code: session.scope.code, ...attempt, wording: this.consent.wording },
        session.abort.signal,
      );
      if (!this.current(session) || session.scope.withdrawn(attempt.questionID))
        return false;
      this.showStatus(session, status, attempt);
      return this.confirmed(session, attempt);
    } catch (error) {
      if (!this.current(session) || session.scope.withdrawn(attempt.questionID))
        return false;
      const code = errorCode(error);
      const http = (error as { status?: number })?.status;
      if (
        http === 401 ||
        http === 403 ||
        code === 'unauthenticated' ||
        code === 'forbidden'
      ) {
        this.$status.set(undefined);
        this.$retry.set(undefined);
        this.$problem.set(errorText(error, 'Call-in access changed.'));
        return false;
      }
      if (code === 'too_fast' || code === 'try_again' || http === 429) {
        this.$retry.set(attempt);
        this.$problem.set(errorText(error, 'Try offering again in a moment.'));
        return false;
      }
      if (
        (code && code !== 'unavailable') ||
        (http !== undefined && http >= 400 && http < 500 && http !== 408)
      ) {
        this.$retry.set(undefined);
        this.$status.set(undefined);
        this.$problem.set(errorText(error, 'This offer could not be sent.'));
        return false;
      }
      this.$retry.set(attempt);
      // Recover by reading only. This never replays the mutation.
      const read = await this.read(session, attempt);
      if (
        read &&
        this.current(session) &&
        !session.scope.withdrawn(attempt.questionID) &&
        this.$status() === null
      )
        this.$problem.set(unknownOffer);
      return read && this.confirmed(session, attempt);
    }
  }
}
