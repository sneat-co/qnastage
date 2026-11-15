import { TestBed } from '@angular/core/testing';
import { AnalyticsService } from '@sneat/core';
import { describe, expect, it, vi } from 'vitest';
import { askstageAppEnvironmentConfig } from '../environments/environment';
import { noAnalytics, withoutAnalytics } from './no-analytics';

describe('no analytics on the AskStage app (review M6)', () => {
  it('has no analytics IDs in the config', () => {
    const c = askstageAppEnvironmentConfig as unknown as Record<
      string,
      unknown
    > & {
      firebaseConfig: Record<string, unknown>;
    };
    // appEnvironmentConfig fills in the placeholder that turns Firebase Analytics off.
    expect([undefined, 'G-PROVIDE_IF_NEEDED']).toContain(
      c.firebaseConfig['measurementId'],
    );
    expect(c['posthog']).toBeUndefined();
    expect(c['googleAnalytics']).toBeUndefined();
  });

  it('overrides an analytics service provided earlier', () => {
    const real = {
      logEvent: vi.fn(),
      identify: vi.fn(),
      loggedOut: vi.fn(),
      setCurrentScreen: vi.fn(),
    };
    TestBed.configureTestingModule({
      providers: withoutAnalytics([
        { provide: AnalyticsService, useValue: real },
      ]),
    });
    const a = TestBed.inject(AnalyticsService);
    expect(a).toBe(noAnalytics);
    a.logEvent('$pageview', { page_path: '/k7f2xm' });
    a.identify('u');
    a.loggedOut();
    a.setCurrentScreen('x');
    expect(real.logEvent).not.toHaveBeenCalled();
  });
});
