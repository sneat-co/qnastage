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

  it('offers only email, Google and Microsoft sign-in', () => {
    expect(askstageAuthPanelUiConfig.quickLoginProviders).toEqual([
      'google.com',
      'microsoft.com',
    ]);
    // 'telegram' is not in the allowlist, so the panel never renders it.
    expect(askstageAuthPanelUiConfig.quickLoginProviders).not.toContain(
      'telegram',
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
