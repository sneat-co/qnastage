import { HttpErrorResponse } from '@angular/common/http';
import { DOCUMENT } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { settle } from '../planning/planning-fakes.testing';
import {
  ASKSTAGE_PUBLIC_PAGE_API,
  type PublicQuestionAnswer,
} from './public-page-api';
import { fakeApi, QID, QUESTION_ANSWER } from './public-fakes.testing';
import { clipEmbedUrl, QuestionPageComponent } from './question-page.component';

function mount(api = fakeApi()) {
  TestBed.configureTestingModule({
    imports: [QuestionPageComponent],
    providers: [
      provideRouter([]),
      { provide: ASKSTAGE_PUBLIC_PAGE_API, useValue: api },
    ],
  });
  const fixture = TestBed.createComponent(QuestionPageComponent);
  fixture.componentRef.setInput('code', 'k7f2xm');
  fixture.componentRef.setInput('questionId', QID);
  return { fixture, api };
}

const head = () => TestBed.inject(DOCUMENT).head;
const robots = () =>
  head().querySelector('meta[name="robots"]')?.getAttribute('content') ?? null;
const canonical = () =>
  head().querySelector<HTMLLinkElement>('link[rel="canonical"]')?.href ?? null;
const q = (f: { nativeElement: HTMLElement }, t: string) =>
  f.nativeElement.querySelector(`[data-test="${t}"]`);

afterEach(() => TestBed.resetTestingModule());

describe('clipEmbedUrl', () => {
  it('builds the privacy-enhanced embed with start and end', () => {
    expect(
      clipEmbedUrl({
        platform: 'youtube',
        videoID: 'dQw4w9WgXcQ',
        start: 724,
        end: 931,
      }),
    ).toBe(
      'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=724&end=931',
    );
  });

  it('leaves end out when the answer has none', () => {
    expect(
      clipEmbedUrl({ platform: 'youtube', videoID: 'dQw4w9WgXcQ', start: 0 }),
    ).toBe('https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=0');
  });

  it.each([
    undefined,
    { platform: 'twitch', videoID: 'dQw4w9WgXcQ', start: 1 },
    { platform: 'youtube', videoID: 'bad"id', start: 1 },
  ])('embeds nothing for %j', (clip) => {
    expect(clipEmbedUrl(clip)).toBeUndefined();
  });
});

describe('QuestionPageComponent', () => {
  it('shows the question, its clip and a way back, with an indexable canonical head', async () => {
    const { fixture, api } = mount();
    const text = await settle(fixture);
    expect(api.question).toHaveBeenCalledWith('k7f2xm', QID);
    expect(text).toContain(QUESTION_ANSWER.question.text);
    expect(text).toContain('Question 3');
    const iframe = fixture.nativeElement.querySelector(
      'iframe',
    ) as HTMLIFrameElement;
    expect(iframe.src).toBe(
      'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=724&end=931',
    );
    expect(q(fixture, 'back')?.getAttribute('href')).toBe('/show/k7f2xm');
    expect(robots()).toBeNull();
    expect(canonical()).toBe(
      `https://askstage.tv${QUESTION_ANSWER.question.path}`,
    );
    expect(TestBed.inject(DOCUMENT).title).toContain('How do you plan a week');

    fixture.destroy();
    expect(canonical()).toBeNull();
    expect(TestBed.inject(DOCUMENT).title).toBe('AskStage.tv');
  });

  it('says "No recording yet" when the answer has no clip', async () => {
    const { clip: _clip, ...question } = QUESTION_ANSWER.question;
    void _clip;
    const { fixture } = mount(
      fakeApi({
        question: vi.fn(async () => ({ ...QUESTION_ANSWER, question })),
      }),
    );
    const text = await settle(fixture);
    expect(text).toContain('No recording yet.');
    expect(fixture.nativeElement.querySelector('iframe')).toBeNull();
  });

  it('a 404 is "This question is not public", noindex with no canonical link', async () => {
    const { fixture } = mount(
      fakeApi({
        question: vi.fn(async () =>
          Promise.reject(new HttpErrorResponse({ status: 404 })),
        ),
      }),
    );
    const text = await settle(fixture);
    expect(text).toContain('This question is not public');
    expect(q(fixture, 'open-show')?.getAttribute('href')).toBe('/show/k7f2xm');
    expect(robots()).toBe('noindex');
    expect(canonical()).toBeNull();
  });

  it('no connection offers Retry, which reads again', async () => {
    const question = vi
      .fn()
      .mockRejectedValueOnce(new HttpErrorResponse({ status: 0 }))
      .mockResolvedValueOnce(QUESTION_ANSWER);
    const { fixture } = mount(fakeApi({ question }));
    expect(await settle(fixture)).toContain('We could not open this question');
    expect(robots()).toBe('noindex');
    (
      fixture.nativeElement.querySelector(
        '[data-test="failed"] ion-button',
      ) as HTMLElement
    ).click();
    expect(await settle(fixture)).toContain(QUESTION_ANSWER.question.text);
    expect(question).toHaveBeenCalledTimes(2);
  });

  it('keeps the edge-rendered head while the question loads', async () => {
    const d = document; // the same jsdom document the TestBed hands out
    const link = d.createElement('link');
    link.rel = 'canonical';
    link.href = 'https://askstage.tv/show/k7f2xm/q/' + QID + '/edge-slug';
    d.head.appendChild(link);
    let answer!: (a: PublicQuestionAnswer) => void;
    const { fixture } = mount(
      fakeApi({
        question: vi.fn(
          () => new Promise<PublicQuestionAnswer>((r) => (answer = r)),
        ),
      }),
    );
    fixture.detectChanges();
    await fixture.whenStable();
    expect(canonical()).toBe(link.href);
    expect(robots()).toBeNull();
    answer({
      ...QUESTION_ANSWER,
      question: { ...QUESTION_ANSWER.question, number: undefined },
    });
    const text = await settle(fixture);
    expect(text).not.toContain('Question undefined');
    expect(canonical()).toBe(
      'https://askstage.tv' + QUESTION_ANSWER.question.path,
    );
  });

  it('leaving the page removes the edge JSON-LD with the rest of its head', async () => {
    const d = document; // the same jsdom document the TestBed hands out
    const ld = d.createElement('script');
    ld.type = 'application/ld+json';
    ld.textContent = '{}';
    d.head.appendChild(ld);
    const { fixture } = mount();
    await settle(fixture);
    fixture.destroy();
    expect(
      d.head.querySelector('script[type="application/ld+json"]'),
    ).toBeNull();
  });
});
