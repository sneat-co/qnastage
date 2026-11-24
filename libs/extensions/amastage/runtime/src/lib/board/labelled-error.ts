// Turns a labelled HTTP error body back into a board answer (rule S5).

import type { ListAnswer, PageAnswer } from './board-answers';

/**
 * S5 says every answer carries both labels, "not yet" and 404 included. The
 * HTTP client rejects a 404, so a labelled error body is turned back into an
 * answer here, before BoardSync sees it (P0 must raise from it). A page's
 * 404 is "k is not a closed page". An error without both labels stays a
 * failure (P5 retries it).
 */
export function labelledErrorAnswer<T extends ListAnswer | PageAnswer>(
  err: unknown,
  kind: 'list' | 'page',
): T | undefined {
  const e = err as { status?: number; error?: unknown };
  const body = e?.error as { v?: unknown; removedAt?: unknown } | undefined;
  if (!body || typeof body !== 'object') return undefined;
  if (!Number.isInteger(body.v) || !Number.isInteger(body.removedAt))
    return undefined;
  const labelled = { ...(body as object) } as T & { notFound?: boolean };
  if (kind === 'page' && e.status === 404) labelled.notFound = true;
  return labelled;
}
