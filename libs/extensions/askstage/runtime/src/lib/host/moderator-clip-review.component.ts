import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  OnDestroy,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { SneatApiAuthTokenBridge, SneatApiBaseUrl } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import { HostBoardService } from './host-board.service';
import type {
  ReviewedMediaTags,
  WaitingQuestion,
  WaitingVideo,
} from './host-source';

function complete(
  video: WaitingVideo | null | undefined,
): video is WaitingVideo {
  const tag = (value: unknown) =>
    typeof value === 'string' && /^"[^"\s]+"$/.test(value);
  return (
    !!video &&
    tag(video.clipTag) &&
    tag(video.stillTag) &&
    Number.isInteger(video.seconds) &&
    video.seconds >= 1 &&
    video.seconds <= 30 &&
    (video.textSource === 'ai' || video.textSource === 'viewer') &&
    (video.aiText === undefined ||
      (video.textSource === 'viewer' &&
        typeof video.aiText === 'string' &&
        Array.from(video.aiText).length <= 300))
  );
}

@Component({
  selector: 'askstage-moderator-clip-review',
  imports: [IonButton],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: [
    `
      :host {
        display: block;
        flex: 1 0 100%;
        min-width: 0;
      }
      video,
      img {
        display: block;
        max-width: 100%;
        max-height: 18rem;
      }
      p {
        overflow-wrap: anywhere;
      }
    `,
  ],
  template: `
    @if (question().video; as v) {
      @if (v.textSource === 'ai') {
        <p>Question text generated from the recording</p>
      }
      @if (v.aiText) {
        <p>Original AI text: {{ v.aiText }}</p>
      }
    }
    @if (!api || !complete(question().video)) {
      <p role="status">
        Private video details are unavailable. Approval is unavailable.
      </p>
    } @else {
      @if (files(); as f) {
        <img
          [src]="f.still"
          alt="Still from the submitted video"
          (load)="stillShown.set(true)"
          (error)="failed()"
        />
        <video
          [src]="f.clip"
          controls
          playsinline
          preload="auto"
          aria-label="Private video question"
          (loadeddata)="clipShown.set(true)"
          (error)="failed()"
        ></video>
        <ion-button
          size="small"
          [disabled]="disabled() || !stillShown() || !clipShown()"
          (click)="approve()"
          >Approve video</ion-button
        >
        <ion-button size="small" fill="clear" (click)="clear()"
          >Close preview</ion-button
        >
      } @else {
        <ion-button
          size="small"
          fill="outline"
          [disabled]="disabled() || loading()"
          (click)="load()"
        >
          {{ loading() ? 'Loading video…' : 'Review video' }}</ion-button
        >
      }
      @if (message()) {
        <p role="status">{{ message() }}</p>
      }
    }
  `,
})
export class ModeratorClipReviewComponent implements OnDestroy {
  readonly code = input.required<string>();
  readonly question = input.required<WaitingQuestion>();
  readonly reviewKey = input.required<string>();
  readonly current = input.required<(id: string, key: string) => boolean>();
  readonly disabled = input.required<boolean>();
  protected readonly complete = complete;
  protected readonly files = signal<
    { clip: string; still: string; tags: ReviewedMediaTags } | undefined
  >(undefined);
  protected readonly stillShown = signal(false);
  protected readonly clipShown = signal(false);
  protected readonly loading = signal(false);
  protected readonly message = signal('');
  private readonly auth = inject(SneatApiAuthTokenBridge);
  protected readonly api = inject(SneatApiBaseUrl, { optional: true });
  private readonly staff = inject(HostBoardService);
  private request?: AbortController;
  private destroyed = false;

  private active(): boolean {
    return (
      !this.destroyed && this.current()(this.question().id, this.reviewKey())
    );
  }

  protected async load(): Promise<void> {
    const video = this.question().video;
    if (
      !this.active() ||
      this.disabled() ||
      !this.api ||
      !complete(video) ||
      this.loading()
    )
      return;
    this.clear();
    const request = (this.request = new AbortController());
    this.loading.set(true);
    this.message.set('');
    try {
      const token = await firstValueFrom(this.auth.resolvedToken());
      if (!this.active() || request.signal.aborted) return;
      if (!token) throw Error();
      const prefix =
        this.api.replace(/\/$/, '') +
        '/askstage/clip/' +
        encodeURIComponent(this.code()) +
        '/' +
        encodeURIComponent(this.question().id);
      const read = async (
        ext: string,
        type: string,
        tag: string,
        limit: number,
      ) => {
        const r = await fetch(prefix + '.' + ext, {
          headers: { Authorization: 'Bearer ' + token },
          signal: request.signal,
          cache: 'no-store',
          redirect: 'error',
          credentials: 'omit',
        });
        if (
          r.status !== 200 ||
          Number(r.headers.get('content-length')) > limit ||
          r.headers.get('etag') !== tag ||
          r.headers.get('content-type') !== type ||
          !/\bprivate\b/i.test(r.headers.get('cache-control') ?? '') ||
          !/\bno-store\b/i.test(r.headers.get('cache-control') ?? '')
        )
          throw Error();
        const blob = await r.blob();
        if (!blob.size || blob.size > limit) throw Error();
        return blob;
      };
      const [clip, still] = await Promise.all([
        read('mp4', 'video/mp4', video.clipTag, 8 * 1024 * 1024),
        read('jpg', 'image/jpeg', video.stillTag, 200 * 1024),
      ]);
      if (this.active() && !request.signal.aborted)
        this.files.set({
          clip: URL.createObjectURL(clip),
          still: URL.createObjectURL(still),
          tags: { clipTag: video.clipTag, stillTag: video.stillTag },
        });
    } catch {
      if (!request.signal.aborted && this.active()) this.failed();
    } finally {
      if (this.request === request) this.loading.set(false);
    }
  }

  protected async approve(): Promise<void> {
    const v = this.question().video;
    const tags = this.files()?.tags;
    if (
      !this.active() ||
      this.disabled() ||
      !complete(v) ||
      !tags ||
      tags.clipTag !== v.clipTag ||
      tags.stillTag !== v.stillTag ||
      !this.stillShown() ||
      !this.clipShown()
    )
      return;
    this.clear();
    if (
      !(await this.staff.command('approve', this.question().id, tags)) &&
      this.active()
    )
      this.message.set(
        'Approval was not confirmed. Review the current video again.',
      );
  }

  protected failed(): void {
    this.clear();
    this.message.set(
      'The private preview could not be verified. Reload it before approving.',
    );
    void this.staff.read();
  }

  protected clear(): void {
    this.request?.abort();
    this.request = undefined;
    const files = this.files();
    this.files.set(undefined);
    if (files) {
      URL.revokeObjectURL(files.clip);
      URL.revokeObjectURL(files.still);
    }
    this.loading.set(false);
    this.stillShown.set(false);
    this.clipShown.set(false);
  }

  ngOnDestroy(): void {
    this.destroyed = true;
    this.clear();
  }
}
