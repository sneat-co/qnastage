import { Provider } from '@angular/core';

// The extension's single root register function. The audience page's
// services are route-scoped (askstageRoutes), so nothing is bound at the root
// yet; host-side services join here when the host slice lands.
export function provideAskstage(): Provider[] {
  return [];
}
