// @vitest-environment node
// Sneat card rule (#12 review 4): every card header divider is color="light".
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

describe('audience page card headers', () => {
  it('uses ion-item-divider color="light" everywhere', () => {
    const html = readFileSync(
      join(__dirname, 'audience-page.component.html'),
      'utf8',
    );
    const dividers = html.match(/<ion-item-divider[^>]*>/g) ?? [];
    expect(dividers.length).toBeGreaterThan(3);
    for (const d of dividers) expect(d).toContain('color="light"');
  });
});
