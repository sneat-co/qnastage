import { TestBed } from '@angular/core/testing';
import { SneatAuthenticatedLifecycle } from '@sneat/app-auth';
import { AUTH_PANEL_UI_CONFIG } from '@sneat/auth-ui';
import { describe, expect, it, vi } from 'vitest';
import { askstageAppEnvironmentConfig } from '../environments/environment';
import {
  askstageAppProviders,
  askstageAuthPanelUiConfig,
  consoleErrorLogger,
} from './askstage-providers';

describe('AskStage root providers (no analytics or error-reporting libraries)', () => {
  it('builds the standard list without throwing', () => {
    expect(askstageAppProviders(askstageAppEnvironmentConfig)).toHaveLength(8);
  });

  it('registers the email, Google and Microsoft only sign-in config', () => {
    TestBed.configureTestingModule({
      providers: [
        ...askstageAppProviders(askstageAppEnvironmentConfig),
        // Keep the test off Firebase: only the token is read.
        { provide: SneatAuthenticatedLifecycle, useValue: { start: vi.fn() } },
      ],
    });
    const config = TestBed.inject(AUTH_PANEL_UI_CONFIG);
    expect(config).toBe(askstageAuthPanelUiConfig);
    expect(config.quickLoginProviders).toEqual(['google.com', 'microsoft.com']);
    expect((config as { showCompanySso?: boolean }).showCompanySso).not.toBe(
      true,
    );
  });

  it('logs errors to the console only', () => {
    const spy = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const e = new Error('x');
    consoleErrorLogger.logError(e, 'failed');
    consoleErrorLogger.logError(e);
    consoleErrorLogger.logErrorHandler('handler')(e);
    consoleErrorLogger.logErrorHandler()(e);
    expect(spy.mock.calls).toEqual([['failed', e], [e], ['handler', e], [e]]);
    spy.mockRestore();
  });
});
