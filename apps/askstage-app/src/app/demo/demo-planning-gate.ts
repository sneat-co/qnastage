// Decides whether the local planning demo is wanted, without importing it:
// localhost with ?demo-plan only (demo-planning.ts).

import type { Provider } from '@angular/core';

type Loc = Pick<Location, 'hostname' | 'search'> | undefined;

export function demoPlanningAsked(location: Loc): boolean {
  if (!location || !['localhost', '127.0.0.1'].includes(location.hostname))
    return false;
  return new URLSearchParams(location.search).get('demo-plan') !== null;
}

/** The planning demo's providers on localhost with ?demo-plan; none elsewhere. */
export async function demoPlanningProviders(
  location: Loc,
): Promise<Provider[]> {
  if (!demoPlanningAsked(location)) return [];
  const { provideDemoPlanning } = await import('./demo-planning');
  return provideDemoPlanning(
    new URLSearchParams(location?.search).get('demo-plan') ?? '',
  );
}
