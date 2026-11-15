// An in-memory show for the host dashboard's local preview and screenshots,
// used only on localhost with ?demo in the address, e.g.
// http://localhost:4344/host/k7f2xm?demo. It answers both the staff board
// (host-source.ts) and the public board (audience-source.ts) from ONE model,
// so a staff command shows in the approved list exactly as the real page
// logic (BoardSync, P0–P6) would see it. It is a STUB for endpoints the VM's
// HTTP slice builds; it stores nothing.
//
// ?demo=live (default) | queue-empty | empty | planning | planning-dated |
//       scheduled | paused | closed | ended | cancelled | loading | offline |
//       forbidden | notfound
// &as=moderator   the viewer is a moderator (default: host)
// &as=signedout   the viewer is not signed in
// &fail=<command> that command answers an error (approve, reject, hide,
//                 present, finish, submissions, setDate, publish, start,
//                 cancel (by IDs), delete, end)

import type { Provider } from '@angular/core';
import { of } from 'rxjs';
import {
  ASKSTAGE_AUDIENCE_SOURCE,
  ASKSTAGE_AUDIENCE_VIEWER,
  ASKSTAGE_HOST_SOURCE,
  type AudienceSource,
  type BoardEntry,
  type HostBoardAnswer,
  type HostSource,
  type ListAnswer,
  type LiveAnswer,
  type PageAnswer,
  type QuestionCommandAnswer,
  type QuestionCommandBody,
  type DeleteShowAnswer,
  type SetDateBody,
  type ShowCommandAnswer,
  type ShowState,
  type StaffRole,
  type Submissions,
  type SubmissionsAnswer,
  type SubmissionsBody,
  type WaitingQuestion,
  type ShowAnswer,
  type ShowRefBody,
} from '@sneat/extension-askstage';

const APPROVED: [string, string, number][] = [
  ['How do you plan a week of dinners for under €40?', 'Viewer 1', 128],
  ['What’s one pantry staple you’d never skip?', 'Viewer 2', 86],
  ['Can you freeze cooked rice safely?', 'Viewer 3', 64],
  ['Best knife for a beginner under €30?', 'Viewer 4', 41],
  ['How do you keep herbs fresh for more than a few days?', 'Viewer 5', 37],
  ['A vegetarian protein that isn’t tofu?', 'Viewer 6', 22],
  ['What was the first dish you cooked on this channel?', 'Viewer 7', 58],
];

const WAITING: [string, string, number][] = [
  ['What do you do with leftover bread?', 'Viewer 5', 70],
  ['How do you meal-prep without getting bored by Wednesday?', 'Viewer 8', 140],
  ['Is a pressure cooker worth it for one person?', 'Viewer 9', 200],
  ['Can you do a cheap dessert next week??', 'Viewer 9', 250],
];

interface DemoQuestion {
  readonly id: string;
  readonly text: string;
  readonly name: string;
  readonly submittedAt: string;
  status:
    'pending' | 'approved' | 'rejected' | 'hidden' | 'presenting' | 'finished';
  n?: number;
}

/** An AskStage refusal as HttpClient delivers it: `{"error":{"code","message"}}` (goldens error_*.json). */
function httpError(status: number, code?: string) {
  return Object.assign(new Error(code ?? `HTTP ${status}`), {
    status,
    ...(code ? { error: { error: { code, message: code } } } : {}),
  });
}

export class DemoHostShow implements HostSource {
  private v = 12;
  private removedAt = 0;
  private nextNumber = 1;
  private readonly questions: DemoQuestion[] = [];
  private readonly counts: Record<string, number> = {};
  private current?: string;
  private state: ShowState = 'live';
  private submissions: Submissions = 'open';
  /** controls.rev: set_submissions from an older revision is refused `stale`. */
  private rev = 0;
  private boardReads = 0;
  private startAt?: string;
  private deleted = false;

