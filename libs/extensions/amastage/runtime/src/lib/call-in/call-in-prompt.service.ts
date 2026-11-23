import { DOCUMENT } from '@angular/common';
import { Injectable, OnDestroy, computed, inject, signal } from '@angular/core';
import { errorCode, errorText } from '../api-errors';
import type { CallInScope } from './call-in-source';
import {
  AMASTAGE_CALL_IN_PROMPT_SOURCE,
  type CallInPrompt,
  type CallInPromptAnswer,
  type CallInPromptBody,
  type PromptAudience,
} from './call-in-prompt-source';

interface Session {
  readonly scope: CallInScope;
  readonly audience: PromptAudience;
  readonly questionID?: string;
}

interface Attempt {
  readonly questionID: string;
  readonly promptID: string;
}

interface SentAttempt extends Attempt {
  readonly rev: number;
}

interface Snapshot {
  readonly answer: CallInPromptAnswer;
  readonly serverAt: number;
  readonly receivedAt: number;
  readonly expiresAt?: number;
}

const POLL_MS = 5000;
const REQUEST_MS = 12000;

function readSnapshot(answer: CallInPromptAnswer, now: number): Snapshot {
  const serverAt =
    typeof answer?.serverTime === 'string'
      ? Date.parse(answer.serverTime)
      : NaN;
  if (
    !Number.isFinite(serverAt) ||
    !Number.isSafeInteger(answer?.stageRev) ||
    answer.stageRev < 0
  ) {
    throw Error('Invalid stage response');
  }
  const prompt = answer.prompt;
  if (prompt === null) return { answer, serverAt, receivedAt: now };
  const expiresAt =
    typeof prompt?.expiresAt === 'string' ? Date.parse(prompt.expiresAt) : NaN;
  if (
    !Number.isFinite(expiresAt) ||
    typeof prompt.questionID !== 'string' ||
    !prompt.questionID ||
    typeof prompt.promptID !== 'string' ||
    !prompt.promptID ||
    typeof prompt.expired !== 'boolean' ||
    typeof prompt.extended !== 'boolean'
  ) {
    throw Error('Invalid call-in prompt response');
  }
  return { answer, serverAt, receivedAt: now, expiresAt };
}

function matches(prompt: CallInPrompt | null, attempt: Attempt): boolean {
  return (
    prompt?.promptID === attempt.promptID &&
    prompt.questionID === attempt.questionID
  );
}

function promptError(
  session: Session,
  error: unknown,
  fallback: string,
): string {
  if (session.audience === 'caller' && errorCode(error) === 'forbidden') {
    return 'This call-in invitation is no longer available to you.';
  }
  return errorText(error, fallback);
}

@Injectable()
export class CallInPromptService implements OnDestroy {
  private readonly source = inject(AMASTAGE_CALL_IN_PROMPT_SOURCE);
  private readonly document = inject(DOCUMENT);
  private session?: Session;
  private running?: AbortController;
  private poll?: ReturnType<typeof setTimeout>;
  private ticker?: ReturnType<typeof setInterval>;
  private readonly $snapshot = signal<Snapshot | undefined>(undefined);
  private readonly $now = signal(0);
  readonly $stageRevision = computed(() => this.$snapshot()?.answer.stageRev);
  readonly $prompt = computed(() => this.$snapshot()?.answer.prompt);
  readonly $busy = signal(false);
  readonly $problem = signal<string | undefined>(undefined);
  readonly $retry = signal<SentAttempt | undefined>(undefined);
  readonly $remaining = computed(() => {
    const difference = this.deadlineDifference();
    return difference === undefined
      ? undefined
      : Math.ceil(Math.max(0, difference) / 1000);
  });
  readonly $expired = computed(() => {
    const prompt = this.$prompt();
    const difference = this.deadlineDifference();
    return (
      !!prompt &&
      (prompt.expired || (difference !== undefined && difference < 0))
    );
  });
  readonly $canExtend = computed(() => {
    const prompt = this.$prompt();
    return !!prompt && !this.$expired() && !prompt.extended && !this.$busy();
  });

  open(
    scope: CallInScope,
    audience: PromptAudience,
    questionID?: string,
  ): void {
    this.close();
    this.session = { scope, audience, questionID };
    this.document.addEventListener('visibilitychange', this.visibilityChanged);
    this.visibilityChanged();
  }

  close(): void {
    this.document.removeEventListener(
      'visibilitychange',
      this.visibilityChanged,
    );
    this.session = undefined;
    this.stop();
    this.$retry.set(undefined);
    this.$problem.set(undefined);
  }

  ngOnDestroy(): void {
    this.close();
  }

  private readonly visibilityChanged = () => {
    if (this.document.visibilityState === 'hidden') {
      this.stop();
      return;
    }
    if (this.ticker === undefined && this.session?.scope.current()) {
      this.ticker = setInterval(() => this.$now.set(performance.now()), 250);
      void this.refresh();
    }
  };

