import { DOCUMENT } from '@angular/common';
import {
  Injectable,
  type OnDestroy,
  computed,
  inject,
  signal,
} from '@angular/core';
import { errorCode, errorText } from '../api-errors';
import { RoomCallHub } from '../captions/room-call';
import type { CallInPromptBody, PromptAudience } from './call-in-prompt-source';
import type { CallInScope } from './call-in-source';
import {
  QNASTAGE_CALL_IN_TURN_SOURCE,
  type CallInTurn,
  type CallInTurnAction,
  type CallInTurnAnswer,
} from './call-in-turn-source';

interface Session {
  readonly scope: CallInScope;
  readonly audience: PromptAudience;
  readonly questionID?: string;
}

interface Snapshot {
  readonly answer: CallInTurnAnswer;
  readonly endAfter?: number;
}

interface PendingAction {
  readonly action: CallInTurnAction;
  readonly body: CallInPromptBody;
  readonly state: 'uncertain' | 'cleanup';
}

const POLL_MS = 5000;
const REQUEST_MS = 12000;

function sameIdentity(
  turn: CallInTurn | null | undefined,
  body: CallInPromptBody,
): boolean {
  return (
    turn?.promptID === body.promptID && turn.questionID === body.questionID
  );
}

function sameRequest(a: CallInPromptBody, b: CallInPromptBody): boolean {
  return (
    a.code === b.code &&
    a.questionID === b.questionID &&
    a.promptID === b.promptID &&
    a.rev === b.rev
  );
}

function validated(answer: CallInTurnAnswer): Snapshot {
  const at =
    typeof answer?.serverTime === 'string'
      ? Date.parse(answer.serverTime)
      : NaN;
  if (
    !Number.isFinite(at) ||
    !Number.isSafeInteger(answer?.stageRev) ||
    answer.stageRev < 0
  ) {
    throw Error('Invalid call-in stage');
  }
  const { turn, rolesCleanupPending } = answer;
  if (
    turn === null &&
    (rolesCleanupPending === undefined || rolesCleanupPending === true)
  )
    return { answer };
  const deadline =
    typeof turn?.endsAt === 'string' ? Date.parse(turn.endsAt) : NaN;
  if (
    !turn ||
    rolesCleanupPending !== undefined ||
    !Number.isFinite(deadline) ||
    typeof turn.questionID !== 'string' ||
    !turn.questionID ||
    typeof turn.promptID !== 'string' ||
    !turn.promptID ||
    typeof turn.expired !== 'boolean' ||
    (deadline !== at && turn.expired !== deadline < at)
  ) {
    throw Error('Invalid call-in turn');
  }
  return { answer, endAfter: performance.now() + (deadline - at) };
}

@Injectable()
export class CallInTurnService implements OnDestroy {
  private readonly source = inject(QNASTAGE_CALL_IN_TURN_SOURCE);
  private readonly document = inject(DOCUMENT);
  private readonly media = inject(RoomCallHub);
  private session?: Session;
  /** The last recorded answer had a turn (survives a failed read, L68). */
  private onTurn = false;
  private running?: AbortController;
  private poll?: ReturnType<typeof setTimeout>;
  private ticker?: ReturnType<typeof setInterval>;
  private readonly $snapshot = signal<Snapshot | undefined>(undefined);
  private readonly $now = signal(0);
  readonly $turn = computed(() => this.$snapshot()?.answer.turn);
  readonly $revision = computed(() => this.$snapshot()?.answer.stageRev);
  readonly $activeTurn = computed(() => this.activeTurn(this.$now()));
  readonly $busy = signal(false);
  readonly $error = signal<string | undefined>(undefined);
  readonly $notice = signal<string | undefined>(undefined);
  private readonly $pending = signal<PendingAction | undefined>(undefined);
  readonly $cleanupPending = computed(
    () => this.$pending()?.state === 'cleanup',
  );
  readonly $acceptPending = computed(
    () => this.$pending()?.action === 'accept',
  );
  readonly $endPending = computed(() => {
    const pending = this.$pending();
    return !!pending && pending.action !== 'accept';
  });
  readonly $endRequest = computed(() => {
    const pending = this.$pending();
    if (pending) return pending.action === 'accept' ? undefined : pending.body;
    const turn = this.$turn();
    const rev = this.$revision();
    const code = this.session?.scope.code;
    if (!turn || rev === undefined || !code) return undefined;
    return { code, questionID: turn.questionID, promptID: turn.promptID, rev };
  });

  open(
    scope: CallInScope,
    audience: PromptAudience,
    questionID?: string,
  ): void {
    this.close();
    this.onTurn = false;
    this.session = { scope, audience, questionID };
    // Holds of another show's request end here (L68).
    this.media.useShow(scope.code);
    this.document.addEventListener('visibilitychange', this.visibilityChanged);
    this.visibilityChanged();
  }

