import { Route } from '@angular/router';
import { sneatAuthGuard } from '@sneat/auth-core';
import {
  askstagePlanningRoutes,
  askstageRoutes,
} from '@sneat/extension-askstage';

export const appRoutes: Route[] = [
  {
    // Public landing: enter the show code seen on the stream.
    path: '',
    pathMatch: 'full',
    loadComponent: () =>
      import('./home/askstage-home-page.component').then(
        (m) => m.AskstageHomePageComponent,
      ),
  },
  {
    // sneat-auth-menu-item navigates here on sign-out.
    path: 'signed-out',
    pathMatch: 'full',
    redirectTo: '',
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
  // Planning: /shows, /shows/new, /{code}/edit, and /{code} for a plan its
  // Space's owner or admin opens. Before askstageRoutes: a plan shares the
  // audience page's address, and everyone else falls through to it.
  ...askstagePlanningRoutes,
  // askstage.tv/{code}: the audience's show page.
  ...askstageRoutes,
];