  constructor(
    private readonly scenario: string,
    private readonly role: StaffRole,
    private readonly fail: string | null,
  ) {
    const now = Date.now();
    this.startAt = new Date(now - 24 * 60_000).toISOString();
    if (scenario === 'planning' || scenario === 'planning-dated') {
      // A private preview: no questions yet, maybe no date yet.
      this.state = 'planning';
      this.startAt =
        scenario === 'planning-dated'
          ? new Date(now + 3 * 24 * 3600_000).toISOString()
          : undefined;
      return;
    }
    if (scenario !== 'empty') {
      APPROVED.forEach(([text, name, votes], i) => {
        const q: DemoQuestion = {
          id: `qa${i + 1}`,
          text,
          name,
          submittedAt: new Date(now - (40 - i) * 60_000).toISOString(),
          status: 'approved',
          n: this.nextNumber++,
        };
        this.questions.push(q);
        this.counts[q.id] = votes;
      });
      this.byID('qa1').status = 'presenting';
      this.current = 'qa1';
      this.byID('qa7').status = 'finished';
    }
    if (scenario !== 'queue-empty') {
      WAITING.forEach(([text, name, agoS], i) =>
        this.questions.push({
          id: `qw${i + 1}`,
          text,
          name,
          submittedAt: new Date(now - agoS * 1000).toISOString(),
          status: 'pending',
        }),
      );
    }
    if (scenario === 'scheduled' || scenario === 'cancelled') {
      this.state = scenario;
      this.startAt = new Date(now + 2 * 3600_000).toISOString();
      if (scenario === 'cancelled') this.submissions = 'closed';
      this.current = undefined;
      this.questions
        .filter((q) => q.status === 'presenting')
        .forEach((q) => (q.status = 'approved'));
    }
    if (scenario === 'paused') this.submissions = 'paused';
    if (scenario === 'closed') this.submissions = 'closed';
    if (scenario === 'ended') {
      this.state = 'ended';
      this.submissions = 'closed';
      this.current = undefined;
      this.questions
        .filter((q) => q.status === 'presenting')
        .forEach((q) => (q.status = 'finished'));
    }
  }

  private byID(id: string): DemoQuestion {
    const q = this.questions.find((x) => x.id === id);
    if (!q) throw httpError(404, 'question_not_found');
    return q;
  }

  private labels() {
    return { v: this.v, removedAt: this.removedAt };
  }

  private later<T>(a: () => T, ms = 250): Promise<T> {
    return new Promise<T>((resolve, reject) =>
      setTimeout(() => {
        try {
          resolve(a());
        } catch (e) {
          reject(e);
        }
      }, ms),
    );
  }

  // ---- staff board (host-source.ts)

  board(code: string): Promise<HostBoardAnswer> {
    if (this.scenario === 'loading') return new Promise(() => undefined);
    return this.later(() => {
      this.boardReads++;
      if (this.scenario === 'notfound' || this.deleted)
        throw httpError(404, 'show_not_found');
      if (this.scenario === 'forbidden') throw httpError(403, 'forbidden');
      if (this.scenario === 'offline' && this.boardReads > 1)
        throw httpError(0);
      const queue: WaitingQuestion[] = this.questions
        .filter((q) => q.status === 'pending')
        .map(({ id, text, name, submittedAt }) => ({
          id,
          text,
          name,
          submittedAt,
        }));
      return {
        ...this.labels(),
        header: {
          code,
          title: 'Cooking on a budget: ask me anything',
          ...(this.startAt ? { start: this.startAt } : {}),
        },
        role: this.role,
        state: this.state,
        submissions: this.submissions,
        current: this.current,
        mode: 'poll',
        stampID: 'demo',
        rev: this.rev,
        queue,
        asOf: new Date().toISOString(),
      };
    });
  }

  private command(
    name: string,
    body: QuestionCommandBody,
    from: DemoQuestion['status'][],
    apply: (q: DemoQuestion) => void,
  ): Promise<QuestionCommandAnswer> {
    return this.later(() => {
      if (this.fail === name) throw httpError(503, 'try_again');
      if (this.state === 'cancelled') throw httpError(409, 'invalid_state');
      // Hide stays possible after End; nothing else does.
      if (
        (this.state === 'ended' || this.state === 'ending') &&
        name !== 'hide'
      )
        throw httpError(409, 'show_ended');
      const q = this.byID(body.questionID);
      if (!from.includes(q.status)) return { status: q.status };
      apply(q);
      return { status: q.status };
    }, 450);
  }

