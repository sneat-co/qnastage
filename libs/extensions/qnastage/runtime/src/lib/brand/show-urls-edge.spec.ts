// The edge forwards only the paths worker.mjs lists (deploy/qnastage-app/
// worker.mjs). A link builder that prints a path the edge does not forward
// would 404 for the audience, so every builder's output is checked against it.
import { describe, expect, it } from 'vitest';
// The edge route list is a plain .mjs outside any Nx project: the one list
// the builders are checked against.
// @ts-expect-error plain .mjs without type declarations
// eslint-disable-next-line @nx/enforce-module-boundaries
import { askShowRoute, studioPageRoute } from '../../../../../../../deploy/qnastage-app/worker.mjs';
import { showLink } from '../planning/planning-dialogs';
import {
  publicShowPath,
  studioEditShowPath,
  studioNewShowPath,
  studioPagePath,
  studioShowPath,
} from '../show-urls';
import { showMeta } from './show-meta';

const handle = 'alex';
const slug = '2026-12-20';
const code = 'k7f2xm';
const pathOf = (url: string) => new URL(url).pathname;

describe('link builders reach the app through the edge route', () => {
  it('showLink (share, copy link)', () => {
    expect(
      (askShowRoute as RegExp).test(
        pathOf(showLink(publicShowPath(handle, slug))),
      ),
    ).toBe(true);
  });

  it('showMeta og:url', () => {
    const meta = showMeta({
      handle,
      slug,
      title: 'AMA',
      notFound: false,
    });
    expect((askShowRoute as RegExp).test(pathOf(meta.url))).toBe(true);
  });

  it('Studio paths match studioPageRoute', () => {
    for (const p of [
      studioPagePath(handle),
      studioNewShowPath(handle),
      studioShowPath(handle, code),
      studioEditShowPath(handle, code),
    ]) {
      expect((studioPageRoute as RegExp).test(p)).toBe(true);
    }
  });

  it('rejects the bare /{code} and legacy /show/{code}', () => {
    expect((askShowRoute as RegExp).test('/' + code)).toBe(false);
    expect((askShowRoute as RegExp).test('/show/' + code)).toBe(false);
    expect((studioPageRoute as RegExp).test('/studio/show/' + code)).toBe(
      false,
    );
  });
});
