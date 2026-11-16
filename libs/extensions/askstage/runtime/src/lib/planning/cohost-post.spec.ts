import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cohostPostText, languageWords } from './cohost-post';
import { CohostPostComponent } from './cohost-post.component';
import { ASKSTAGE_TIME_ZONE } from './plan-dates';
import type { PlannedShow } from './planning-api';
import {
  DATED_SHOW,
  el,
  GOLDEN_SHOW,
  has,
  PUBLISHED_SHOW,
  settle,
} from './planning-fakes.testing';

const CTX = {
  zone: 'Europe/London',
  locale: 'en-GB',
  language: 'English',
  origin: 'https://askstage.tv',
};

function mount(show: PlannedShow) {
  TestBed.configureTestingModule({
    providers: [{ provide: ASKSTAGE_TIME_ZONE, useValue: 'Europe/London' }],
  });
  const fixture = TestBed.createComponent(CohostPostComponent);
  fixture.componentRef.setInput('show', show);
  return fixture;
}

async function open(fixture: ReturnType<typeof mount>) {
  await settle(fixture);
  el(fixture, 'cohost-toggle').click();
  await settle(fixture);
}

afterEach(() => {
  TestBed.resetTestingModule();
  vi.unstubAllGlobals();
});

describe('cohostPostText', () => {
  it('for a plan: title, topic, date and length in the viewer zone, language, duties, no link', () => {
    expect(cohostPostText(DATED_SHOW, CTX)).toBe(
      [
        'Co-host wanted for a live Q&A: AMA: home studios',
        '',
        'About the show',
        'We talk about home studios.',
        '',
        'When: Sun, 22 Nov 2026, 20:30 GMT (Europe/London)',
        'Length: 45 min',
        'Language: English',
        '',
        'What a co-host does',
        '- Reads the audience questions as they come in',
        '- Picks the best ones for the host',
        '- Keeps the pace of the show',
      ].join('\n'),
    );
  });

  it('for a published show: adds the public page link', () => {
    expect(cohostPostText(PUBLISHED_SHOW, CTX)).toMatch(
      /\n\nShow page: https:\/\/askstage\.tv\/rc8zf4$/,
    );
  });

  it('shows the date in the viewer zone, not UTC', () => {
    const text = cohostPostText(DATED_SHOW, { ...CTX, zone: 'Asia/Tokyo' });
    expect(text).toContain('Mon, 23 Nov 2026, 05:30 GMT+9 (Asia/Tokyo)');
  });

  it('an undated plan says the date is to be confirmed', () => {
    const text = cohostPostText(GOLDEN_SHOW, CTX);
    expect(text).toContain('When: date to be confirmed');
    expect(text).not.toContain('Length:');
  });

  it('never says "Space"', () => {
    for (const s of [GOLDEN_SHOW, DATED_SHOW, PUBLISHED_SHOW]) {
      expect(cohostPostText(s, CTX)).not.toMatch(/space/i);
    }
  });

  it('names the language in words, falling back to English', () => {
    expect(languageWords('de-DE')).toBe('German');
    expect(languageWords('en-GB')).toBe('English');
    expect(languageWords(undefined)).toBe('English');
    expect(languageWords('not a tag!')).toBe('English');
  });
});

describe('CohostPostComponent', () => {
  it('is closed at first with the plan nudge; opening shows the text and the neutral line', async () => {
    const fixture = mount(DATED_SHOW);
    await settle(fixture);
    expect(el(fixture, 'cohost-nudge').textContent).toContain(
      'Want a co-host?',
    );
    expect(has(fixture, 'cohost-text')).toBe(false);
    await open(fixture);
    expect(el(fixture, 'cohost-text').textContent).toContain('Co-host wanted');
    expect(el(fixture, 'cohost-hint').textContent).toContain(
      'Post it on any freelance site.',
    );
    expect(fixture.nativeElement.querySelector('a[href]')).toBeNull();
  });

  it('after publish the nudge changes and the text carries the link', async () => {
    const fixture = mount(PUBLISHED_SHOW);
    await open(fixture);
    expect(el(fixture, 'cohost-nudge').textContent).toContain(
      'Your show is public',
    );
    expect(el(fixture, 'cohost-text').textContent).toContain(
      'askstage.tv/rc8zf4',
    );
  });

  it('Copy writes the shown text to the clipboard and says Copied', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', {
      language: 'en-GB',
      clipboard: { writeText },
    });
    const fixture = mount(DATED_SHOW);
    await open(fixture);
    const shown = el(fixture, 'cohost-text').textContent;
    el(fixture, 'cohost-copy').click();
    await settle(fixture);
    expect(writeText).toHaveBeenCalledWith(shown);
    expect(el(fixture, 'cohost-copy').getAttribute('aria-label')).toBe(
      'Copied',
    );
  });

  it('the copy icon button sits inside the post panel, is labelled, and swaps back after 2 s', async () => {
    vi.stubGlobal('navigator', {
      language: 'en-GB',
      clipboard: { writeText: vi.fn().mockResolvedValue(undefined) },
    });
    const fixture = mount(DATED_SHOW);
    await open(fixture);
    const btn = el(fixture, 'cohost-copy');
    // Ionic moves aria-label from the host to its inner button, so the state
    // is read from data-state.
    expect(btn.dataset['state']).toBe('idle');
    expect(btn.closest('.panel')).toBe(
      el(fixture, 'cohost-text').parentElement,
    );
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      btn.click();
      await Promise.resolve();
      await Promise.resolve();
      fixture.detectChanges();
      expect(btn.dataset['state']).toBe('copied');
      vi.advanceTimersByTime(2000);
      fixture.detectChanges();
      expect(btn.dataset['state']).toBe('idle');
    } finally {
      vi.useRealTimers();
    }
  });

  it('a refused copy says so instead of failing silently', async () => {
    vi.stubGlobal('navigator', {
      language: 'en-GB',
      clipboard: { writeText: vi.fn().mockRejectedValue(new Error('no')) },
    });
    const fixture = mount(DATED_SHOW);
    await open(fixture);
    el(fixture, 'cohost-copy').click();
    await settle(fixture);
    expect(el(fixture, 'cohost-copy-failed').textContent).toContain(
      'Copy did not work',
    );
  });

  it('is absent for a cancelled show', async () => {
    const fixture = mount({ ...PUBLISHED_SHOW, state: 'cancelled' });
    await settle(fixture);
    expect(has(fixture, 'cohost')).toBe(false);
  });

  it('switches its animation off under reduced motion', () => {
    const styles = (
      CohostPostComponent as unknown as {
        ɵcmp: { styles: string[] };
      }
    ).ɵcmp.styles;
    expect(styles.join('')).toMatch(
      /@media \(prefers-reduced-motion: reduce\)[^]*animation:\s*none/,
    );
  });
});
