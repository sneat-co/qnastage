import {
  ChangeDetectionStrategy,
  Component,
  computed,
  Directive,
  ElementRef,
  inject,
  InjectionToken,
  input,
  OnDestroy,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { SneatApiBaseUrl } from '@sneat/api';
import { SHOW_CODE_PATTERN } from '../audience/question-form';
import type { BoardRow } from './board-sync';

/** Set only when the approved-file gate is configured for this application. */
export const QNASTAGE_PUBLIC_CLIP_PLAYBACK = new InjectionToken<boolean>(
  'QnAStage approved question playback',
);

@Directive({ selector: 'video[qnastageReleaseClip]' })
class ReleaseClipDirective implements OnDestroy {
  private readonly video = inject(ElementRef<HTMLVideoElement>).nativeElement;
  ngOnDestroy(): void {
    this.video.pause();
    this.video.removeAttribute('src');
    this.video.removeAttribute('poster');
    this.video.load();
  }
}

@Component({
  selector: 'qnastage-approved-clip',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ReleaseClipDirective, IonButton],
  template: `
    @for (path of paths(); track path) {
      @if (row().src === 'viewer' && row().ai; as original) {
        <details>
          <summary>AI-suggested wording</summary>
          {{ original }}
        </details>
      } @else if (row().src === 'ai') {
        <small>AI-suggested wording</small>
      }
      @if (failed() === path) {
        <p role="status">Video unavailable. You can still read the question.</p>
        <ion-button size="small" fill="outline" (click)="failed.set('')"
          >Retry video</ion-button
        >
      } @else {
        <video
          qnastageReleaseClip
          controls
          playsinline
          preload="none"
          crossorigin="anonymous"
          [attr.aria-label]="'Video question, ' + row().sec + ' seconds'"
          [poster]="path + '.jpg'"
          [src]="path + '.mp4'"
          (error)="failed.set(path)"
        >
          Read the question above if your browser cannot play the video.
        </video>
        <small>{{ row().sec }} seconds</small>
      }
    }
  `,
  styles: [
    `
      :host {
        display: block;
      }
      video {
        display: block;
        width: 100%;
        max-width: 32rem;
        max-height: 50vh;
        background: black;
      }
    `,
  ],
})
export class ApprovedClipComponent {
  readonly code = input.required<string>();
  readonly row = input.required<BoardRow>();
  private readonly enabled = inject(QNASTAGE_PUBLIC_CLIP_PLAYBACK, {
    optional: true,
  });
  private readonly api = inject(SneatApiBaseUrl, { optional: true });
  protected readonly failed = signal('');
  protected readonly paths = computed(() => {
    const { id, clip, sec, text, src, status, ai } = this.row();
    const code = this.code();
    if (
      this.enabled !== true ||
      !this.api ||
      !SHOW_CODE_PATTERN.test(code) ||
      !/^q_[a-zA-Z0-9]{18}$/.test(id) ||
      typeof clip !== 'string' ||
      !/^[a-zA-Z0-9]{32}$/.test(clip) ||
      !Number.isInteger(sec) ||
      status === 'h' ||
      (src !== 'viewer' && src !== 'ai') ||
      (ai !== undefined &&
        (src !== 'viewer' ||
          typeof ai !== 'string' ||
          Array.from(ai).length > 300)) ||
      sec === undefined ||
      sec < 1 ||
      sec > 30 ||
      text === undefined
    )
      return [];
    return [
      this.api.replace(/\/$/, '') +
        '/qnastage/c/' +
        code +
        '/' +
        id +
        '/' +
        clip,
    ];
  });
}
