// Route-level stubs for the dev-only prototype: every source a mounted real
// component could reach is replaced, and the API client itself is replaced by
// one that refuses every call (and records it), so nothing leaves the page.
import {
  type EnvironmentProviders,
  Injectable,
  provideEnvironmentInitializer,
  type Provider,
} from '@angular/core';
import { SneatApiService } from '@sneat/api';
import {
  ASKSTAGE_AUDIENCE_SOURCE,
  ASKSTAGE_AUDIENCE_VIEWER,
  ASKSTAGE_HOST_SOURCE,
  ASKSTAGE_SUPPORT_EMAIL,
  type AudienceViewer,
} from '@sneat/extension-askstage';
import { type Observable, of, throwError } from 'rxjs';
import { DemoAudienceSource } from '../../demo/demo-audience-source';
import { DemoHostShow } from '../../demo/demo-host-source';
import {
  CHANNELS_ANSWER,
  frameParams,
  SHOW_CODE,
  SHOW_TITLE,
} from './fixtures';
import {
  ASKSTAGE_BROADCAST_CONSENT_SOURCE,
  ASKSTAGE_CALL_IN_PROMPT_SOURCE,
  ASKSTAGE_CALL_IN_SOURCE,
  ASKSTAGE_CALL_IN_TURN_SOURCE,
  ASKSTAGE_HOST_BROADCAST_SOURCE,
  GoLiveRefused,
  ParticipantClipApi,
  type PlannedShow,
  SneatRoomAdmissionSource,
  VideoStartSource,
  ViewerRoleSource,
  ViewerRolesSource,
} from './lib-deep';

declare global {
  interface Window {
    /** Every API call a mounted component tried; the prototype refuses them all. */
    __showDesignBlocked?: string[];
  }
}

const OFFLINE = 'Prototype: fixture data only, no API';

function refuse(endpoint: string): Observable<never> {
  (globalThis.window.__showDesignBlocked ??= []).push(endpoint);
  return throwError(() =>
    Object.assign(new Error(OFFLINE), {
      status: 503,
      error: { error: { code: 'prototype_offline', message: OFFLINE } },
    }),
  );
}

/** Refuses every call without touching the network. */
@Injectable()
export class RefusingApiService {
  get(endpoint: string) {
    return refuse(endpoint);
  }
  getAsAnonymous(endpoint: string) {
    return refuse(endpoint);
  }
  post(endpoint: string) {
    return refuse(endpoint);
  }
  postAsAnonymous(endpoint: string) {
    return refuse(endpoint);
  }
  put(endpoint: string) {
    return refuse(endpoint);
  }
  delete(endpoint: string) {
    return refuse(endpoint);
  }
}

const rejected = (what: string) => () =>
  Promise.reject(new Error(`${OFFLINE} (${what})`));
const now = () => new Date().toISOString();

export const FIXTURE_PLANNED_SHOW: PlannedShow = {
  id: 'show-fixture',
  spaceID: 'space-fixture',
  code: SHOW_CODE,
  title: SHOW_TITLE,
  description: '',
  state: 'scheduled',
  level: { kind: 'video' },
} as PlannedShow;

/** Fixture go-live picker: one YouTube channel, saved landscape + portrait, 8 presets. */
export const fixtureVideoStartSource: Pick<
  VideoStartSource,
  'resolve' | 'channels' | 'start'
> = {
  resolve: async () => FIXTURE_PLANNED_SHOW,
  channels: async () => CHANNELS_ANSWER,
  start: async () => {
    throw new GoLiveRefused(
      'Simulated: the prototype never goes live or streams.',
    );
  },
};

const signedOut: AudienceViewer = {
  signedIn: of(false),
  userID: of(undefined),
  displayName: of(undefined),
  fullAccountID: of(undefined),
};

const host: AudienceViewer = {
  signedIn: of(true),
  userID: of('demo-staff'),
  displayName: of('Demo host'),
  fullAccountID: of('demo-staff'),
};

