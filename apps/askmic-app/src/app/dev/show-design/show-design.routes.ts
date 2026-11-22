// Dev-only design prototype at /dev/show-design (mock spec 2026-11-19).
// app.routes.ts registers it only in dev builds (ngDevMode) and only on
// localhost; this second gate repeats the hostname check for every child.
// Remove by deleting this folder and the one entry in app.routes.ts.
import type { Route } from '@angular/router';
import { showDesignChildren } from './show-design.children';

/** Never match outside a local machine. */
export function localhostOnly(
  location: Pick<Location, 'hostname'> | undefined = globalThis.location,
): boolean {
  return !!location && ['localhost', '127.0.0.1'].includes(location.hostname);
}

export const devShowDesignRoutes: Route[] = [
  {
    path: '',
    canMatch: [() => localhostOnly()],
    children: showDesignChildren,
  },
];
