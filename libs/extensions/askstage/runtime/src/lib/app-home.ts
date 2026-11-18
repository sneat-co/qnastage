import { InjectionToken } from '@angular/core';

/** Router URL for returning to the app, independently of the marketing site. */
export const ASKSTAGE_APP_HOME = new InjectionToken<string>(
  'ASKSTAGE_APP_HOME',
  {
    providedIn: 'root',
    factory: () => '/',
  },
);
