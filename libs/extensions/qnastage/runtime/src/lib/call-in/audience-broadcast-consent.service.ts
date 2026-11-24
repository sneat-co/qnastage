import { Injectable, Injector, computed, inject, signal } from '@angular/core';
import { RoomCallHub } from '../captions/room-call';
import { QNASTAGE_BROADCAST_CONSENT_SOURCE } from './broadcast-consent-source';
import type { CallInScope } from './call-in-source';

type Consent = 'absent' | 'yes' | 'withdrawn';
type Cleanup = 'complete' | 'not_needed' | 'pending' | 'superseded' | 'unknown';

interface Session {
  readonly scope: CallInScope;
  readonly abort: AbortController;
  hostEvidenceRevision: number;
}

interface Withdrawal {
  readonly scope: CallInScope;
  readonly cleanup: Cleanup;
  readonly earlierOfferUnresolved: boolean;
}

function consentOf(answer: unknown): Consent {
  const consent = (answer as { consent?: unknown })?.consent;
  if (consent !== 'absent' && consent !== 'yes' && consent !== 'withdrawn') {
    throw Error('Invalid broadcast consent response');
  }
  return consent;
}

function withdrawalOf(answer: unknown): {
  consent: 'absent' | 'withdrawn';
  cleanup: Exclude<Cleanup, 'unknown'>;
} {
  const consent = consentOf(answer);
  const cleanup = (answer as { cleanup?: { scope?: unknown; state?: unknown } })
    .cleanup;
  const state = cleanup?.state;
  if (
    consent === 'yes' ||
    cleanup?.scope !== 'current_call_in' ||
    (state !== 'complete' &&
      state !== 'not_needed' &&
      state !== 'pending' &&
      state !== 'superseded')
  ) {
    throw Error('Invalid broadcast withdrawal response');
  }
  return { consent, cleanup: state };
}

@Injectable()
export class AudienceBroadcastConsentService {
  private readonly injector = inject(Injector);
  private readonly $session = signal<Session | undefined>(undefined);
  private readonly $fenced = signal<Withdrawal | undefined>(undefined);
  private operation?: Promise<void>;
  private confirmedOffer?: { readonly withdrawal: Withdrawal };
  private readonly $mayHaveConsent = signal<CallInScope | undefined>(undefined);
  readonly $consent = signal<Consent | undefined>(undefined);
  private readonly $consentFromWithdrawal = signal(false);
  private readonly $currentWithdrawal = computed(() => {
    const withdrawal = this.$fenced();
    return withdrawal?.scope === this.$session()?.scope
      ? withdrawal
      : undefined;
  });
  readonly $cleanup = computed(() => this.$currentWithdrawal()?.cleanup);
  readonly $earlierOfferUnresolved = computed(
    () => !!this.$currentWithdrawal()?.earlierOfferUnresolved,
  );
  readonly $pointInTimeReceipt = computed(
    () => this.$consentFromWithdrawal() && this.$earlierOfferUnresolved(),
  );
  readonly $busy = signal(false);
  readonly $problem = signal<string | undefined>(undefined);

  open(scope?: CallInScope): void {
    if (this.$session()?.scope === scope) return;
    this.close();
    if (!scope?.current()) return;
    // Holds of another show's request end here (L68).
    this.injector.get(RoomCallHub).useShow(scope.code);
    if (this.$fenced()?.scope !== scope) this.$fenced.set(undefined);
    if (this.$mayHaveConsent() !== scope) this.$mayHaveConsent.set(undefined);
    const session = {
      scope,
      abort: new AbortController(),
      hostEvidenceRevision: 0,
    };
    this.$session.set(session);
    void this.check(scope);
  }

  close(): void {
    this.$session()?.abort.abort();
    this.$session.set(undefined);
    this.$consent.set(undefined);
    this.$consentFromWithdrawal.set(false);
    this.operation = undefined;
    this.confirmedOffer = undefined;
    this.$busy.set(false);
    this.$problem.set(undefined);
  }

  private current(session: Session): boolean {
    return (
      this.$session() === session &&
      session.scope.current() &&
      !session.abort.signal.aborted
    );
  }

  private sessionFor(scope: CallInScope): Session | undefined {
    const session = this.$session();
    return session?.scope === scope && this.current(session)
      ? session
      : undefined;
  }

  canOffer(scope: CallInScope): boolean {
    return (
      !!this.sessionFor(scope) &&
      this.$consent() !== undefined &&
      (this.$fenced()?.scope !== scope || this.$consent() !== 'yes')
    );
  }

  canEnter(scope: CallInScope): boolean {
    return (
      !!this.sessionFor(scope) &&
      this.$fenced()?.scope !== scope &&
      this.$consent() === 'yes'
    );
  }

  /** A verified current host status can supply evidence for withdrawal. */
  notePossibleConsent(scope: CallInScope): void {
    const session = this.sessionFor(scope);
    if (!session) return;
    session.hostEvidenceRevision++;
    this.$mayHaveConsent.set(scope);
  }