  close(): void {
    this.document.removeEventListener(
      'visibilitychange',
      this.visibilityChanged,
    );
    this.session = undefined;
    this.suspend();
    this.$pending.set(undefined);
    this.$notice.set(undefined);
    this.$error.set(undefined);
  }

  ngOnDestroy(): void {
    this.close();
  }

  private readonly visibilityChanged = () => {
    if (this.document.visibilityState === 'hidden') {
      this.suspend();
    } else if (this.ticker === undefined && this.session?.scope.current()) {
      this.ticker = setInterval(() => this.$now.set(performance.now()), 250);
      void this.refresh();
    }
  };

  private suspend(): void {
    clearTimeout(this.poll);
    clearInterval(this.ticker);
    this.ticker = undefined;
    this.running?.abort();
    this.running = undefined;
    this.$busy.set(false);
    this.$snapshot.set(undefined);
  }

  private current(session: Session, operation?: AbortController): boolean {
    return (
      this.session === session &&
      session.scope.current() &&
      this.document.visibilityState !== 'hidden' &&
      (!operation || this.running === operation)
    );
  }

  private activeTurn(now: number): CallInTurn | undefined {
    const value = this.$snapshot();
    const turn = value?.answer.turn;
    return turn &&
      !turn.expired &&
      value?.endAfter !== undefined &&
      now < value.endAfter
      ? turn
      : undefined;
  }

  entryAllowed(questionID: string, promptID: string): boolean {
    const turn = this.activeTurn(performance.now());
    const session = this.session;
    return (
      !!session &&
      session.audience === 'caller' &&
      this.current(session) &&
      turn?.questionID === questionID &&
      turn.promptID === promptID &&
      this.$pending()?.action !== 'leave'
    );
  }

  canAccept(body: CallInPromptBody): boolean {
    const session = this.session;
    const pending = this.$pending();
    return (
      session?.audience === 'caller' &&
      this.current(session) &&
      body.code === session.scope.code &&
      body.questionID === session.questionID &&
      !this.$busy() &&
      this.$revision() === body.rev &&
      this.$turn() === null &&
      (!pending ||
        (pending.action === 'accept' && sameRequest(pending.body, body)))
    );
  }

  accept(
    body: CallInPromptBody,
    currentPrompt: () => CallInPromptBody | undefined,
  ): Promise<boolean> {
    if (!this.canAccept(body)) return Promise.resolve(false);
    return this.change('accept', body, () => {
      const current = currentPrompt();
      return !!current && sameRequest(body, current);
    });
  }

  end(expected: CallInPromptBody): Promise<boolean> {
    const session = this.session;
    const body = this.$endRequest();
    if (
      !session ||
      !this.current(session) ||
      this.$busy() ||
      this.$revision() === undefined ||
      !body ||
      !sameRequest(body, expected)
    )
      return Promise.resolve(false);
    const action = session.audience === 'host' ? 'stop' : 'leave';
    return this.change(action, expected);
  }

  refresh(): Promise<boolean> {
    return this.run((session, operation) => this.read(session, operation));
  }

  private async run(
    task: (session: Session, operation: AbortController) => Promise<boolean>,
  ): Promise<boolean> {
    const session = this.session;
    if (!session || !this.current(session) || this.running) return false;
    clearTimeout(this.poll);
    const operation = new AbortController();
    this.running = operation;
    this.$busy.set(true);
    const timeout = setTimeout(() => operation.abort(), REQUEST_MS);
    try {
      return await task(session, operation);
    } finally {
      clearTimeout(timeout);
      if (this.current(session, operation)) {
        this.running = undefined;
        this.$busy.set(false);
        this.poll = setTimeout(() => void this.refresh(), POLL_MS);
      }
    }
  }

  private record(snapshot: Snapshot): void {
    this.onTurn = !!snapshot.answer.turn;
    this.$snapshot.set(snapshot);
    this.$now.set(performance.now());
    this.$error.set(undefined);
  }

  private fail(session: Session, error: unknown, fallback: string): void {
    this.$snapshot.set(undefined);
    const callerDenied =
      session.audience === 'caller' && errorCode(error) === 'forbidden';
    this.$error.set(
      callerDenied
        ? 'Call-in access is no longer available to you.'
        : errorText(error, fallback),
    );
  }

