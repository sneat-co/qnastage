// Network guard (O-24): the organiser's team Space is made ONLY through the
// platform's unified space registration (sneat-specs decision 0006). The real
// ASKSTAGE_SPACE_CREATOR posts exactly one request, to spaces/register_space,
// with the extension id, the title and the request ID, and never names a Space
// type (that comes from askstageext.SpaceRegistrationProfile on the server).
// No create_space, and no other path, is ever called.

import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of, throwError } from 'rxjs';
import { afterEach, describe, expect, it } from 'vitest';
import {
  ASKSTAGE_EXTENSION_ID,
  ASKSTAGE_SPACE_CREATOR,
  ORGANISER_SPACE_REQUEST_ID,
  REGISTER_SPACE_PATH,
} from './organiser-space';

function realCreator(answer: () => ReturnType<SneatApiService['post']>) {
  const posts: { path: string; body: unknown }[] = [];
  const api = {
    post: (path: string, body: unknown) => {
      posts.push({ path, body });
      return answer();
    },
  };
  TestBed.configureTestingModule({
    providers: [{ provide: SneatApiService, useValue: api }],
  });
  return { posts, creator: TestBed.inject(ASKSTAGE_SPACE_CREATOR) };
}

afterEach(() => TestBed.resetTestingModule());

const body = {
  extensionID: ASKSTAGE_EXTENSION_ID,
  title: 'Ada Organiser',
  requestID: ORGANISER_SPACE_REQUEST_ID,
} as const;

describe('network guard: the organiser Space goes through register_space only', () => {
  it('posts the body unchanged to spaces/register_space and answers its spaceID', async () => {
    const { posts, creator } = realCreator(() =>
      of({ spaceID: 'sp0a1b2c', modules: ['askstage'] }),
    );
    expect(await creator.registerSpace(body)).toBe('sp0a1b2c');
    expect(REGISTER_SPACE_PATH).toBe('spaces/register_space');
    expect(posts).toEqual([{ path: 'spaces/register_space', body }]);
    expect(Object.keys(posts[0].body as object).sort()).toEqual([
      'extensionID',
      'requestID',
      'title',
    ]);
    expect(posts.some((p) => p.path.includes('create_space'))).toBe(false);
  });

  it('answers an empty ID when the server sends none (the user record decides)', async () => {
    const { creator } = realCreator(() => of(null));
    expect(await creator.registerSpace(body)).toBe('');
  });

  it('passes a refusal on, after the one request', async () => {
    const refusal = new Error('400');
    const { posts, creator } = realCreator(() => throwError(() => refusal));
    await expect(creator.registerSpace(body)).rejects.toBe(refusal);
    expect(posts.map((p) => p.path)).toEqual(['spaces/register_space']);
  });
});
