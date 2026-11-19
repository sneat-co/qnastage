import { SHOW_CODE_PATTERN } from '@sneat/extension-askstage';
import { askstageRouterRoutes } from './app-router';

// P-4 (docs/studio-show-design/architecture.md, "Collision check"): a static
// path word must never read as a show code, or /studio/show/new could open a
// show called "new". Rule kept: every static word has a vowel or a length
// other than 6, so it fails the code pattern.
describe('static route segments are never show codes', () => {
  const planned = [
    // Phase A and later routes that are not built yet (R6c, P3, AP-7).
    'live',
    'upcoming',
    'youtube',
    'twitch',
    'profile',
    'q',
    'edit',
    'new',
  ];

  it('holds for every static segment of the registered routes', () => {
    const words = new Set<string>(planned);
    for (const route of askstageRouterRoutes)
      for (const word of (route.path ?? '').split('/'))
        if (word && !word.startsWith(':') && word !== '**') words.add(word);
    expect(words.has('studio')).toBe(true);
    expect(words.has('shows')).toBe(true);
    for (const word of words)
      expect({
        word,
        code: SHOW_CODE_PATTERN.test(word.toLowerCase()),
      }).toEqual({
        word,
        code: false,
      });
  });
});
