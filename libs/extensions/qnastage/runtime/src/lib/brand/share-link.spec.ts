import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ShowCodeEntryComponent } from '../audience/show-code-entry.component';
import { FindAShowPageComponent } from '../audience/find-a-show-page.component';
import { ShareLinkComponent, showURL } from './share-link.component';

afterEach(() => TestBed.resetTestingModule());

function mountShare(nav: { clipboard?: unknown; share?: unknown }) {
  for (const key of ['clipboard', 'share'] as const)
    Object.defineProperty(navigator, key, {
      value: nav[key],
      configurable: true,
      writable: true,
    });
  TestBed.configureTestingModule({ imports: [ShareLinkComponent] });
  const fixture = TestBed.createComponent(ShareLinkComponent);
  fixture.componentRef.setInput('handle', 'alex');
  fixture.componentRef.setInput('slug', '2026-12-20');
  fixture.componentRef.setInput('title', 'Friday Q&A');
  fixture.detectChanges();
  const cmp = fixture.componentInstance as unknown as {
    copy(): Promise<void>;
    share(): Promise<void>;
    said(): string;
    canShare: boolean;
  };
  return { fixture, cmp };
}

describe('ShareLinkComponent (B2)', () => {
  it('copies the canonical show link', async () => {
    const writeText = vi.fn(async () => undefined);
    const { cmp, fixture } = mountShare({ clipboard: { writeText } });
    expect(showURL('alex', '2026-12-20')).toBe(
      'https://askstage.tv/ask/alex/2026-12-20',
    );
    expect(cmp.canShare).toBe(false);
    expect(
      fixture.nativeElement.querySelector('[data-test=share-link]'),
    ).toBeNull();
    await cmp.copy();
    expect(writeText).toHaveBeenCalledWith(
      'https://askstage.tv/ask/alex/2026-12-20',
    );
    expect(cmp.said()).toBe('Link copied');
  });

  it('shows the link to copy by hand when the clipboard is refused', async () => {
    const writeText = vi.fn(async () => {
      throw new Error('denied');
    });
    const { cmp } = mountShare({ clipboard: { writeText } });
    await cmp.copy();
    expect(cmp.said()).toBe(
      'Copy this link: https://askstage.tv/ask/alex/2026-12-20',
    );
  });

  it('opens the share sheet, and stays quiet when the viewer closes it', async () => {
    const share = vi.fn(async () => undefined);
    const { cmp, fixture } = mountShare({ share });
    expect(
      fixture.nativeElement.querySelector('[data-test=share-link]'),
    ).not.toBeNull();
    await cmp.share();
    expect(share).toHaveBeenCalledWith({
      title: 'Friday Q&A',
      text: 'Ask and vote on the questions',
      url: 'https://askstage.tv/ask/alex/2026-12-20',
    });
    share.mockRejectedValueOnce(
      Object.assign(new Error('x'), { name: 'AbortError' }),
    );
    await cmp.share();
    expect(cmp.said()).toBe('');
    share.mockRejectedValueOnce(new Error('not allowed'));
    await cmp.share();
    expect(cmp.said()).toContain('Copy this link');
  });
});

describe('Find a show (A5) and the shared entry', () => {
  function mountEntry() {
    TestBed.configureTestingModule({
      imports: [ShowCodeEntryComponent],
      providers: [provideRouter([])],
    });
    const navigate = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);
    const fixture = TestBed.createComponent(ShowCodeEntryComponent);
    fixture.detectChanges();
    const cmp = fixture.componentInstance as unknown as {
      onInput(ev: Event): void;
      go(): void;
      $touched(): boolean;
    };
    const type = (value: string) =>
      cmp.onInput(new CustomEvent('ionInput', { detail: { value } }));
    return { fixture, cmp, navigate, type };
  }

  it('opens /ask/{handle}/{slug} from a pasted Ask link or handle/slug', () => {
    const { cmp, navigate, type } = mountEntry();
    type('askstage.tv/ask/Alex/2026-12-20');
    cmp.go();
    expect(navigate).toHaveBeenCalledWith('/ask/alex/2026-12-20');
  });

  it('opens /ask/{handle} when only a creator handle is entered', () => {
    const { cmp, navigate, type } = mountEntry();
    type('@alex');
    cmp.go();
    expect(navigate).toHaveBeenCalledWith('/ask/alex');
  });

  it('opens dynamic CTA shortcuts like alex/live and alex/next', () => {
    const { cmp, navigate, type } = mountEntry();
    type('alex/live');
    cmp.go();
    expect(navigate).toHaveBeenCalledWith('/ask/alex/live');
  });

  it('refuses a malformed entry without navigating', () => {
    const { cmp, navigate, type, fixture } = mountEntry();
    type('alex/2026/extra');
    expect(cmp.$touched()).toBe(true);
    cmp.go();
    fixture.detectChanges();
    expect(navigate).not.toHaveBeenCalled();
  });

  it('renders the Find a show page with the code entry and the way to Studio', () => {
    TestBed.configureTestingModule({
      imports: [FindAShowPageComponent],
      providers: [provideRouter([])],
    });
    const fixture = TestBed.createComponent(FindAShowPageComponent);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('qnastage-show-code-entry')).not.toBeNull();
    expect(el.querySelector('[data-test=studio]')?.getAttribute('href')).toBe(
      '/studio',
    );
  });
});