  private stop(): void {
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

  private deadlineDifference(now = this.$now()): number | undefined {
    const value = this.$snapshot();
    if (value?.expiresAt === undefined) return undefined;
    return (
      value.expiresAt - value.serverAt - Math.max(0, now - value.receivedAt)
    );
  }

  canInvite(questionID: string): boolean {
    const session = this.session;
    const retry = this.$retry();
    const snapshot = this.$snapshot();
    const prompt = snapshot?.answer.prompt;
    return (
      session?.audience === 'host' &&
      this.current(session) &&
      !this.$busy() &&
      !!snapshot &&
      (prompt === null || prompt?.expired === true) &&
      (!retry || retry.questionID === questionID)
    );
  }

  refresh(): Promise<void> {
    return this.run(async (session, operation) => {
      await this.read(session, operation);
    });
  }

  discardHostRetry(): Promise<void> {
    return this.run(async (session, operation) => {
      const retry = this.$retry();
      if (session.audience !== 'host' || !retry) return;
      if (
        (await this.read(session, operation)) &&
        this.current(session, operation) &&
        this.$retry() === retry
      ) {
        this.$retry.set(undefined);
      }
    });
  }

  invite(questionID: string, eligible: () => boolean): Promise<void> {
    if (!eligible() || !this.canInvite(questionID)) return Promise.resolve();
    const attempt = this.$retry() ?? {
      questionID,
      promptID: crypto.randomUUID(),
    };
    return this.mutate(attempt, eligible);
  }

  extend(): Promise<void> {
    const prompt = this.$prompt();
    if (!prompt || !this.$canExtend()) return Promise.resolve();
    return this.mutate(
      { questionID: prompt.questionID, promptID: prompt.promptID },
      () => true,
    );
  }

  acceptance(): CallInPromptBody | undefined {
    const session = this.session;
    const prompt = this.$prompt();
    const rev = this.$stageRevision();
    if (
      session?.audience !== 'caller' ||
      !this.current(session) ||
      !prompt ||
      this.$expired() ||
      rev === undefined ||
      this.$busy() ||
      this.$retry() ||
      (this.deadlineDifference(performance.now()) ?? -1) < 0
    )
      return undefined;
    return {
      code: session.scope.code,
      questionID: prompt.questionID,
      promptID: prompt.promptID,
      rev,
    };
  }

  private async run(
    task: (session: Session, operation: AbortController) => Promise<void>,
  ): Promise<void> {
    const session = this.session;
    if (!session || !this.current(session) || this.running) return;
    clearTimeout(this.poll);
    const operation = new AbortController();
    this.running = operation;
    this.$busy.set(true);
    const timeout = setTimeout(() => operation.abort(), REQUEST_MS);
    try {
      await task(session, operation);
    } finally {
      clearTimeout(timeout);
      if (this.current(session, operation)) {
        this.running = undefined;
        this.$busy.set(false);
        this.poll = setTimeout(() => void this.refresh(), POLL_MS);
      }
    }
  }

  private accept(snapshot: Snapshot): void {
    this.$snapshot.set(snapshot);
    this.$now.set(snapshot.receivedAt);
    this.$problem.set(undefined);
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
      const snapshot = readSnapshot(answer, performance.now());
      if (
        session.audience === 'caller' &&
        answer.prompt &&
        answer.prompt.questionID !== session.questionID
      ) {
        throw Error('Invitation does not match the current call-in offer');
      }
      this.accept(snapshot);
      const retry = this.$retry();
      if (
        retry &&
        ((matches(answer.prompt, retry) &&
          (session.audience === 'host' || answer.prompt?.extended)) ||
          (session.audience === 'caller' && !matches(answer.prompt, retry)) ||
          answer.stageRev !== retry.rev)
      ) {
        this.$retry.set(undefined);
      }
      return true;
    } catch (error) {
      if (!this.current(session, operation)) return false;
      this.$snapshot.set(undefined);
      this.$problem.set(
        promptError(
          session,
          error,
          'Could not check the current call-in invitation.',
        ),
      );
      return false;
    }
  }

  private mutate(attempt: Attempt, eligible: () => boolean): Promise<void> {
    return this.run(async (session, operation) => {
      if (
        this.$retry() &&
        (!(await this.read(session, operation)) || !this.$retry())
      )
        return;
      if (!this.current(session, operation) || !eligible()) return;
      const snapshot = this.$snapshot();
      const prompt = snapshot?.answer.prompt;
      if (
        !snapshot ||
        (session.audience === 'host'
          ? prompt !== null && !prompt?.expired
          : !prompt ||
            !matches(prompt, attempt) ||
            prompt.extended ||
            prompt.expired ||
            (this.deadlineDifference(performance.now()) ?? -1) < 0)
      )
        return;
      // Mark the identity before dispatch so a hidden tab can reconcile it.
      const sent = this.$retry() ?? {
        ...attempt,
        rev: snapshot.answer.stageRev,
      };
      this.$retry.set(sent);
      this.$problem.set(undefined);
      try {
        const answer = await this.source.send(
          session.audience,
          {
            code: session.scope.code,
            ...sent,
          },
          operation.signal,
        );
        if (!this.current(session, operation)) return;
        operation.signal.throwIfAborted();
        if (
          !matches(answer?.prompt, attempt) ||
          (session.audience === 'caller' && !answer.prompt?.extended)
        ) {
          throw Error('Unexpected invitation response');
        }
        this.accept(readSnapshot(answer, performance.now()));
        this.$retry.set(undefined);
      } catch (error) {
        if (!this.current(session, operation)) return;
        this.$snapshot.set(undefined);
        const code = errorCode(error);
        const status = (error as { status?: number })?.status;
        if (
          (code && code !== 'too_fast' && code !== 'try_again') ||
          (status !== undefined &&
            status >= 400 &&
            status < 500 &&
            status !== 408 &&
            status !== 429)
        ) {
          this.$retry.set(undefined);
        }
        this.$problem.set(
          promptError(
            session,
            error,
            'We could not confirm the call-in action. Check its status before trying again.',
          ),
        );
      }
    });
  }
}
