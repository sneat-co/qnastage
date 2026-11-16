import { ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import type { BoardView } from '../board/board-sync';
import { usageSummary } from './host-dashboard';
import { UsageSummaryComponent } from './usage-summary.component';

function view(
  rows: { id: string; n: number; votes?: number }[],
  extra: Partial<BoardView> = {},
): BoardView {
  return {
    textShown: true,
    updating: false,
    rows,
    pagesPending: [],
    observed: 1,
    removed: 0,
    listVersion: 1,
    ...extra,
  };
}

function render(
  v: BoardView | undefined,
  ending: boolean,
  failed = false,
): HTMLElement {
  const fixture: ComponentFixture<UsageSummaryComponent> =
    TestBed.createComponent(UsageSummaryComponent);
  fixture.componentRef.setInput('summary', usageSummary(v, failed));
  fixture.componentRef.setInput('ending', ending);
  fixture.detectChanges();
  return fixture.nativeElement as HTMLElement;
}
const text = (el: HTMLElement, id: string) =>
  el.querySelector(`[data-testid="${id}"]`)?.textContent?.trim();

describe('UsageSummaryComponent', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('shows questions and votes, and says call-ins and participants are not shown yet', () => {
    const el = render(
      view([
        { id: 'a', n: 1, votes: 5 },
        { id: 'b', n: 2, votes: 2 },
      ]),
      false,
    );
    expect(el.textContent).toContain('After the show');
    expect(text(el, 'questions')).toBe('2');
    expect(text(el, 'votes')).toBe('7');
    expect(text(el, 'call-ins')).toBe('Not shown yet');
    expect(text(el, 'participants')).toBe('Not shown yet');
    expect(text(el, 'footnote')).toContain('approved ones');
  });

  it('while ending, warns that the figures can change', () => {
    const el = render(view([]), true);
    expect(text(el, 'footnote')).toContain('still being counted');
    expect(text(el, 'questions')).toBe('0');
    expect(text(el, 'votes')).toBe('Not counted yet');
  });

  it('loading: shows no question count, never a 0', () => {
    for (const v of [undefined, view([], { listVersion: -1 })]) {
      const el = render(v, false);
      expect(text(el, 'questions')).toBe('Loading…');
      expect(text(el, 'votes')).toBe('–');
      expect(text(el, 'footnote')).toContain('Loading');
      expect(el.textContent).not.toMatch(/\b0\b/);
    }
  });

  it('failed: says the list could not be read, with no figures', () => {
    const el = render(undefined, false, true);
    expect(text(el, 'questions')).toBe('Unavailable');
    expect(text(el, 'footnote')).toContain('could not be read');
  });

  it('loaded with counts read and none voted shows 0 votes', () => {
    const el = render(view([{ id: 'a', n: 1 }], { countsAsOf: 3 }), false);
    expect(text(el, 'questions')).toBe('1');
    expect(text(el, 'votes')).toBe('0');
  });

  it('formats counts for the locale', () => {
    const el = render(view([{ id: 'a', n: 1, votes: 12345 }]), false);
    expect(text(el, 'votes')).toBe(
      new Intl.NumberFormat(undefined).format(12345),
    );
  });

  it('never uses the word Space', () => {
    expect(render(view([]), false).textContent).not.toMatch(/space/i);
  });
});
