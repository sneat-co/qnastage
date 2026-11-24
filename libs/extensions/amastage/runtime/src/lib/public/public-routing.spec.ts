import { HttpErrorResponse } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRouteSnapshot,
  convertToParamMap,
  provideRouter,
  RedirectCommand,
  Router,
  type RouterStateSnapshot,
  UrlSegment,
  withComponentInputBinding,
} from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { amastageRoutes } from '../amastage-routing';
import { AMASTAGE_PUBLIC_PAGE_API } from './public-page-api';
import { CHANNEL, fakeApi, QID } from './public-fakes.testing';
import {
  channelLinkGuard,
  channelLinkMatcher,
  channelProfileMatcher,
  ChannelLookup,
  questionPageMatcher,
} from './public-routing';
import { QuestionPageComponent } from './question-page.component';

const seg = (...paths: string[]) => paths.map((p) => new UrlSegment(p, {}));
afterEach(() => TestBed.resetTestingModule());

describe('public page matchers', () => {
  it('matches /youtube/@{handle} with the handle as typed', () => {
    const m = channelLinkMatcher(seg('youtube', '@TheCreator'));
    expect(m?.posParams?.['handle'].path).toBe('@TheCreator');
    expect(m?.consumed.length).toBe(2);
  });

  it.each([
    ['youtube', 'TheCreator'],
    ['youtube', '@'],
    ['twitch', '@TheCreator'],
  ])('does not take /%s/%s as a channel link', (a, b) => {
    expect(channelLinkMatcher(seg(a, b))).toBeNull();
  });

  it('matches /youtube/@{handle}/profile only', () => {
    expect(
      channelProfileMatcher(seg('youtube', '@TheCreator', 'profile'))
        ?.posParams?.['handle'].path,
    ).toBe('@TheCreator');
    expect(channelProfileMatcher(seg('youtube', '@TheCreator'))).toBeNull();
    expect(
      channelProfileMatcher(seg('youtube', '@TheCreator', 'shows')),
    ).toBeNull();
    expect(
      channelLinkMatcher(seg('youtube', '@TheCreator', 'profile')),
    ).toBeNull();
  });

  it.each([
    [['show', 'k7f2xm', 'q', QID]],
    [['show', 'K7F2XM', 'q', QID, 'any-slug-at-all']],
    [['show', 'k7f2xm', 'q', QID, 'Wrong_Slug']],
  ])('matches %j, lowercasing the code but never the question ID', (paths) => {
    const m = questionPageMatcher(seg(...paths));
    expect(m?.posParams?.['code'].path).toBe('k7f2xm');
    expect(m?.posParams?.['questionId'].path).toBe(QID);
    expect(m?.consumed.length).toBe(paths.length);
  });

  it.each([
    [['show', 'k7f2xm', 'q']],
    [['show', 'k7f2xm', 'q', 'q_short']],
    [['show', 'k7f2xm', 'x', QID]],
    [['show', 'k7f2xm', 'q', QID, 'slug', 'extra']],
    [['host', 'k7f2xm', 'q', QID]],
  ])('does not match %j', (paths) => {
    expect(questionPageMatcher(seg(...paths))).toBeNull();
  });
});

describe('channelLinkGuard (/youtube/@{handle})', () => {
  function run(api: ReturnType<typeof fakeApi>, handle = '@thecreator') {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: AMASTAGE_PUBLIC_PAGE_API, useValue: api },
      ],
    });
    const route = {
      paramMap: convertToParamMap({ handle }),
    } as ActivatedRouteSnapshot;
    return TestBed.runInInjectionContext(() =>
      channelLinkGuard(route, {} as RouterStateSnapshot),
    ) as Promise<RedirectCommand>;
  }
  const url = (c: RedirectCommand) =>
    TestBed.inject(Router).serializeUrl(c.redirectTo as never);

  it('sends the visitor to the one live public show, replacing the history entry', async () => {
    const api = fakeApi({
      channel: vi.fn(async () => ({ ...CHANNEL, liveCode: 'k7f2xm' })),
    });
    const c = await run(api);
    expect(api.channel).toHaveBeenCalledWith('youtube', '@thecreator');
    expect(c).toBeInstanceOf(RedirectCommand);
    expect(url(c)).toBe('/show/k7f2xm');
    expect(c.navigationBehaviorOptions?.replaceUrl).toBe(true);
  });

  it('with no live show, opens the profile in the platform casing and keeps the answer for it', async () => {
    const c = await run(fakeApi());
    expect(url(c)).toBe('/youtube/@TheCreator/profile');
    expect(c.navigationBehaviorOptions?.replaceUrl).toBe(true);
    expect(TestBed.inject(ChannelLookup).take('@TheCreator')).toEqual(CHANNEL);
  });

  it.each([
    new HttpErrorResponse({ status: 404 }),
    new HttpErrorResponse({ status: 0 }),
  ])('any error lands on the profile as typed', async (err) => {
    const c = await run(
      fakeApi({ channel: vi.fn(async () => Promise.reject(err)) }),
    );
    expect(url(c)).toBe('/youtube/@thecreator/profile');
    expect(c.navigationBehaviorOptions?.replaceUrl).toBe(true);
  });
});

describe('amastageRoutes: the question page route', () => {
  it('reaches the page with the exact mixed-case question ID passed to the API', async () => {
    const api = fakeApi();
    TestBed.configureTestingModule({
      providers: [
        provideRouter(amastageRoutes, withComponentInputBinding()),
        { provide: AMASTAGE_PUBLIC_PAGE_API, useValue: api },
      ],
    });
    const harness = await RouterTestingHarness.create();
    const page = await harness.navigateByUrl(
      `/show/k7f2xm/q/${QID}`,
      QuestionPageComponent,
    );
    expect(page).toBeInstanceOf(QuestionPageComponent);
    expect(api.question).toHaveBeenCalledWith('k7f2xm', QID);
    expect(TestBed.inject(Router).url).toBe(`/show/k7f2xm/q/${QID}`);

    // Any slug opens the same question, with no redirect.
    await harness.navigateByUrl(
      `/show/K7F2XM/q/${QID}/some-other-slug`,
      QuestionPageComponent,
    );
    expect(api.question).toHaveBeenLastCalledWith('k7f2xm', QID);
    expect(TestBed.inject(Router).url).toBe(
      `/show/K7F2XM/q/${QID}/some-other-slug`,
    );
  });
});
