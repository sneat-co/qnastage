import { codeFrom } from './askmic-home-page.component';

describe('codeFrom', () => {
  it('takes a bare code, a short address or a full link', () => {
    expect(codeFrom('k7f2xm')).toBe('k7f2xm');
    expect(codeFrom(' askmic.tv/K7F2XM ')).toBe('k7f2xm');
    expect(codeFrom('https://askmic.tv/k7f2xm/')).toBe('k7f2xm');
  });

  it('refuses anything that is not a show code', () => {
    expect(codeFrom('')).toBeUndefined();
    expect(codeFrom('hello')).toBeUndefined();
    expect(codeFrom('askmic.tv/abcdef')).toBeUndefined();
  });
});
