import type { Route } from '@angular/router';
import { SHOW_CODE } from './fixtures';
import {
  proposalProviders,
  publicCurrentProviders,
  studioCurrentProviders,
} from './stub-providers';

const frame = (variant: string, route: Omit<Route, 'path'>): Route => ({
  path: `frame/${variant}`,
  title: `Design · ${variant}`,
  ...route,
});

export const showDesignChildren: Route[] = [
  {
    path: '',
    pathMatch: 'full',
    title: 'Show design prototype',
    loadComponent: () =>
      import('./show-design-shell.component').then(
        (m) => m.ShowDesignShellComponent,
      ),
  },
  // The real audience page (deep import) on today's demo source.
  frame('public-current', {
    providers: publicCurrentProviders(),
    data: { code: SHOW_CODE },
    loadComponent: () =>
      import('./lib-deep').then((m) => m.AudiencePageComponent),
  }),
  // The real host dashboard on today's host demo, other sources stubbed.
  frame('studio-current', {
    providers: studioCurrentProviders(),
    data: { code: SHOW_CODE },
    loadComponent: () =>
      import('./lib-deep').then((m) => m.HostDashboardPageComponent),
  }),
  frame('public-mvp', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/public-mvp.component').then((m) => m.PublicMvpComponent),
  }),
  frame('public-future', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/public-future.component').then(
        (m) => m.PublicFutureComponent,
      ),
  }),
  frame('discovery-current', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/discovery.component').then(
        (m) => m.DiscoveryCurrentComponent,
      ),
  }),
  frame('discovery-future', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/discovery.component').then(
        (m) => m.DiscoveryFutureComponent,
      ),
  }),
  frame('studio-mvp', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/studio-mvp.component').then((m) => m.StudioMvpComponent),
  }),
  frame('studio-future', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/studio-future.component').then(
        (m) => m.StudioFutureComponent,
      ),
  }),
  frame('guest-join', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/guest-join.component').then((m) => m.GuestJoinComponent),
  }),
  frame('question-page', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/question-page.component').then(
        (m) => m.QuestionPageComponent,
      ),
  }),
  frame('channel-link', {
    providers: proposalProviders(),
    loadComponent: () =>
      import('./frames/channel-link.component').then(
        (m) => m.ChannelLinkComponent,
      ),
  }),
];
