import { ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import { usageSummary } from './host-dashboard';
import { UsageSummaryComponent } from './usage-summary.component';

function render(
  rows: Parameters<typeof usageSummary>[0],
  ending: boolean,
): HTMLElement {
  const fixture: ComponentFixture<UsageSummaryComponent> =
    TestBed.createComponent(UsageSummaryComponent);
  fixture.componentRef.setInput('summary', usageSummary(rows));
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
      [
        { id: 'a', n: 1, votes: 5 },
        { id: 'b', n: 2, votes: 2 },
      ],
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
    const el = render([], true);
    expect(text(el, 'footnote')).toContain('still being counted');
    expect(text(el, 'questions')).toBe('0');
    expect(text(el, 'votes')).toBe('Not counted yet');
  });

  it('never uses the word Space', () => {
    expect(render([], false).textContent).not.toMatch(/space/i);
  });
});
