import { purchaseEntryGuard } from './checkout/checkout-admission';
import { Route } from '@angular/router';
import { sneatAuthGuard } from '@sneat/auth-core';
import {
  askstagePlanningRoutes,
  askstageRoutes,
} from '@sneat/extension-askstage';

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
      import('./home/askstage-home-page.component').then(
        (m) => m.AskstageHomePageComponent,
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
  // Planning: /shows, /shows/new, /show/{code}/edit, and /show/{code} for a plan its
  // Space's owner or admin opens. Before askstageRoutes: a plan shares the
  // audience page's address, and everyone else falls through to it.
  ...askstagePlanningRoutes,
  // askstage.tv/show/{code}: the audience's show page.
  ...askstageRoutes,
];
