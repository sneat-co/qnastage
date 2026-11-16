import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import { choose, el, has, settle } from './planning-fakes.testing';
import { ShowLanguagesPickerComponent } from './show-languages-picker.component';

@Component({
  imports: [ShowLanguagesPickerComponent],
  template: `<askstage-show-languages-picker
    [(value)]="value"
    [disabled]="disabled()"
  />`,
})
class Host {
  readonly value = signal<readonly string[]>(['en']);
  readonly disabled = signal(false);
}

afterEach(() => TestBed.resetTestingModule());

function setup(initial: readonly string[] = ['en']) {
  const fixture = TestBed.createComponent(Host);
  fixture.componentInstance.value.set(initial);
  return fixture;
}

const rows = (f: { nativeElement: unknown }) =>
  [
    ...(f.nativeElement as HTMLElement).querySelectorAll(
      '[data-test="language"]',
    ),
  ].map((r) => r.textContent?.replace(/\s+/g, ' ').trim());

describe('ShowLanguagesPickerComponent', () => {
  it('lists the chosen languages in words, the first marked primary', async () => {
    const f = setup(['de', 'en']);
    await settle(f);
    const text = rows(f).join('|');
    expect(text).toContain('Primary');
    expect(rows(f)).toHaveLength(2);
    expect(rows(f)[0]).toMatch(/^(German|Deutsch)/);
    expect(rows(f).join(' ')).not.toMatch(/\b(de|en)\b/);
  });

  it('adds a language after the others, so the pick order is the order sent', async () => {
    const f = setup(['de']);
    await settle(f);
    choose(f, 'add-language', 'fr');
    await settle(f);
    expect(f.componentInstance.value()).toEqual(['de', 'fr']);
    choose(f, 'add-language', 'de'); // already chosen: ignored
    choose(f, 'add-language', '');
    await settle(f);
    expect(f.componentInstance.value()).toEqual(['de', 'fr']);
  });

  it('makes a language primary by moving it first', async () => {
    const f = setup(['de', 'fr', 'it']);
    await settle(f);
    (
      (f.nativeElement as HTMLElement).querySelectorAll(
        '[data-test="make-primary"]',
      )[1] as HTMLElement
    ).click();
    await settle(f);
    expect(f.componentInstance.value()).toEqual(['it', 'de', 'fr']);
  });

  it('removes a language, but never the last one', async () => {
    const f = setup(['de', 'fr']);
    await settle(f);
    (
      (f.nativeElement as HTMLElement).querySelectorAll(
        '[data-test="remove-language"]',
      )[0] as HTMLElement
    ).click();
    await settle(f);
    expect(f.componentInstance.value()).toEqual(['fr']);
    expect(has(f, 'remove-language')).toBe(false);
  });

  it('stops offering more at five', async () => {
    const f = setup(['de', 'fr', 'it', 'es', 'pt']);
    await settle(f);
    expect(has(f, 'add-language')).toBe(false);
    expect(el(f, 'languages-full').textContent).toContain('up to 5');
  });
});
