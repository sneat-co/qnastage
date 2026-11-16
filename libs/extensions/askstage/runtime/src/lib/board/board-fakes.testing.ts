// Hand-driven clock and transport for the rule-by-rule tests.

import type {
  ListAnswer,
  LiveAnswer,
  PageAnswer,
  StampAnswer,
} from './board-answers';
import type { BoardClock, BoardTransport } from './board-sync';

export class FakeClock implements BoardClock {
  t = 0;
  private seq = 0;
  private readonly timers = new Map<number, { at: number; fn: () => void }>();

  now(): number {
    return this.t;
  }
  setTimeout(fn: () => void, ms: number): unknown {
    const id = ++this.seq;
    this.timers.set(id, { at: this.t + ms, fn });
    return id;
  }
  clearTimeout(handle: unknown): void {
    this.timers.delete(handle as number);
  }
  pending(): number[] {
    return [...this.timers.values()]
      .map((x) => x.at - this.t)
      .sort((a, b) => a - b);
  }
  /** Runs every timer due up to now + ms, in time order. */
  async advance(ms: number): Promise<void> {
    const end = this.t + ms;
    for (;;) {
      let next: [number, { at: number; fn: () => void }] | undefined;
      for (const e of this.timers)
        if (e[1].at <= end && (!next || e[1].at < next[1].at)) next = e;
      if (!next) break;
      this.timers.delete(next[0]);
      this.t = next[1].at;
      next[1].fn();
      await flush();
    }
    this.t = end;
  }
}

export async function flush(): Promise<void> {
  for (let i = 0; i < 5; i++) await Promise.resolve();
}

interface Pending<T> {
  readonly args: number[];
  resolve(a: T): void;
  reject(e: unknown): void;
}

export class FakeTransport implements BoardTransport {
  readonly lists: Pending<ListAnswer>[] = [];
  readonly pages: Pending<PageAnswer>[] = [];

  list(version: number): Promise<ListAnswer> {
    return new Promise((resolve, reject) =>
      this.lists.push({ args: [version], resolve, reject }),
    );
  }
  page(k: number, version: number): Promise<PageAnswer> {
    return new Promise((resolve, reject) =>
      this.pages.push({ args: [k, version], resolve, reject }),
    );
  }
  lastList(): Pending<ListAnswer> {
    return this.lists[this.lists.length - 1];
  }
  lastPage(k?: number): Pending<PageAnswer> {
    const ps =
      k === undefined ? this.pages : this.pages.filter((p) => p.args[0] === k);
    return ps[ps.length - 1];
  }
}

export const stamp = (
  v: number,
  removedAt: number,
  extra: Partial<StampAnswer> = {},
): StampAnswer => ({
  v,
  removedAt,
  state: 'live',
  submissions: 'open',
  mode: 'listen',
  ...extra,
});

export const live = (
  v: number,
  removedAt: number,
  extra: Partial<LiveAnswer> = {},
): LiveAnswer => ({
  v,
  removedAt,
  header: { code: 'k7f2xm' },
  state: 'live',
  submissions: 'open',
  mode: 'listen',
  stampID: 'st1',
  counts: {},
  asOf: '2026-11-18T19:00:00Z',
  pollSeconds: 5,
  ...extra,
});

export const entry = (n: number) => ({
  id: `q${n}`,
  n,
  text: `text ${n}`,
  name: `name ${n}`,
});
