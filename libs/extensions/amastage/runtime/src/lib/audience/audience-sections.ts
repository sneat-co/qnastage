// What the audience page renders from the board, as a pure function, so the
// property test checks the same rows the template shows (review M2).
// Sections:
//   on air   — the question named by `current`, which comes from the highest
//              version seen (P6). A list's older 'p' status never puts a
//              question on air by itself (review m3).
//   up next  — every other question that is not finished, by votes; only
//              rows with no status take votes.
//   answered — finished questions, newest first.

import type { BoardRow, BoardView } from '../board/board-sync';

export interface AudienceSections {
  readonly onAir: readonly BoardRow[];
  readonly upNext: readonly BoardRow[];
  readonly answered: readonly BoardRow[];
}

export function audienceSections(
  view: BoardView | undefined,
): AudienceSections {
  const rows = view?.rows ?? [];
  const cur = view?.current;
  return {
    onAir: rows.filter((r) => cur !== undefined && r.id === cur),
    upNext: rows
      .filter((r) => r.id !== cur && r.status !== 'f' && r.status !== 'h')
      .sort(
        (a, b) =>
          (b.rankScore ?? b.votes ?? 0) - (a.rankScore ?? a.votes ?? 0) ||
          a.n - b.n,
      ),
    answered: rows
      .filter((r) => r.id !== cur && r.status === 'f')
      .sort((a, b) => b.n - a.n),
  };
}

/** Every rendered row, in screen order. */
export function renderedRows(view: BoardView | undefined): BoardRow[] {
  const s = audienceSections(view);
  return [...s.onAir, ...s.upNext, ...s.answered];
}

/** A row takes votes only while it is a plain approved question. */
export function votable(row: BoardRow): boolean {
  return !row.status;
}
