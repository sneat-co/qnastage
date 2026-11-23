import { HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom, fromEvent, takeUntil } from 'rxjs';
import { errorCode, errorText } from '../api-errors';
import type { PlannedShow, ShowAnswer } from '../planning/planning-api';
import type { BackgroundChoice, StreamChannelsAnswer } from './video-picture';

export interface VideoStartTarget {
  readonly url: string;
  readonly key: string;
}

export const UNKNOWN_VIDEO_START =
  'We could not confirm the broadcast started. The show may already be live. Check the dashboard and each streaming destination before choosing to try again.';

/** The go-live picture sent with a start (all optional). */
export interface VideoStartPicture {
  /** A linked channel; with `destinationIDs`, its saved destinations stream. */
  readonly channel?: { readonly platform: string; readonly channelID: string };
  readonly destinationIDs?: readonly string[];
  readonly vertical?: boolean;
  /** A pasted portrait destination (never stored). */
  readonly verticalTarget?: VideoStartTarget;
  readonly background?: BackgroundChoice;
}

/** The picture refusals whose fixed text is shown (the show did not go live). */
const PICTURE_REFUSALS: ReadonlySet<string> = new Set([
  'channel_not_linked',
  'channel_not_found',
  'channel_forbidden',
  'stream_key_unreadable',
  'vertical_destination_missing',
]);

/** A demo goes live only after the host has opened its room (that is when a free slot is taken). */
export const OPEN_ROOM_FIRST = 'Open the demo room first';

/** A refusal whose text is ours and safe to show. The show did not go live. */
export class GoLiveRefused extends Error {
  /** True when the refusal is `room_not_open`: the panel offers Open room. */
  constructor(
    message: string,
    readonly roomNotOpen = false,
    /** True for `stream_key_unreadable`: the host pastes the key instead. */
    readonly keyUnreadable = false,
  ) {
    super(message);
  }
}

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
            'amastage/show_by_code',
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

  /** The go-live picker's channels and presets; never key material. */
  async channels(
    spaceID: string,
    signal: AbortSignal,
  ): Promise<StreamChannelsAnswer> {
    return firstValueFrom(
      this.api
        .get<StreamChannelsAnswer>(
          'amastage/stream_channels',
          new HttpParams({ fromObject: { spaceID } }),
        )
        .pipe(takeUntil(fromEvent(signal, 'abort'))),
    );
  }

  async start(
    show: PlannedShow,
    target: VideoStartTarget | undefined,
    signal: AbortSignal,
    secondTarget?: VideoStartTarget,
    picture: VideoStartPicture = {},
  ): Promise<PlannedShow> {
    if (signal.aborted) throw new Error(UNKNOWN_VIDEO_START);
    try {
      const answer = await firstValueFrom(
        this.api
          .post<ShowAnswer>(
            'amastage/start_video_show',
            {
              spaceID: show.spaceID,
              showID: show.id,
              // No target = go live without streaming.
              ...(target && { target: { url: target.url, key: target.key } }),
              ...(secondTarget && {
                secondTarget: { url: secondTarget.url, key: secondTarget.key },
              }),
              ...(picture.verticalTarget && {
                verticalTarget: {
                  url: picture.verticalTarget.url,
                  key: picture.verticalTarget.key,
                },
              }),
              ...(picture.channel && {
                channel: {
                  platform: picture.channel.platform,
                  channelID: picture.channel.channelID,
                },
              }),
              ...(picture.destinationIDs?.length && {
                destinationIDs: [...picture.destinationIDs],
              }),
              ...(picture.vertical && { vertical: true }),
              ...(picture.background && { background: picture.background }),
            },
            { retryUnauthorizedOnce: false },
          )
          .pipe(takeUntil(fromEvent(signal, 'abort'))),
      );
      return answer.show;
    } catch (err) {
      // The refusal says nothing about credentials; its text is ours, never the server's.
      const code = errorCode(err);
      if (code === 'room_not_open')
        throw new GoLiveRefused(OPEN_ROOM_FIRST, true);
      if (code && PICTURE_REFUSALS.has(code))
        throw new GoLiveRefused(
          errorText(err, UNKNOWN_VIDEO_START),
          false,
          code === 'stream_key_unreadable',
        );
      // No cause: a raw transport error may carry the stream key.
      // eslint-disable-next-line preserve-caught-error
      throw new Error(UNKNOWN_VIDEO_START);
    }
  }
}
