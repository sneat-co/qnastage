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
import { qnastageRoutes } from '../qnastage-routing';
import { QNASTAGE_PUBLIC_PAGE_API } from './public-page-api';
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
    [['ask', 'alex', '2026-12-20', 'q', QID]],
    [['ask', 'ALEX', '2026-12-20', 'q', QID, 'any-slug-at-all']],
    [['ask', 'alex', 'Home-Studios', 'q', QID, 'Wrong_Slug']],
  ])(
    'matches %j, lowercasing handle and slug but never the question ID',
    (paths) => {
      const m = questionPageMatcher(seg(...paths));
      expect(m?.posParams?.['handle'].path).toBe('alex');
      expect(m?.posParams?.['slug'].path).toBe(paths[2].toLowerCase());
      expect(m?.posParams?.['questionId'].path).toBe(QID);
      expect(m?.consumed.length).toBe(paths.length);
    },
  );

  it.each([
    [['show', 'k7f2xm', 'q', QID]],
    [['ask', 'alex', 'live', 'q', QID]],
    [['ask', 'alex', 'next', 'q', QID]],
    [['ask', 'alex', '2026-12-20', 'q']],
    [['ask', 'alex', '2026-12-20', 'q', 'q_short']],
    [['ask', 'alex', '2026-12-20', 'x', QID]],
    [['ask', 'alex', '2026-12-20', 'q', QID, 'slug', 'extra']],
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
        { provide: QNASTAGE_PUBLIC_PAGE_API, useValue: api },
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
      channel: vi.fn(async () => ({
        ...CHANNEL,
        liveCode: 'k7f2xm',
        liveAskHandle: 'alex',
        liveShowSlug: '2026-12-20',
      })),
    });
    const c = await run(api);
    expect(api.channel).toHaveBeenCalledWith('youtube', '@thecreator');
    expect(c).toBeInstanceOf(RedirectCommand);
    expect(url(c)).toBe('/ask/alex/2026-12-20');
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

describe('qnastageRoutes: the question page route', () => {
  it('reaches the page with the exact mixed-case question ID passed to the API', async () => {
    const api = fakeApi();
    TestBed.configureTestingModule({
      providers: [
        provideRouter(qnastageRoutes, withComponentInputBinding()),
        { provide: QNASTAGE_PUBLIC_PAGE_API, useValue: api },
      ],
    });
    const harness = await RouterTestingHarness.create();
    const page = await harness.navigateByUrl(
      `/ask/alex/2026-12-20/q/${QID}`,
      QuestionPageComponent,
    );
    expect(page).toBeInstanceOf(QuestionPageComponent);
    expect(api.askQuestion).toHaveBeenCalledWith('alex', '2026-12-20', QID);
    expect(TestBed.inject(Router).url).toBe(`/ask/alex/2026-12-20/q/${QID}`);

    // Any slug opens the same question, with no redirect.
    await harness.navigateByUrl(
      `/ask/ALEX/2026-12-20/q/${QID}/some-other-slug`,
      QuestionPageComponent,
    );
    expect(api.askQuestion).toHaveBeenLastCalledWith('alex', '2026-12-20', QID);
    expect(TestBed.inject(Router).url).toBe(
      `/ask/ALEX/2026-12-20/q/${QID}/some-other-slug`,
    );
  });
});
