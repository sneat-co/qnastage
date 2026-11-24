// Public question page (R7, AP-7 approved (MVP)): one answered question with its
// clip from the show's replay. The clip player is drawn, never embedded.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  signal,
} from '@angular/core';
import { QnastageWordmarkComponent } from '../lib-deep';
import { questions, SHOW_CODE, SHOW_TITLE } from '../fixtures';
import { FRAME_IMPORTS } from './frame-kit';

const CLIPS = [
  { start: '12:04', end: '15:31' },
  { start: '15:31', end: '19:02' },
  { start: '19:02', end: '23:40' },
];

@Component({
  selector: 'qnastage-sd-question-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [...FRAME_IMPORTS, QnastageWordmarkComponent],
  template: `
    <qnastage-sd-styles />
    <ion-header class="ion-no-border"
      ><ion-toolbar><qnastage-wordmark slot="start" /></ion-toolbar
    ></ion-header>
    <ion-content>
      <div class="sd-page narrow">
        <p class="sd-row" style="padding: 8px 12px 0; margin: 0">
          <qnastage-sd-tag scope="ap7" />
          <span class="sd-code">/show/{{ code }}/q/q_3fK9…</span>
        </p>
        <section class="sd-hero">
          <p class="sd-eyebrow">
            <a
              href="#"
              (click)="
                $event.preventDefault();
                say('Opens /show/' + code + ' (simulated).')
              "
              >{{ showTitle }} · {{ date }}</a
            >
          </p>
          <h1 data-test="question-title">{{ $q().text }}</h1>
          <p class="sd-small sd-muted" style="margin: 0">
            Asked by a viewer · answered by Alex T. (host)
          </p>
        </section>
        <div
          class="player"
          role="img"
          [attr.aria-label]="
            $vod() ? 'Simulated replay clip' : 'Replay clip not available yet'
          "
        >
          @if ($vod()) {
            <b>▶ Replay clip</b>
            <span
              >Starts at {{ $clip().start }}, ends {{ $clip().end }} (next
              question)</span
            >
          } @else {
            <b>Replay clip appears when the host adds the recording</b>
          }
        </div>
        <p class="sd-row sd-small" style="padding: 0 16px">
          <label
            ><input
              type="checkbox"
              [checked]="$vod()"
              (change)="$vod.set($any($event.target).checked)"
            />
            Recording added</label
          ><qnastage-sd-sim />
        </p>
        <nav class="sd-row nav" aria-label="Questions from this show">
          <ion-button
            size="small"
            fill="outline"
            [disabled]="$i() === 0"
            (click)="$i.set($i() - 1)"
            >← Previous question</ion-button
          >
          <span class="sd-small sd-muted"
            >{{ $i() + 1 }} of {{ answered.length }}</span
          >
          <ion-button
            size="small"
            fill="outline"
            data-test="next-q"
            [disabled]="$i() === answered.length - 1"
            (click)="$i.set($i() + 1)"
            >Next question →</ion-button
          >
        </nav>
        <ion-card>
          <ion-item-divider color="light"
            ><ion-label
              ><h2>Discussion — later</h2>
              <p><qnastage-sd-tag scope="post" /></p></ion-label
          ></ion-item-divider>
          <ion-list lines="none"
            ><ion-item
              ><ion-label class="ion-text-wrap sd-muted"
                >A place to discuss this answer. Not planned for the
                MVP.</ion-label
              ></ion-item
            ></ion-list
          >
        </ion-card>
        <p class="sd-note" role="status" aria-live="polite">
          {{ $announce() || 'Every action here is simulated.' }}
        </p>
      </div>
    </ion-content>
  `,
  styles: `
    .narrow {
      max-width: 760px;
    }
    .player {
      margin: 10px;
      aspect-ratio: 16 / 9;
      border-radius: 14px;
      background: var(--qnastage-ink);
      color: #fff;
      display: grid;
      place-content: center;
      gap: 6px;
      text-align: center;
      padding: 16px;
    }
    .nav {
      justify-content: space-between;
      padding: 4px 16px;
    }
    a {
      color: inherit;
    }
  `,
})
export class QuestionPageComponent {
  protected readonly code = SHOW_CODE;
  protected readonly showTitle = SHOW_TITLE;
  protected readonly date = new Date(
    Date.now() - 2 * 86_400_000,
  ).toLocaleDateString(undefined, { day: 'numeric', month: 'long' });
  protected readonly answered = questions().filter(
    (q) => q.status === 'answered' || q.status === 'onair',
  );
  protected readonly $i = signal(0);
  protected readonly $q = computed(() => this.answered[this.$i()]);
  protected readonly $clip = computed(() => CLIPS[this.$i() % CLIPS.length]);
  protected readonly $vod = signal(true);
  protected readonly $announce = signal('');

  protected say(text: string): void {
    this.$announce.set(text);
  }
}
