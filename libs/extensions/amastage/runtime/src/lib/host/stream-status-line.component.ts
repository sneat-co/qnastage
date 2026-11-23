import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { IonNote } from '@ionic/angular/ion-note';
import { RoomCallHub } from '../captions/room-call';
import {
  lineText,
  nextLines,
  STREAM_EVENTS,
  type DestinationLines,
  type StreamInstanceIDs,
} from './stream-status';

/**
 * The Studio's destination status line (A15) under the show clock: one
 * entry per destination (landscape, vertical), from the host's own call
 * client, so it shows while the host is in the room. Nothing when the host
 * is not in the call or the show does not stream.
 */
@Component({
  selector: 'amastage-stream-status-line',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonNote],
  styles: `
    :host {
      display: flex;
      flex-wrap: wrap;
      gap: 4px 16px;
      padding: 0 16px;
    }
    ion-note {
      transition: color 200ms ease-out;
    }
  `,
  template: `
    @for (line of $view(); track line.orientation) {
      <ion-note
        role="status"
        [attr.data-test]="'stream-status-' + line.orientation"
        [color]="
          line.state === 'connected'
            ? 'success'
            : line.state === 'started'
              ? 'medium'
              : line.state === 'error'
                ? 'danger'
                : 'warning'
        "
        >{{ text(line) }}</ion-note
      >
    }
  `,
})
export class StreamStatusLineComponent {
  readonly instances = input<StreamInstanceIDs | undefined>(undefined);
  private readonly hub = inject(RoomCallHub);
  readonly $lines = signal<DestinationLines>({});
  protected readonly $view = computed(() =>
    (['landscape', 'portrait'] as const)
      .map((o) => this.$lines()[o])
      .filter((l) => !!l),
  );
  protected readonly text = lineText;

  constructor() {
    effect((onCleanup) => {
      const call = this.hub.call();
      if (!call) return;
      const offs = STREAM_EVENTS.map((type) => {
        const handler = (e: unknown) =>
          this.$lines.update((lines) =>
            nextLines(lines, this.instances(), type, e),
          );
        call.on(type, handler);
        return () => call.off(type, handler);
      });
      onCleanup(() => offs.forEach((off) => off()));
    });
  }
}