  blocksBackstage(scope: CallInScope): boolean {
    const consent = this.$consent();
    return (
      this.$fenced()?.scope === scope &&
      (this.$pointInTimeReceipt() ||
        this.$mayHaveConsent() === scope ||
        (consent !== 'absent' && consent !== 'withdrawn'))
    );
  }

  canWithdraw(scope: CallInScope, unresolvedOffer: boolean): boolean {
    const cleanup = this.$cleanup();
    return (
      !!this.sessionFor(scope) &&
      !this.$busy() &&
      (unresolvedOffer ||
        this.$mayHaveConsent() === scope ||
        this.$consent() === 'yes' ||
        (this.$fenced()?.scope === scope &&
          (this.$earlierOfferUnresolved() ||
            cleanup === 'pending' ||
            cleanup === 'superseded' ||
            cleanup === 'unknown')))
    );
  }

  check(scope: CallInScope): Promise<void> {
    return this.run(scope, async (session) => {
      const offer = this.confirmedOffer;
      const hostEvidenceAtStart = session.hostEvidenceRevision;
      try {
        const consent = await this.read(session);
        if (!this.current(session)) return;
        // The own read can overlap a host-status read on dashboard entry.
        if (
          consent !== 'yes' &&
          session.hostEvidenceRevision !== hostEvidenceAtStart
        )
          return;
        this.$consentFromWithdrawal.set(false);
        this.$consent.set(consent);
        this.$mayHaveConsent.set(consent === 'yes' ? scope : undefined);
        // Saved after all: the camera and microphone hold can end.
        if (consent !== 'yes')
          this.injector.get(RoomCallHub).releaseMedia(scope.code, 'withdrawal');
        if (offer && this.confirmedOffer === offer) {
          this.confirmedOffer = undefined;
          if (consent === 'yes' && this.$fenced() === offer.withdrawal) {
            this.$fenced.set(undefined);
          }
        }
      } catch {
        if (!this.current(session)) return;
        this.$consent.set(undefined);
        this.$problem.set('Could not check your broadcast consent.');
      }
    });
  }

  async confirmOffer(scope: CallInScope): Promise<void> {
    const original = this.sessionFor(scope);
    const withdrawal = this.$fenced();
    if (!original) return;
    await this.operation;
    if (!this.current(original) || this.$fenced() !== withdrawal) return;
    // An exact Offer permits explicit withdrawal while consent is unknown.
    this.$mayHaveConsent.set(scope);
    // Offering again is the person's own choice to be seen and heard.
    this.injector.get(RoomCallHub).releaseMedia(scope.code, 'withdrawal');
    // A plain status check can confirm a matched explicit Offer after a
    // read failure; it cannot lift a withdrawal fence by itself.
    if (withdrawal) this.confirmedOffer = { withdrawal };
    await this.check(scope);
  }

  withdraw(
    scope: CallInScope,
    unresolvedOffer: boolean,
    release: () => void,
  ): Promise<void> {
    if (!this.canWithdraw(scope, unresolvedOffer)) return Promise.resolve();
    // Narrow first (L68): camera and microphone go off in the call BEFORE
    // the request, and stay off until the server confirms it.
    const media = this.injector.get(RoomCallHub);
    media.holdMediaOff(scope.code, 'withdrawal');
    return this.run(scope, async (session) => {
      const earlierOfferUnresolved =
        unresolvedOffer || this.$earlierOfferUnresolved();
      this.confirmedOffer = undefined;
      this.$mayHaveConsent.set(undefined);
      const withdrawal = { scope, earlierOfferUnresolved };
      this.$fenced.set({ ...withdrawal, cleanup: 'unknown' });
      this.$consentFromWithdrawal.set(false);
      this.$consent.set(undefined);
      release();
      if (!this.current(session)) return;
      try {
        const answer = withdrawalOf(
          await this.injector
            .get(QNASTAGE_BROADCAST_CONSENT_SOURCE)
            .withdraw(scope.code, session.abort.signal),
        );
        if (!this.current(session)) return;
        this.$consentFromWithdrawal.set(true);
        this.$consent.set(answer.consent);
        this.$fenced.set({ ...withdrawal, cleanup: answer.cleanup });
        media.releaseMedia(scope.code, 'withdrawal');
      } catch {
        if (!this.current(session)) return;
        this.$problem.set(
          'Could not confirm that withdrawal was saved. Your camera and microphone stay off. Check your consent or retry withdrawal.',
        );
      }
    });
  }

  private async read(session: Session): Promise<Consent> {
    const answer = await this.injector
      .get(QNASTAGE_BROADCAST_CONSENT_SOURCE)
      .read(session.scope.code, session.abort.signal);
    if (!this.current(session))
      throw new DOMException('Consent request cancelled', 'AbortError');
    return consentOf(answer);
  }

  private run(
    scope: CallInScope,
    task: (session: Session) => Promise<void>,
  ): Promise<void> {
    const session = this.sessionFor(scope);
    if (!session || this.$busy()) return Promise.resolve();
    this.$busy.set(true);
    this.$problem.set(undefined);
    const operation = task(session).finally(() => {
      if (this.current(session)) this.$busy.set(false);
      if (this.operation === operation) this.operation = undefined;
    });
    if (this.current(session)) this.operation = operation;
    return operation;
  }
}
