import type { EnvironmentProviders, Provider } from '@angular/core';
import { provideViewerDraftsGuard } from './audience/viewer-drafts';
import { ASKSTAGE_HOST_BROADCAST_WORDING } from './host/host-broadcast-source';
import { HOST_BROADCAST_NOTICE } from './host/host-broadcast-notice';

// The extension's single root register function. The audience page's
// services are route-scoped (askstageRoutes); at the root only the guard that
// forgets a viewer's kept drafts on a sign-out or account switch, and the
// host broadcast consent notice the host panel shows before consent.
export function provideAskstage(): (Provider | EnvironmentProviders)[] {
  return [
    provideViewerDraftsGuard(),
    {
      provide: ASKSTAGE_HOST_BROADCAST_WORDING,
      useValue: HOST_BROADCAST_NOTICE,
    },
  ];
}
