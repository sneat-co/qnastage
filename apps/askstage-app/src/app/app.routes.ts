import { Route } from '@angular/router';
import { sneatAuthGuard } from '@sneat/auth-core';
import { askstageRoutes } from '@sneat/extension-askstage';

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
  // askstage.tv/{code}: the audience's show page.
  ...askstageRoutes,
];
