import { appEnvironmentConfig } from '@sneat/app';
import { IEnvironmentConfig } from '@sneat/core';

// Single environment for the AMAStage app — fail-safe by construction. appEnvironmentConfig
// returns this production config on every deployed domain and the Firebase
// emulator config only on localhost (decided at runtime from the hostname). No
// environment.prod.ts / fileReplacements: a mis-built or mis-deployed bundle can
// never point real users at the emulator.
//
// Reuses the shared sneat production Firebase project (sneat-eur3-1): the AMAStage app
// shares auth, spaces and Firestore with the rest of the sneat ecosystem.
export const amastageAppEnvironmentConfig: IEnvironmentConfig =
  appEnvironmentConfig({
    production: true,
    agents: {},
    firebaseConfig: {
      projectId: 'sneat-eur3-1',
      appId: '1:588648831063:web:303af7e0c5f8a7b10d6b12',
      apiKey: 'AIzaSyCeQu1WC182yD0VHrRm4nHUxVf27fY-MLQ',
      // The shared production config defaults to Firebase-hosted auth.sneat.co,
      // which serves the redirect handler for AMAStage's Cloudflare-hosted app.
      messagingSenderId: '588648831063',
      // No measurementId, no posthog, no googleAnalytics: the public show page
      // sends no analytics until a consent design covers it (review M6). See
      // app/no-analytics.ts.
    },
    // Popup sign-in. The authDomain is the cross-site auth.sneat.co, and
    // browsers that partition cross-site storage (Chrome, Safari) drop a
    // redirect sign-in's result (redirect-result-empty on amastage.tv). A
    // popup hands the result back to this page directly.
    signInMethod: 'popup',
  });
