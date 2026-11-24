// /start's client for the videostreaming module's channel ownership routes
// (sneat-co/videostreaming backend/api4videostreaming, mounted at
// /v0/videostreaming/ by the Sneat host). YouTube only: a description-code
// claim, its check, and the link that lets a Space stream to the channel.
// Refusals answer {"error": "<code>"} (dto4videostreaming errors.go).
import { HttpErrorResponse } from '@angular/common/http';
import { inject, Injectable, InjectionToken } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

/** claim_channel's answer (dto4videostreaming.ClaimView). */
export interface ChannelClaim {
  readonly platform: string;
  readonly channelID: string;
  readonly title: string;
  readonly handle?: string;
  /** The code the owner puts in the channel description. */
  readonly code: string;
  readonly expiresAt: string;
}

/** my_channels' row (dto4videostreaming.ChannelSummary). */
export interface MyChannel {
  readonly platform: string;
  readonly channelID: string;
  readonly title: string;
  readonly handle?: string;
  readonly status: 'pending' | 'verified' | 'coowner_pending' | string;
  readonly claim?: ChannelClaim;
}

export interface StartChannelApi {
  myChannels(): Promise<readonly MyChannel[]>;
  claim(channel: string): Promise<ChannelClaim>;
  /** Checks the claim's code in the channel description; resolves once verified. */
  verify(channelID: string): Promise<void>;
  linkSpace(channelID: string, spaceID: string): Promise<void>;
}

@Injectable({ providedIn: 'root' })
export class SneatStartChannelApi implements StartChannelApi {
  private readonly api = inject(SneatApiService);

  async myChannels(): Promise<readonly MyChannel[]> {
    const a = await firstValueFrom(
      this.api.get<{ channels?: MyChannel[] }>('videostreaming/my_channels'),
    );
    return a?.channels ?? [];
  }

  async claim(channel: string): Promise<ChannelClaim> {
    const a = await firstValueFrom(
      this.api.post<{ claim: ChannelClaim }>('videostreaming/claim_channel', {
        channel,
      }),
    );
    return a.claim;
  }

  async verify(channelID: string): Promise<void> {
    await firstValueFrom(
      this.api.post<object>('videostreaming/verify_channel', { channelID }),
    );
  }

  async linkSpace(channelID: string, spaceID: string): Promise<void> {
    await firstValueFrom(
      this.api.post<object>('videostreaming/link_space', {
        channelID,
        spaceID,
      }),
    );
  }
}

export const QNASTAGE_START_CHANNEL_API = new InjectionToken<StartChannelApi>(
  'QNASTAGE_START_CHANNEL_API',
  { providedIn: 'root', factory: () => inject(SneatStartChannelApi) },
);

/** The fixed code of a videostreaming refusal, if it is one. */
export function channelErrorCode(err: unknown): string | undefined {
  if (!(err instanceof HttpErrorResponse)) return undefined;
  const body = err.error as { error?: unknown } | null;
  return typeof body?.error === 'string' ? body.error : undefined;
}

const CHANNEL_ERROR_TEXT: Readonly<Record<string, string>> = {
  bad_request: 'YouTube does not know this channel. Check the link.',
  channel_already_verified:
    'Another QnAStage account has already verified this channel. Ask its owner to add you, or use another channel.',
  channel_not_found: 'YouTube does not know this channel. Check the link.',
  code_not_in_description:
    'We could not find the code in your channel description yet. Save the description on YouTube, wait a minute and check again.',
  claim_expired: 'The code expired. Start again to get a new one.',
  claim_not_found: 'The code expired. Start again to get a new one.',
  too_many_requests: 'Wait a few seconds and check again.',
  limit_reached: 'You have reached the limit of channels to verify at once.',
  youtube_unavailable: 'YouTube is not answering right now. Try again soon.',
};

/** The words for a channel refusal, or `fallback`. */
export function channelErrorText(err: unknown, fallback: string): string {
  const code = channelErrorCode(err);
  return (code && CHANNEL_ERROR_TEXT[code]) || fallback;
}

/**
 * Refusals that mean this channel cannot be used as typed: /start stops and
 * offers "Change channel" instead of drafting a show for it.
 */
export const DEFINITE_CHANNEL_REFUSALS: ReadonlySet<string> = new Set([
  'bad_request',
  'channel_not_found',
  'channel_already_verified',
]);

/** The claim is gone: a new code is needed. */
export function claimGone(err: unknown): boolean {
  const code = channelErrorCode(err);
  return code === 'claim_expired' || code === 'claim_not_found';
}
