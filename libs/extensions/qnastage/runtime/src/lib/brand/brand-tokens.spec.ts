// @vitest-environment node
// #14 review: the app's theme follows qnastage.tv's site.css tokens, and the
// placeholder meets WCAG AA (4.5:1) on every surface it sits on.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const theme = readFileSync(
  join(
    __dirname,
    '../../../../../../../apps/qnastage-app/src/qnastage-theme.scss',
  ),
  'utf8',
);
const token = (name: string) =>
  new RegExp(`--${name}:\\s*([^;]+);`).exec(theme)?.[1].trim();

function luminance(hex: string): number {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
  const [r, g, b] = c.map((x) =>
    x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4,
  );
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
const contrast = (a: string, b: string) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};

describe('QnAStage theme tokens (site.css)', () => {
  it('placeholder is site.css --phonesub and meets AA on bg, surface and panel', () => {
    expect(token('ion-placeholder-color')).toBe('var(--qnastage-sub)');
    const sub = token('qnastage-sub') as string;
    expect(sub).toBe('#6a5271');
    for (const bg of ['qnastage-bg', 'qnastage-surface', 'qnastage-panel'])
      expect(contrast(sub, token(bg) as string), bg).toBeGreaterThanOrEqual(
        4.5,
      );
  });

  it('borders use site.css --line; cards use its radius and shadow', () => {
    expect(token('qnastage-line')).toBe('#d9c9dc');
    expect(token('ion-border-color')).toBe('var(--qnastage-line)');
    expect(token('qnastage-radius')).toBe('26px');
    expect(token('qnastage-shadow')).toBe('0 14px 30px #59366b1f');
    expect(theme).toMatch(
      /ion-card \{\s*border: 1px solid var\(--qnastage-line\);\s*border-radius: var\(--qnastage-radius\);\s*box-shadow: var\(--qnastage-shadow\);/,
    );
  });

  it('Ionic colours reference the brand tokens instead of repeating hex values', () => {
    for (const [ionic, brand] of [
      ['ion-background-color', 'qnastage-bg'],
      ['ion-text-color', 'qnastage-ink'],
      ['ion-color-primary', 'qnastage-accent'],
      ['ion-color-medium', 'qnastage-muted'],
      ['ion-color-light', 'qnastage-panel'],
    ])
      expect(token(ionic)).toBe(`var(--${brand})`);
  });
});
