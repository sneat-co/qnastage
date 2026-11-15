// Decides whether the local demo source is wanted, without importing it: the
// demo code is loaded with a dynamic import only on localhost with ?demo, so
// it is a separate chunk that a deployed page never downloads (Claude
// review minor 9).

import type { Provider } from '@angular/core';

type Loc = Pick<Location, 'hostname' | 'search'> | undefined;

export function demoAsked(location: Loc): boolean {
  if (!location || !['localhost', '127.0.0.1'].includes(location.hostname))
    return false;
  return new URLSearchParams(location.search).get('demo') !== null;
}

/** The demo providers on localhost with ?demo; none elsewhere, without loading the demo. */
export async function demoProviders(location: Loc): Promise<Provider[]> {
  if (!demoAsked(location)) return [];
  const { provideDemoAudienceSourceIfAsked } =
    await import('./demo-audience-source');
  return provideDemoAudienceSourceIfAsked(location);
}
