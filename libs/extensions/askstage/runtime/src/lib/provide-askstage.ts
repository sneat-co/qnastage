import type { EnvironmentProviders, Provider } from '@angular/core';
import { provideViewerDraftsGuard } from './audience/viewer-drafts';

// The extension's single root register function. The audience page's
// services are route-scoped (askstageRoutes); at the root only the guard that
// forgets a viewer's kept drafts on a sign-out or account switch.
export function provideAskstage(): (Provider | EnvironmentProviders)[] {
  return [provideViewerDraftsGuard()];
}
