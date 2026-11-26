import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  linkedSignal,
} from '@angular/core';
import { IonNote } from '@ionic/angular/ion-note';
import { RoomCallHub } from '../captions/room-call';
import {
  endpointStatuses,
  lineText,
  STATE_TEXT,
  nextLines,
  STREAM_EVENTS,
  type DestinationLines,
  type DestinationState,
  type StreamInstanceIDs,
} from './stream-status';

/**
 * The Studio's destination status line (A15) under the show clock: one
 * entry per destination (landscape, vertical), from the host's own call
 * client, so it shows while the host is in the room. Nothing when the host
 * is not in the call or the show does not stream.
 */
@Component({
  selector: 'qnastage-stream-status-line',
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
    div {
      min-width: 0;
    }
    ul {
      margin-block: 4px 0;
      padding-inline-start: 20px;
    }
    li {
      overflow-wrap: anywhere;
    }
  `,
  template: `
    @for (line of $view(); track line.orientation) {
      <div>
        <ion-note
          role="status"
          [attr.data-test]="'stream-status-' + line.orientation"
          [color]="color(line.state)"
          >{{ text(line) }}</ion-note
        >
        @let statuses = endpointStatuses(line);
        @if (statuses.length) {
          <ul [attr.aria-label]="line.orientation + ' ingest endpoints'">
            @for (endpoint of statuses; track endpoint.host) {
              <li>
                {{ endpoint.host }}
                <ion-note [color]="color(endpoint.state)">{{
                  statusText[endpoint.state]
                }}</ion-note>
              </li>
            }
          </ul>
        }
      </div>
    }
  `,
})
export class StreamStatusLineComponent {
  readonly instances = input<StreamInstanceIDs | undefined>(undefined);
  private readonly hub = inject(RoomCallHub);
  private readonly $lines = linkedSignal({
    source: () => ({ call: this.hub.call(), instances: this.instances() }),
    computation: ({ call, instances }, previous): DestinationLines => {
      if (!instances || !previous || previous.source.call !== call) return {};
      const landscape =
        previous.source.instances?.landscape === instances.landscape
          ? previous.value.landscape
          : undefined;
      const portrait =
        previous.source.instances?.portrait === instances.portrait
          ? previous.value.portrait
          : undefined;
      return { landscape, portrait };
    },
  });
  protected readonly $view = computed(() =>
    (['landscape', 'portrait'] as const)
      .map((o) => this.$lines()[o])
      .filter((l) => !!l),
  );
  protected readonly text = lineText;
  protected readonly statusText = STATE_TEXT;
  protected readonly endpointStatuses = endpointStatuses;

  protected color(state: DestinationState): string {
    switch (state) {
      case 'connected':
        return 'success';
      case 'started':
      case 'stopped':
        return 'medium';
      case 'error':
        return 'danger';
      default:
        return 'warning';
    }
  }

  constructor() {
    effect((onCleanup) => {
      const call = this.hub.call();
      if (!call) return;
      const offs = STREAM_EVENTS.map((type) => {
        const handler = (e: unknown) => {
          if (this.hub.call() !== call) return;
          this.$lines.update((lines) =>
            nextLines(lines, this.instances(), type, e),
          );
        };
        call.on(type, handler);
        return () => call.off(type, handler);
      });
      onCleanup(() => offs.forEach((off) => off()));
    });
  }
}
