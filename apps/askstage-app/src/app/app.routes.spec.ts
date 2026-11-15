import { UrlSegment } from '@angular/router';
import { showCodeMatcher } from '@sneat/extension-askstage';
import { appRoutes } from './app.routes';

const seg = (...paths: string[]) => paths.map((p) => new UrlSegment(p, {}));

describe('appRoutes', () => {
  it('serves the public code-entry page at the root', () => {
    const root = appRoutes.find((r) => r.path === '');
    expect(root?.pathMatch).toBe('full');
    expect(root?.canActivate).toBeUndefined();
    expect(typeof root?.loadComponent).toBe('function');
  });

  it('mounts the audience page at askstage.tv/{code}', () => {
    const show = appRoutes.find((r) => r.matcher === showCodeMatcher);
    expect(typeof show?.loadComponent).toBe('function');
  });

  it('matches only 6-character show codes from the Sheet D alphabet', () => {
    expect(showCodeMatcher(seg('k7f2xm'))?.posParams?.['code'].path).toBe('k7f2xm');
    expect(showCodeMatcher(seg('K7F2XM'))?.posParams?.['code'].path).toBe('k7f2xm');
    expect(showCodeMatcher(seg('login'))).toBeNull();
    expect(showCodeMatcher(seg('abcdef'))).toBeNull(); // vowels are not in the alphabet
    expect(showCodeMatcher(seg('k7f2x1'))).toBeNull(); // 1 is not in the alphabet
    expect(showCodeMatcher(seg('k7f2xm', 'x'))).toBeNull();
  });
});
