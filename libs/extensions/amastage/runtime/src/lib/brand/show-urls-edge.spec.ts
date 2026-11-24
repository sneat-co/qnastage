// The edge forwards only the paths showRoute lists (deploy/amastage-app/
// worker.mjs). A link builder that prints a path the edge does not forward
// would 404 for the audience, so every builder's output is checked against it.
import { describe, expect, it } from 'vitest';
// The edge route list is a plain .mjs outside any Nx project: the one list
// the builders are checked against.
// @ts-expect-error plain .mjs without type declarations
// eslint-disable-next-line @nx/enforce-module-boundaries
import { showRoute } from '../../../../../../../deploy/amastage-app/worker.mjs';
import { showLink } from '../planning/planning-dialogs';
import { showMeta } from './show-meta';

const code = 'k7f2xm';
const pathOf = (url: string) => new URL(url).pathname;

describe('link builders reach the app through the edge route', () => {
  it('showLink (share, copy link)', () => {
    expect((showRoute as RegExp).test(pathOf(showLink(code)))).toBe(true);
  });

  it('showMeta og:url', () => {
    const meta = showMeta({ code, title: 'AMA' } as Parameters<
      typeof showMeta
    >[0]);
    expect((showRoute as RegExp).test(pathOf(meta.url))).toBe(true);
  });

  it('rejects the bare /{code}', () => {
    expect((showRoute as RegExp).test('/' + code)).toBe(false);
  });
});
