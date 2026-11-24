import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { AmastageSiteFooterComponent } from './amastage-site-footer.component';

describe('#14 review: footer landmarks', () => {
  it('puts the site links in a labelled nav landmark', () => {
    const f = TestBed.createComponent(AmastageSiteFooterComponent);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    const nav = el.querySelector('nav');
    expect(nav?.getAttribute('aria-label')).toBe('AMAStage.tv');
    expect(nav?.querySelectorAll('a').length).toBeGreaterThanOrEqual(6);
    expect(el.querySelector('ul[aria-label]')).toBeNull();
  });
});
