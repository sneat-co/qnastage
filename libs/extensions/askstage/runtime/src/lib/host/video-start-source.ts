import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil } from 'rxjs';
import { errorCode, errorText } from '../api-errors';
import type { PlannedShow, ShowAnswer } from '../planning/planning-api';

export interface VideoStartTarget {
  readonly url: string;
  readonly key: string;
}

export const UNKNOWN_VIDEO_START =
  'We could not confirm the broadcast started. The show may already be live. Check the dashboard and each streaming destination before choosing to try again.';

/** The 409 codes of a refused Go live that have words of their own (the demo's). */
const GO_LIVE_REFUSALS = ['demo_pool_full', 'demo_account_used'] as const;

/** A refusal whose text is ours and safe to show. The show did not go live. */
export class GoLiveRefused extends Error {}

/** Only fixed product messages leave this source; raw transport errors may contain credentials. */
@Injectable({ providedIn: 'root' })
export class VideoStartSource {
  private readonly api = inject(SneatApiService);

  async resolve(code: string, signal: AbortSignal): Promise<PlannedShow> {
    if (signal.aborted) throw new Error('Video setup cancelled.');
    try {
      const answer = await firstValueFrom(
        this.api
          .get<ShowAnswer>(
            'askstage/show_by_code',
            new HttpParams({ fromObject: { code } }),
          )
          .pipe(takeUntil(fromEvent(signal, 'abort'))),
      );
      return answer.show;
    } catch {
      throw new Error(
        'Only the organiser can prepare this video broadcast. Check your access and connection.',
      );
    }
  }

  async start(
    show: PlannedShow,
    target: VideoStartTarget | undefined,
    signal: AbortSignal,
    secondTarget?: VideoStartTarget,
  ): Promise<PlannedShow> {
    if (signal.aborted) throw new Error(UNKNOWN_VIDEO_START);
    try {
      const answer = await firstValueFrom(
        this.api
          .post<ShowAnswer>(
            'askstage/start_video_show',
            {
              spaceID: show.spaceID,
              showID: show.id,
              // No target = go live without streaming.
              ...(target && { target: { url: target.url, key: target.key } }),
              ...(secondTarget && {
                secondTarget: { url: secondTarget.url, key: secondTarget.key },
              }),
            },
            { retryUnauthorizedOnce: false },
          )
          .pipe(takeUntil(fromEvent(signal, 'abort'))),
      );
      return answer.show;
    } catch (err) {
      // A demo refusal says nothing about credentials; its text is ours, never the server's.
      const code = errorCode(err);
      if (code && (GO_LIVE_REFUSALS as readonly string[]).includes(code))
        throw new GoLiveRefused(errorText(err, UNKNOWN_VIDEO_START));
      // No cause: a raw transport error may carry the stream key.
      // eslint-disable-next-line preserve-caught-error
      throw new Error(UNKNOWN_VIDEO_START);
    }
  }
}
