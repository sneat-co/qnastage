// A plan's level and its Publish (backstage docs/askstage/SHOW_PUBLISH_SHEET.md,
// Sheet 1c, P1–P3, approved by the owner 2026-11-15).
//
// PENDING ROUTES. The backend for the level and for Publish follows slice 6
// and is not built. Its routes are not named yet: the VM gives the route
// table when they land. Until then the default implementation is the
// in-memory MockPlanPublishing below, behind this one interface, so the real
// one replaces it in one provider.
//
// Today create_show and edit_show refuse any key they do not know (golden
// error_unknown_field.json), so the client must not send `level` to them.
//
// What the screens rely on (Sheet 1c):
// - P1: a plan's level is `text` (free) or `video` (paid). It changes freely
//   while planning and is fixed at Publish. A new plan is `text` (T-1).
// - P2: a text plan is published with one call and no payment.
// - A video plan's Publish answers 409 `video_not_available`, "Paid video
//   shows are not available yet", and changes nothing (Sheet 1c, A).

import { HttpErrorResponse } from '@angular/common/http';
import { Injectable, InjectionToken, inject } from '@angular/core';

export type ShowLevelKind = 'text' | 'video';

/** The level of a plan a reader has not set: free text (Sheet 1c T-1). */
export const DEFAULT_LEVEL: ShowLevelKind = 'text';

export interface PublishResult {
  /** The stored state after Publish: `scheduled` (Sheet 1c T-5). */
  readonly state: 'scheduled';
}

export interface PlanPublishing {
  /** The plan's level (`level.kind`). */
  levelOf(spaceID: string, showID: string): Promise<ShowLevelKind>;
  /** Changes the level while the show is a plan. */
  setLevel(spaceID: string, showID: string, kind: ShowLevelKind): Promise<void>;
  /** Publishes a text plan: one call, no payment. A video plan: 409 `video_not_available`. */
  publish(spaceID: string, showID: string): Promise<PublishResult>;
}

/** The refusal a video plan's Publish answers (Sheet 1c, A). */
export function videoNotAvailable(): HttpErrorResponse {
  return new HttpErrorResponse({
    status: 409,
    statusText: 'Conflict',
    error: {
      error: {
        code: 'video_not_available',
        message: 'Paid video shows are not available yet.',
      },
    },
  });
}

/**
 * In-memory stand-in for the level and Publish routes (see the header). It
 * keeps the level per show for this tab only.
 */
@Injectable({ providedIn: 'root' })
export class MockPlanPublishing implements PlanPublishing {
  private readonly levels = new Map<string, ShowLevelKind>();

  private key(spaceID: string, showID: string): string {
    return `${spaceID}/${showID}`;
  }

  async levelOf(spaceID: string, showID: string): Promise<ShowLevelKind> {
    return this.levels.get(this.key(spaceID, showID)) ?? DEFAULT_LEVEL;
  }

  async setLevel(
    spaceID: string,
    showID: string,
    kind: ShowLevelKind,
  ): Promise<void> {
    this.levels.set(this.key(spaceID, showID), kind);
  }

  async publish(spaceID: string, showID: string): Promise<PublishResult> {
    if ((await this.levelOf(spaceID, showID)) === 'video')
      throw videoNotAvailable();
    return { state: 'scheduled' };
  }
}

export const ASKSTAGE_PLAN_PUBLISHING = new InjectionToken<PlanPublishing>(
  'ASKSTAGE_PLAN_PUBLISHING',
  { providedIn: 'root', factory: () => inject(MockPlanPublishing) },
);