/** Everything a mounted real page could reach, refused or answered from fixtures. */
function isolation(): Provider[] {
  return [
    { provide: SneatApiService, useClass: RefusingApiService },
    { provide: ASKSTAGE_SUPPORT_EMAIL, useValue: 'support@example.test' },
    { provide: VideoStartSource, useValue: fixtureVideoStartSource },
    {
      provide: SneatRoomAdmissionSource,
      useValue: {
        enter: async () => ({ outcome: 'refused', reason: 'prototype' }),
      },
    },
    {
      provide: ViewerRolesSource,
      useValue: {
        list: async () => ({ viewers: [], limit: 20 }),
        contacts: async () => [],
        grant: rejected('grant'),
        revoke: rejected('revoke'),
      },
    },
    { provide: ViewerRoleSource, useValue: { isViewer: async () => false } },
    {
      provide: ASKSTAGE_HOST_BROADCAST_SOURCE,
      useValue: {
        status: rejected('broadcast status'),
        enter: rejected('broadcast enter'),
      },
    },
    {
      provide: ASKSTAGE_CALL_IN_SOURCE,
      useValue: {
        offer: rejected('offer'),
        own: async () => null,
        offers: async () => ({ offers: [] }),
      },
    },
    {
      provide: ASKSTAGE_CALL_IN_PROMPT_SOURCE,
      useValue: {
        read: async () => ({ serverTime: now(), stageRev: 0, prompt: null }),
        send: rejected('prompt'),
      },
    },
    {
      provide: ASKSTAGE_CALL_IN_TURN_SOURCE,
      useValue: {
        read: async () => ({ serverTime: now(), stageRev: 0, turn: null }),
        send: rejected('turn'),
      },
    },
    {
      provide: ASKSTAGE_BROADCAST_CONSENT_SOURCE,
      useValue: { read: rejected('consent'), withdraw: rejected('withdraw') },
    },
    {
      provide: ParticipantClipApi,
      useValue: {
        choose: () => refuse('clip choose'),
        check: () => refuse('clip check'),
        discard: () => refuse('clip discard'),
        send: () => refuse('clip send'),
        upload: rejected('clip upload'),
      },
    },
  ];
}

const AUDIENCE_SCENARIO: Record<string, string> = {
  scheduled: 'scheduled',
  preparing: 'scheduled',
  live: 'live',
  ended: 'ended',
};

/** The real audience page on today's demo source, signed out. */
export function publicCurrentProviders(): Provider[] {
  return [
    ...isolation(),
    {
      provide: ASKSTAGE_AUDIENCE_SOURCE,
      useFactory: () =>
        new DemoAudienceSource(AUDIENCE_SCENARIO[frameParams().state]),
    },
    { provide: ASKSTAGE_AUDIENCE_VIEWER, useValue: signedOut },
  ];
}

/** Today's host demo has no "room open" state: preparing shows the scheduled dashboard. */
const HOST_SCENARIO: Record<string, string> = {
  scheduled: 'scheduled',
  preparing: 'scheduled',
  live: 'live',
  ended: 'ended',
};

/**
 * Blocks the dashboard's "Open video room" (it would mount the Daily room) with
 * a capture-phase listener; the page itself is not modified.
 */
function blockVideoRoom(): EnvironmentProviders {
  return provideEnvironmentInitializer(() => {
    const doc = globalThis.document;
    doc.addEventListener(
      'click',
      (event) => {
        const button = (event.target as Element | null)?.closest(
          'ion-button, button',
        );
        if (!button || !/video room|open room/i.test(button.textContent ?? ''))
          return;
        event.preventDefault();
        event.stopImmediatePropagation();
        let note = doc.getElementById('sd-room-blocked');
        if (!note) {
          note = doc.createElement('div');
          note.id = 'sd-room-blocked';
          note.setAttribute('role', 'status');
          note.className = 'sd-room-blocked';
          doc.body.appendChild(note);
        }
        note.textContent =
          'Simulated: the prototype never opens the video room.';
      },
      true,
    );
  });
}

/** The real host dashboard on today's host demo, with every other source stubbed. */
export function studioCurrentProviders(): (Provider | EnvironmentProviders)[] {
  return [
    ...isolation(),
    {
      provide: DemoHostShow,
      useFactory: () =>
        new DemoHostShow(HOST_SCENARIO[frameParams().state], 'host', null),
    },
    { provide: ASKSTAGE_HOST_SOURCE, useExisting: DemoHostShow },
    {
      provide: ASKSTAGE_AUDIENCE_SOURCE,
      useFactory: (show: DemoHostShow) => show.audience,
      deps: [DemoHostShow],
    },
    { provide: ASKSTAGE_AUDIENCE_VIEWER, useValue: host },
    blockVideoRoom(),
  ];
}

/** Proposal frames mount only the real go-live panel; the rest is drawn. */
export function proposalProviders(): Provider[] {
  return [
    ...isolation(),
    { provide: ASKSTAGE_AUDIENCE_VIEWER, useValue: signedOut },
  ];
}
