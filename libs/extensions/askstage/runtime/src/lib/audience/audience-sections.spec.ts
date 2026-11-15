// @vitest-environment node
import { describe, expect, it } from 'vitest';
import type { BoardRow, BoardView } from '../board/board-sync';
import { audienceSections, renderedRows, votable } from './audience-sections';

const view = (rows: BoardRow[], current?: string): BoardView => ({
  textShown: true,
  updating: false,
  rows,
  pagesPending: [],
  current,
  observed: 1,
  removed: 0,
  listVersion: 1,
});

describe('audience sections', () => {
  it('m3: only `current` is on air; an older "p" status alone is not', () => {
    const s = audienceSections(
      view(
        [
          { id: 'q1', n: 1, status: 'p' },
          { id: 'q2', n: 2 },
        ],
        'q2',
      ),
    );
    expect(s.onAir.map((r) => r.id)).toEqual(['q2']);
    expect(s.upNext.map((r) => r.id)).toEqual(['q1']);
    expect(votable(s.upNext[0])).toBe(false);
    expect(
      audienceSections(view([{ id: 'q1', n: 1, status: 'p' }])).onAir,
    ).toEqual([]);
  });

  it('orders up next by votes then number, answered newest first, and drops hidden', () => {
    const s = audienceSections(
      view([
        { id: 'a', n: 1, votes: 2 },
        { id: 'b', n: 2, votes: 5 },
        { id: 'c', n: 3 },
        { id: 'd', n: 4, status: 'f' },
        { id: 'e', n: 5, status: 'f' },
        { id: 'h', n: 6, status: 'h' },
      ]),
    );
    expect(s.upNext.map((r) => r.id)).toEqual(['b', 'a', 'c']);
    expect(s.answered.map((r) => r.id)).toEqual(['e', 'd']);
    expect(
      renderedRows(view([{ id: 'a', n: 1 }], 'a')).map((r) => r.id),
    ).toEqual(['a']);
    expect(renderedRows(undefined)).toEqual([]);
    expect(votable({ id: 'z', n: 1 })).toBe(true);
  });
});
