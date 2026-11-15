// Fakes for the planning screens' tests: a planning API that answers like the
// slice 5 goldens, a publishing stand-in, a planner, and refusals shaped like
// HttpErrorResponse (`err.error.error.code`).

import { HttpErrorResponse } from '@angular/common/http';
import type { ComponentFixture } from '@angular/core/testing';
import { BehaviorSubject } from 'rxjs';
import type { PlanningSpace } from './planner';
import type {
  CreateShowBody,
  EditShowBody,
  PlannedShow,
  PlanningApi,
  ShowRefBody,
} from './planning-api';
import {
  type PlanPublishing,
  type PublishResult,
  type ShowLevelKind,
  videoNotAvailable,
} from './plan-publishing';

/** The show of the goldens (create_show.json). */
export const GOLDEN_SHOW: PlannedShow = {
  id: 'sh_w2rh6vxyqudu7ui7ptux',
  spaceID: 'spacezulu7q',
  state: 'planning',
  code: 'rc8zf4',
  title: 'AMA: home studios',
  description: 'We talk about home studios.',
  createdBy: 'uid-owner-t1',
  createdAt: '2026-11-20T18:00:01.1Z',
};

export function refusal(
  status: number,
  code: string,
  extra: Record<string, unknown> = {},
): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    error: { error: { code, message: 'server text, never shown', ...extra } },
  });
}

/** A lost answer: no AskStage body. */
export const NO_ANSWER = new HttpErrorResponse({ status: 0, error: null });

type Step<T> = () => Promise<T>;

export class FakePlanningApi implements PlanningApi {
  readonly creates: CreateShowBody[] = [];
  readonly edits: EditShowBody[] = [];
  readonly deletes: ShowRefBody[] = [];
  readonly listCalls: string[] = [];
  readonly byCodeCalls: string[] = [];
  shows: PlannedShow[] = [GOLDEN_SHOW];
  /** Set to make the next call of that kind fail (taken once). */
  failNext: Partial<
    Record<'create' | 'edit' | 'delete' | 'list' | 'byCode', unknown>
  > = {};
  /** Holds list answers until released, for loading states. */
  hold?: Promise<void>;

  private async run<T>(
    kind: keyof FakePlanningApi['failNext'],
    step: Step<T>,
  ): Promise<T> {
    if (this.hold) await this.hold;
    if (kind in this.failNext) {
      const err = this.failNext[kind];
      delete this.failNext[kind];
      throw err;
    }
    return step();
  }

  createShow(body: CreateShowBody): Promise<PlannedShow> {
    this.creates.push(body);
    return this.run('create', async () => ({
      ...GOLDEN_SHOW,
      spaceID: body.spaceID,
      title: body.title,
      description: body.description ?? '',
    }));
  }

  editShow(body: EditShowBody): Promise<PlannedShow> {
    this.edits.push(body);
    return this.run('edit', async () => {
      const s = this.shows.find((x) => x.id === body.showID) ?? GOLDEN_SHOW;
      return {
        ...s,
        ...(body.title !== undefined ? { title: body.title } : {}),
        ...(body.description !== undefined
          ? { description: body.description }
          : {}),
      };
    });
  }

  deleteShow(body: ShowRefBody): Promise<void> {
    this.deletes.push(body);
    return this.run('delete', async () => undefined);
  }

  planningShows(spaceID: string): Promise<readonly PlannedShow[]> {
    this.listCalls.push(spaceID);
    return this.run('list', async () =>
      this.shows.filter((s) => s.spaceID === spaceID),
    );
  }

  showByCode(code: string): Promise<PlannedShow> {
    this.byCodeCalls.push(code);
    return this.run('byCode', async () => {
      const s = this.shows.find((x) => x.code === code);
      if (!s) throw refusal(404, 'show_not_found');
      return s;
    });
  }
}

export class FakePublishing implements PlanPublishing {
  readonly levels = new Map<string, ShowLevelKind>();
  readonly setCalls: [string, string, ShowLevelKind][] = [];
  readonly publishCalls: [string, string][] = [];
  failNext: Partial<Record<'level' | 'setLevel' | 'publish', unknown>> = {};

  private fail(kind: keyof FakePublishing['failNext']): void {
    if (kind in this.failNext) {
      const err = this.failNext[kind];
      delete this.failNext[kind];
      throw err;
    }
  }

  async levelOf(_spaceID: string, showID: string): Promise<ShowLevelKind> {
    this.fail('level');
    return this.levels.get(showID) ?? 'text';
  }

  async setLevel(
    spaceID: string,
    showID: string,
    kind: ShowLevelKind,
  ): Promise<void> {
    this.setCalls.push([spaceID, showID, kind]);
    this.fail('setLevel');
    this.levels.set(showID, kind);
  }

  async publish(spaceID: string, showID: string): Promise<PublishResult> {
    this.publishCalls.push([spaceID, showID]);
    this.fail('publish');
    if (this.levels.get(showID) === 'video') throw videoNotAvailable();
    return { state: 'scheduled' };
  }
}

/** `'pending'`: sign-in or the user record not decided yet. */
export function fakePlanner(
  spaces: readonly PlanningSpace[] | 'pending' = [
    { id: 'spacezulu7q', title: 'Zulu studio' },
  ],
  signedIn: boolean | 'pending' = true,
) {
  return {
    signedIn: new BehaviorSubject<boolean | undefined>(
      signedIn === 'pending' ? undefined : signedIn,
    ),
    spaces: new BehaviorSubject<readonly PlanningSpace[] | undefined>(
      spaces === 'pending' ? undefined : spaces,
    ),
  };
}

/** Lets promises and signals settle, then renders. */
export async function settle<T>(fixture: ComponentFixture<T>): Promise<string> {
  for (let i = 0; i < 4; i++) {
    fixture.detectChanges();
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r, 0));
  }
  fixture.detectChanges();
  return (fixture.nativeElement as HTMLElement).textContent ?? '';
}

export function el<T>(fixture: ComponentFixture<T>, test: string): HTMLElement {
  const e = (fixture.nativeElement as HTMLElement).querySelector(
    `[data-test="${test}"]`,
  );
  if (!e) throw new Error(`no [data-test="${test}"]`);
  return e as HTMLElement;
}

export function has<T>(fixture: ComponentFixture<T>, test: string): boolean {
  return !!(fixture.nativeElement as HTMLElement).querySelector(
    `[data-test="${test}"]`,
  );
}

/** Types into an ion-input / ion-textarea the way Ionic reports it. */
export function typeInto<T>(
  fixture: ComponentFixture<T>,
  test: string,
  value: string,
): void {
  el(fixture, test).dispatchEvent(
    new CustomEvent('ionInput', { detail: { value } }),
  );
}

/** Picks a segment value the way Ionic reports it. */
export function choose<T>(
  fixture: ComponentFixture<T>,
  test: string,
  value: string,
): void {
  el(fixture, test).dispatchEvent(
    new CustomEvent('ionChange', { detail: { value } }),
  );
}

/** The first element matching `selector`, or a failed test. */
export function find<T>(
  fixture: ComponentFixture<T>,
  selector: string,
): HTMLElement {
  const e = (fixture.nativeElement as HTMLElement).querySelector(selector);
  if (!e) throw new Error(`no ${selector}`);
  return e as HTMLElement;
}
