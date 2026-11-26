import { purchaseEntryGuard } from './checkout/checkout-admission';
import { Route } from '@angular/router';
import { sneatAuthGuard } from '@sneat/auth-core';
import {
  qnastagePlanningRoutes,
  qnastageRoutes,
} from '@sneat/extension-qnastage';
// `false` in production builds (Angular's build define), so the dev-only
// route below and its lazy import are removed at build time.
declare const ngDevMode: unknown;

export const appRoutes: Route[] = [
  {
    // In-app Home stays in the application; the public site owns origin '/'.
    path: '',
    pathMatch: 'full',
    redirectTo: '/app',
  },
  {
    // Public code entry, independent of the document's asset base.
    path: 'app',
    pathMatch: 'full',
    loadComponent: () =>
      import('./home/qnastage-home-page.component').then(
        (m) => m.QnastageHomePageComponent,
      ),
  },
  {
    path: 'ask/qnastage',
    pathMatch: 'full',
    data: { title: 'Ask the QnAStage team' },
    loadComponent: () =>
      import('./ask/team-ask-page.component').then(
        (m) => m.TeamAskPageComponent,
      ),
  },
  {
    path: 'checkout',
    pathMatch: 'full',
    data: { title: 'Checkout' },
    loadComponent: () =>
      import('./checkout/checkout-page.component').then(
        (m) => m.CheckoutPageComponent,
      ),
  },
  {
    path: 'purchases',
    pathMatch: 'full',
    canActivate: [purchaseEntryGuard],
    runGuardsAndResolvers: 'paramsOrQueryParamsChange',
    data: { title: 'Show purchases' },
    loadComponent: () =>
      import('./purchases/purchases-page.component').then(
        (m) => m.PurchasesPageComponent,
      ),
  },
  {
    // "Host your AMA" on qnastage.tv: channel, sign-in in place, first show.
    // Public: sign-in happens on the page, at submit.
    path: 'start',
    pathMatch: 'full',
    data: { title: 'Host your AMA' },
    loadComponent: () =>
      import('./start/start-page.component').then((m) => m.StartPageComponent),
  },
  {
    // sneat-auth-menu-item navigates here on sign-out.
    path: 'signed-out',
    pathMatch: 'full',
    redirectTo: '/app',
  },
  {
    // User profile (linked auth accounts, country), from the side menu.
    path: 'my',
    loadComponent: () =>
      import('./my/my-profile-page.component').then(
        (m) => m.MyProfilePageComponent,
      ),
    canActivate: [sneatAuthGuard],
    data: { title: 'My profile' },
  },
  {
    // The platform admin's page. The server refuses everyone else (403).
    path: 'admin',
    pathMatch: 'full',
    loadComponent: () =>
      import('./admin/admin-page.component').then((m) => m.AdminPageComponent),
    canActivate: [sneatAuthGuard],
    data: { title: 'Admin' },
  },
  {
    // A free-show code's claim page; the admin sends its link (/admin).
    path: 'free/:code',
    loadComponent: () =>
      import('./free/free-shows-page.component').then(
        (m) => m.FreeShowsPageComponent,
      ),
    canActivate: [sneatAuthGuard],
    data: { title: 'Free shows' },
  },
  // Dev-only design prototype at /dev/show-design, localhost only.
  ...(typeof ngDevMode === 'undefined' || ngDevMode
    ? [
        {
          path: 'dev/show-design',
          canMatch: [
            () =>
              ['localhost', '127.0.0.1'].includes(
                globalThis.location?.hostname,
              ),
          ],
          loadChildren: () =>
            import('./dev/show-design/show-design.routes').then(
              (m) => m.devShowDesignRoutes,
            ),
        },
      ]
    : []),
  // Planning: /shows, /shows/new, /show/{code}/edit, and /show/{code} for a plan its
  // Space's owner or admin opens. Before qnastageRoutes: a plan shares the
  // audience page's address, and everyone else falls through to it.
  ...qnastagePlanningRoutes,
  // qnastage.tv/show/{code}: the audience's show page.
  ...qnastageRoutes,
];