  approve(body: QuestionCommandBody) {
    return this.command('approve', body, ['pending'], (q) => {
      q.status = 'approved';
      q.n = this.nextNumber++;
      this.counts[q.id] = 0;
      this.v++;
    });
  }

  reject(body: QuestionCommandBody) {
    return this.command(
      'reject',
      body,
      ['pending'],
      (q) => (q.status = 'rejected'),
    );
  }

  hide(body: QuestionCommandBody) {
    return this.command(
      'hide',
      body,
      ['approved', 'presenting', 'finished'],
      (q) => {
        // Hiding the question on air takes it off air in the same step.
        if (this.current === q.id) this.current = undefined;
        q.status = 'hidden';
        this.v++;
        this.removedAt = this.v;
      },
    );
  }

  present(body: QuestionCommandBody) {
    return this.command('present', body, ['approved'], (q) => {
      // Present over an on-air question finishes the current one (no 409).
      if (this.current) this.byID(this.current).status = 'finished';
      q.status = 'presenting';
      this.current = q.id;
      this.v++;
    });
  }

  finish(body: QuestionCommandBody) {
    return this.command('finish', body, ['presenting'], (q) => {
      q.status = 'finished';
      if (this.current === q.id) this.current = undefined;
      this.v++;
    });
  }

  setSubmissions(body: SubmissionsBody): Promise<SubmissionsAnswer> {
    return this.later(() => {
      if (this.fail === 'submissions') throw httpError(503, 'try_again');
      // Asking for the current state answers it, whatever rev.
      if (body.submissions === this.submissions)
        return { submissions: this.submissions };
      if (body.rev !== this.rev) throw httpError(409, 'stale');
      // A pause reopens any number of times; a close is final.
      if (this.submissions !== 'closed') {
        this.submissions = body.submissions;
        this.rev++;
      }
      this.v++;
      return { submissions: this.submissions };
    }, 450);
  }

  // ---- show states: planning → scheduled → live → ended; cancelled from
  // scheduled; no way back

  private step(
    name: string,
    from: ShowState[],
    apply: () => void,
    refusal = 'invalid_state',
  ): Promise<ShowCommandAnswer> {
    return this.later(() => {
      if (this.fail === name) throw httpError(503, 'try_again');
      if (!from.includes(this.state)) throw httpError(409, refusal);
      apply();
      this.v++;
      return {
        state: this.state,
        ...(this.startAt ? { start: this.startAt } : {}),
      };
    }, 450);
  }

  setDate(body: SetDateBody) {
    return this.step(
      'setDate',
      ['planning'],
      () => (this.startAt = body.start),
    );
  }

  publish() {
    if (this.state === 'planning' && !this.startAt)
      return Promise.reject(httpError(409, 'invalid_state'));
    return this.step('publish', ['planning'], () => (this.state = 'scheduled'));
  }

  start() {
    return this.step('start', ['scheduled'], () => (this.state = 'live'));
  }

  // cancel_show takes {spaceID, showID} and answers {show} (cancel_show.json).
  // The dashboard does not offer it (the board has neither ID); the demo
  // still answers it like the route.
  async cancel(body: ShowRefBody): Promise<ShowAnswer> {
    await this.step(
      'cancel',
      ['scheduled'],
      () => {
        this.state = 'cancelled';
        this.submissions = 'closed';
      },
      'invalid_state',
    );
    return {
      show: {
        id: body.showID,
        spaceID: body.spaceID,
        state: 'cancelled',
        code: 'k7f2xm',
        title: 'Cooking on a budget: ask me anything',
        description: '',
        level: { kind: 'text' },
        createdBy: 'demo-host',
        createdAt: '2026-11-15T10:00:00Z',
      },
    };
  }

