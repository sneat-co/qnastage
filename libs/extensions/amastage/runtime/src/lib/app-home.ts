import { InjectionToken } from '@angular/core';

/** Router URL for returning to the app, independently of the marketing site. */
export const AMASTAGE_APP_HOME = new InjectionToken<string>(
  'AMASTAGE_APP_HOME',
  {
    providedIn: 'root',
    factory: () => '/',
  },
);
