// @vitest-environment node
import { describe, expect, it } from 'vitest';
import type { ListAnswer, PageAnswer } from './board-answers';
import { labelledErrorAnswer } from './labelled-error';

describe('labelledErrorAnswer (M3: every answer reaches P0 with its labels)', () => {
  it('turns a labelled 404 page body into a "not found" answer', () => {
    expect(
      labelledErrorAnswer<PageAnswer>(
        { status: 404, error: { v: 42, removedAt: 41 } },
        'page',
      ),
    ).toEqual({
      v: 42,
      removedAt: 41,
      notFound: true,
    });
  });

  it('keeps a labelled list error body as an answer, "not yet" included', () => {
    expect(
      labelledErrorAnswer<ListAnswer>(
        { status: 404, error: { v: 7, removedAt: 7, notYet: true } },
        'list',
      ),
    ).toEqual({
      v: 7,
      removedAt: 7,
      notYet: true,
    });
    expect(
      labelledErrorAnswer<PageAnswer>(
        { status: 500, error: { v: 1, removedAt: 0 } },
        'page',
      ),
    ).toEqual({ v: 1, removedAt: 0 });
  });

  it('leaves an error without both labels a failure', () => {
    for (const err of [
      undefined,
      new Error('offline'),
      { status: 0, error: 'Network' },
      { status: 404, error: { v: 3 } },
      { status: 404, error: { removedAt: 3 } },
      { status: 404, error: { v: '3', removedAt: 0 } },
      { status: 404, error: { v: 1.5, removedAt: 0 } },
    ]) {
      expect(labelledErrorAnswer(err, 'page')).toBeUndefined();
    }
  });
});