  end() {
    return this.step('end', ['live'], () => {
      this.state = 'ending';
      this.current = undefined;
      this.questions
        .filter((q) => q.status === 'presenting')
        .forEach((q) => (q.status = 'finished'));
    });
  }

  deleteShow(): Promise<DeleteShowAnswer> {
    return this.step('delete', ['planning'], () => (this.deleted = true)).then(
      () => ({ deleted: true as const }),
    );
  }

  // ---- public board (audience-source.ts), built from the same model

  private publicBoard() {
    const entries = (): BoardEntry[] =>
      this.questions
        .filter((q) => q.n !== undefined)
        .sort((a, b) => (a.n ?? 0) - (b.n ?? 0))
        .map((q) =>
          q.status === 'hidden'
            ? { id: q.id, n: q.n ?? 0, hidden: true }
            : { id: q.id, n: q.n ?? 0, text: q.text, name: q.name },
        );
    const statusOf = () => {
      const out: Record<string, string> = {};
      for (const q of this.questions) {
        if (q.status === 'presenting') out[q.id] = 'p';
        if (q.status === 'finished') out[q.id] = 'f';
        if (q.status === 'hidden') out[q.id] = 'h';
      }
      return out;
    };
    return {
      live: () =>
        this.later<LiveAnswer>(() => ({
          ...this.labels(),
          header: {
            code: 'k7f2xm',
            title: 'Cooking on a budget: ask me anything',
          },
          state: this.state,
          submissions: this.submissions,
          current: this.current,
          mode: 'poll',
          stampID: 'demo',
          counts: Object.fromEntries(
            Object.entries(this.counts).filter(
              ([id]) => this.byID(id).status !== 'hidden',
            ),
          ),
          asOf: new Date().toISOString(),
          pollSeconds: this.state === 'ended' ? 0 : 5,
        })),
      list: (version: number) =>
        this.later<ListAnswer>(() => {
          if (this.v < version) return { ...this.labels(), notYet: true };
          return {
            ...this.labels(),
            current: this.current,
            entries: entries(),
            statusOf: statusOf(),
            pageChangedAt: {},
          };
        }, 150),
      page: () =>
        this.later<PageAnswer>(() => ({ ...this.labels(), notFound: true })),
    };
  }

  /** The audience side of the same show. */
  readonly audience: AudienceSource = {
    board: () => this.publicBoard(),
    submitQuestion: () => Promise.reject(httpError(400, 'bad_request')),
    vote: () => Promise.reject(httpError(400, 'bad_request')),
    withdrawQuestion: () => Promise.reject(httpError(400, 'bad_request')),
    myQuestions: () => Promise.resolve({ questions: [] }),
  };
}

/** Provides the host demo on localhost when the address is /host/{code}?demo. */
export function provideDemoHostSourceIfAsked(
  location: Pick<Location, 'hostname' | 'search' | 'pathname'> | undefined,
): Provider[] {
  if (!location || !['localhost', '127.0.0.1'].includes(location.hostname))
    return [];
  if (!location.pathname.startsWith('/host/')) return [];
  const params = new URLSearchParams(location.search);
  const demo = params.get('demo');
  if (demo === null) return [];
  const as = params.get('as');
  const show = new DemoHostShow(
    demo || 'live',
    as === 'moderator' ? 'moderator' : 'host',
    params.get('fail'),
  );
  return [
    { provide: ASKSTAGE_HOST_SOURCE, useValue: show },
    { provide: ASKSTAGE_AUDIENCE_SOURCE, useValue: show.audience },
    {
      provide: ASKSTAGE_AUDIENCE_VIEWER,
      useValue: {
        signedIn: of(as !== 'signedout'),
        userID: of(as === 'signedout' ? undefined : 'demo-staff'),
        displayName: of(
          as === 'signedout'
            ? undefined
            : as === 'moderator'
              ? 'Demo moderator'
              : 'Demo host',
        ),
      },
    },
  ];
}