  private async read(
    session: Session,
    operation: AbortController,
  ): Promise<boolean> {
    try {
      const answer = await this.source.read(
        session.audience,
        session.scope.code,
        operation.signal,
      );
      if (!this.current(session, operation)) return false;
      operation.signal.throwIfAborted();
      const snapshot = validated(answer);
      if (
        answer.rolesCleanupPending !== undefined ||
        (session.audience === 'caller' &&
          answer.turn &&
          answer.turn.questionID !== session.questionID)
      ) {
        throw Error('Unexpected private call-in status');
      }
      // Not this.$snapshot(): a failed read in between clears it, and the
      // reaction must not be lost to one network blip.
      const before = this.onTurn;
      this.record(snapshot);
      // The host ended the caller's turn (off stage): camera and microphone
      // go off in the call at once, before the room closes (L68).
      if (session.audience === 'caller' && before && !answer.turn)
        this.media.mediaOff();
      // Off the turn, confirmed by a read: a failed leave's hold can end.
      if (session.audience === 'caller' && !answer.turn)
        this.media.releaseMedia(session.scope.code, 'leave');
      this.reconcile(answer);
      return true;
    } catch (error) {
      if (this.current(session, operation))
        this.fail(session, error, 'Could not check the current call-in turn.');
      return false;
    }
  }

  private reconcile(answer: CallInTurnAnswer): void {
    const pending = this.$pending();
    if (!pending) return;
    const { turn, stageRev } = answer;
    if (pending.state === 'cleanup') {
      if (turn !== null || stageRev !== pending.body.rev) {
        this.$pending.set(undefined);
        this.$notice.set(
          'The stage changed before role cleanup could be confirmed.',
        );
      }
      return;
    }
    if (
      stageRev !== pending.body.rev ||
      (pending.action === 'accept'
        ? turn !== null
        : !sameIdentity(turn, pending.body))
    ) {
      this.$pending.set(undefined);
    }
  }

  private change(
    action: CallInTurnAction,
    body: CallInPromptBody,
    eligible = () => true,
  ): Promise<boolean> {
    return this.run(async (session, operation) => {
      const previous = this.$pending();
      if (
        previous &&
        (!(await this.read(session, operation)) || this.$pending() !== previous)
      )
        return false;
      if (!this.current(session, operation) || !eligible()) return false;
      const current = this.$snapshot()?.answer;
      if (
        current?.stageRev !== body.rev ||
        (action === 'accept' || previous?.state === 'cleanup'
          ? current.turn !== null
          : !sameIdentity(current.turn, body))
      )
        return false;
      this.$pending.set(previous ?? { action, body, state: 'uncertain' });
      this.$notice.set(undefined);
      // Narrow first (L68): a caller leaving the stage turns camera and
      // microphone off in the call BEFORE the request; they stay off until
      // it is confirmed.
      const leaving = action === 'leave';
      if (leaving) this.media.holdMediaOff(session.scope.code, 'leave');
      try {
        const answer = await this.source.send(action, body, operation.signal);
        if (!this.current(session, operation)) return false;
        operation.signal.throwIfAborted();
        const snapshot = validated(answer);
        if (
          answer.stageRev < body.rev ||
          (action === 'accept'
            ? !answer.rolesCleanupPending && !sameIdentity(answer.turn, body)
            : answer.turn !== null)
        )
          throw Error('Unexpected call-in action response');
        this.record(snapshot);
        this.$pending.set(undefined);
        if (leaving) this.media.releaseMedia(session.scope.code, 'leave');
        if (answer.rolesCleanupPending) {
          if (action !== 'accept') {
            this.$pending.set({
              action,
              body: { ...body, rev: answer.stageRev },
              state: 'cleanup',
            });
          }
          this.$notice.set(
            action === 'accept'
              ? 'The previous turn ended. Its role cleanup is still pending. Check your invitation before accepting again.'
              : 'The turn ended. Role cleanup is still pending.',
          );
        } else if (action !== 'accept') {
          this.$notice.set('The call-in turn ended.');
        }
        return true;
      } catch (error) {
        if (this.current(session, operation)) {
          const code = errorCode(error);
          const status = (error as { status?: number })?.status;
          const unavailable = status === 503 && code === 'unavailable';
          if (
            (code &&
              code !== 'try_again' &&
              code !== 'too_fast' &&
              !unavailable) ||
            (status !== undefined &&
              status >= 400 &&
              status < 500 &&
              status !== 408 &&
              status !== 429)
          ) {
            this.$pending.set(undefined);
            if (previous?.state === 'cleanup')
              this.$notice.set('Role cleanup could not be confirmed.');
          } else if (previous?.state === 'cleanup') {
            this.$notice.set(
              'The turn ended. Role cleanup could not be confirmed.',
            );
          }
          this.fail(
            session,
            error,
            'Could not confirm the call-in action. Check the current turn before trying again.',
          );
          if (leaving)
            this.$error.update(
              (e) =>
                `${e} Your camera and microphone stay off until leaving is confirmed.`,
            );
        }
        return false;
      }
    });
  }
}
