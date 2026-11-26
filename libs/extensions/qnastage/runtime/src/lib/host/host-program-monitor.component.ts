import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  signal,
} from '@angular/core';
import { StreamPlayerComponent } from '../audience/stream-player.component';
import { playableStreams } from '../audience/stream-player';
import type { StreamWatch } from '../board/board-answers';

@Component({
  selector: 'qnastage-host-program-monitor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [StreamPlayerComponent],
  template: `
    @if (hasWatchLinks()) {
      <details #monitor (toggle)="open.set(monitor.open)">
        <summary>Watch broadcast</summary>
        @if (monitor.open && open()) {
          <qnastage-stream-player [watch]="watch()" state="live" />
        }
      </details>
    }
  `,
  styles: `
    :host {
      display: block;
    }

    details {
      margin: 12px 16px;
      padding: 10px 14px;
      border: 1px solid var(--ion-color-light-shade);
      border-radius: 12px;
    }

    summary {
      padding-block: 4px;
      cursor: pointer;
      font-weight: 600;
    }

    qnastage-stream-player {
      margin-top: 10px;
    }
  `,
})
export class HostProgramMonitorComponent {
  readonly watch = input<readonly StreamWatch[]>();
  protected readonly hasWatchLinks = computed(
    () => playableStreams(this.watch(), undefined).length > 0,
  );
  protected readonly open = signal(false);
}
