import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { OnStreamSource } from './caption-source';
import { CaptionTick } from './caption-tick';

/**
 * The public show page's "On the stream" line (A8): the agreed captions of
 * the people on the live picture (the host, guests on stage with broadcast
 * consent), as the stream labels them. Read on the page's caption tick; the
 * CDN keeps the answer 15 s. Hidden when nobody is listed or a read fails.
 */
@Component({
  selector: 'qnastage-on-stream-captions',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if ($lines().length) {
      <p class="on-stream" data-test="on-stream-captions" role="status">
        On the stream:
        @for (line of $lines(); track $index) {
          <span class="line">{{ line }}</span>
        }
      </p>
    }
  `,
  styles: `
    .on-stream {
      margin: 8px 16px;
      animation: on-stream-in 200ms ease-out;
    }
    .line + .line::before {
      content: ' · ';
    }
    @keyframes on-stream-in {
      from {
        opacity: 0;
      }
    }
  `,
})
export class OnStreamCaptionsComponent {
  readonly code = input.required<string>();
  private readonly source = inject(OnStreamSource);
  private alive = true;
  readonly $lines = signal<readonly string[]>([]);

  constructor() {
    const destroy = inject(DestroyRef);
    destroy.onDestroy(() => (this.alive = false));
    effect(() => {
      const code = this.code();
      untracked(() => void this.load(code));
    });
    inject(CaptionTick).every(() => void this.load(this.code()), destroy);
  }

  async load(code: string): Promise<void> {
    let lines: readonly string[] = [];
    try {
      lines = await this.source.lines(code);
    } catch {
      // A missed read hides the line until the next tick.
    }
    if (this.alive) this.$lines.set(lines);
  }
}
