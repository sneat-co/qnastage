// Discovery: today (no public discovery) and the Future /shows listing.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  signal,
} from '@angular/core';
import { AskstageWordmarkComponent } from '../lib-deep';
import { LISTED_SHOWS, localTime } from '../fixtures';
import { FRAME_IMPORTS } from './frame-kit';

@Component({
  selector: 'askstage-sd-discovery-current',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [...FRAME_IMPORTS, AskstageWordmarkComponent],
  template: `
    <askstage-sd-styles />
    <ion-header class="ion-no-border"
      ><ion-toolbar><askstage-wordmark slot="start" /></ion-toolbar
    ></ion-header>
    <ion-content>
      <div class="sd-page">
        <ion-card>
          <ion-item-divider color="light"
            ><ion-label
              ><h2>No public discovery today</h2>
              <p>
                <askstage-sd-tag
                  scope="built"
                  note="as of main"
                /></p></ion-label
          ></ion-item-divider>
          <ion-list lines="none">
            <ion-item
              ><ion-label class="ion-text-wrap"
                ><b>/shows</b> is "My shows": the signed-in planning list of the
                shows you organise. Nobody else sees it.</ion-label
              ></ion-item
            >
            <ion-item
              ><ion-label class="ion-text-wrap"
                >It moves to <b>/studio</b> (founder ruling R2:
                /studio/show/&#123;id&#125; manages a show; no
                redirects).</ion-label
              ></ion-item
            >
          </ion-list>
        </ion-card>
        <ion-card>
          <ion-item-divider color="light"
            ><ion-label
              ><h2>Today's public entry: /app</h2>
              <p><askstage-sd-tag scope="built" /></p></ion-label
          ></ion-item-divider>
          <ion-list lines="full">
            <ion-item
              ><ion-label class="ion-text-wrap"
                ><h3>Join a show</h3>
                <p>
                  Type the 6-character show code (for example k7f2xm) from the
                  host's stream.
                </p></ion-label
              ></ion-item
            >
            <ion-item
              ><ion-label class="ion-text-wrap"
                ><h3>Hosting a show?</h3>
                <p>
                  Opens /host to enter a code; organisers plan at /shows.
                </p></ion-label
              ></ion-item
            >
            <ion-item
              ><ion-label class="ion-text-wrap"
                ><h3>A link from the host</h3>
                <p>
                  askstage.tv/&#123;code&#125; (→ /show/&#123;code&#125; after
                  #115) opens the show page directly.
                </p></ion-label
              ></ion-item
            >
          </ion-list>
        </ion-card>
        <p class="sd-note sd-small">
          Drawn summary of the current home page; the real page is not embedded
          here.
        </p>
      </div>
    </ion-content>
  `,
})
export class DiscoveryCurrentComponent {}

type View = 'all' | 'live' | 'upcoming';

@Component({
  selector: 'askstage-sd-discovery-future',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [...FRAME_IMPORTS, AskstageWordmarkComponent],
  template: `
    <askstage-sd-styles />
    <ion-header class="ion-no-border">
      <ion-toolbar
        ><askstage-wordmark slot="start" /><ion-button
          slot="end"
          size="small"
          fill="outline"
          >Sign in</ion-button
        ></ion-toolbar
      >
    </ion-header>
    <ion-content>
      <div class="sd-page">
        <div class="head">
          <h1>Shows</h1>
          <askstage-sd-tag scope="p3" note="public discovery, anonymous" />
        </div>
        <div class="sd-row seg" role="group" aria-label="Show list view">
          @for (v of views; track v.id) {
            <button
              type="button"
              class="sd-plain"
              [attr.aria-pressed]="$view() === v.id"
              (click)="$view.set(v.id)"
            >
              {{ v.label }}
            </button>
          }
          <span class="sd-code">{{ $route() }}</span>
          <label class="sd-small empty"
            ><input
              type="checkbox"
              [checked]="$empty()"
              (change)="$empty.set($any($event.target).checked)" />
            Empty state <askstage-sd-sim
          /></label>
        </div>
        @if ($view() !== 'upcoming') {
          <ion-card>
            <ion-item-divider color="light"
              ><ion-label
                ><h2>Live now</h2>
                <p><askstage-sd-tag scope="p3" /></p></ion-label
              ><ion-badge slot="end" color="danger">{{
                $live().length
              }}</ion-badge></ion-item-divider
            >
            <ion-list lines="full">
              @for (s of $live(); track s.code) {
                <ion-item button detail="false">
                  <ion-label class="ion-text-wrap"
                    ><h3>{{ s.title }}</h3>
                    <p>
                      {{ s.host }} · started {{ time(s.offsetMin) }} your time
                    </p></ion-label
                  >
                  <ion-badge slot="end" color="danger">LIVE</ion-badge>
                </ion-item>
              } @empty {
                <ion-item
                  ><ion-label class="ion-text-wrap sd-muted"
                    >Nothing is live right now. Upcoming shows are
                    below.</ion-label
                  ></ion-item
                >
              }
            </ion-list>
          </ion-card>
        }
        @if ($view() !== 'live') {
          <ion-card>
            <ion-item-divider color="light"
              ><ion-label
                ><h2>Upcoming</h2>
                <p><askstage-sd-tag scope="p3" /></p></ion-label
            ></ion-item-divider>
            <ion-list lines="full">
              @for (s of $upcoming(); track s.code) {
                <ion-item button detail="false">
                  <ion-label class="ion-text-wrap"
                    ><h3>{{ s.title }}</h3>
                    <p>
                      {{ s.host }} · {{ time(s.offsetMin) }} your time
                    </p></ion-label
                  >
                </ion-item>
              } @empty {
                <ion-item
                  ><ion-label class="ion-text-wrap sd-muted"
                    >No public shows are scheduled yet.</ion-label
                  ></ion-item
                >
              }
            </ion-list>
          </ion-card>
        }
        <p class="sd-note sd-small">
          Only public shows. Unlisted and private shows are never listed.
        </p>
      </div>
    </ion-content>
  `,
  styles: `
    .head {
      display: flex;
      flex-wrap: wrap;
      gap: 10px;
      align-items: center;
      padding: 12px 16px 0;
    }
    .head h1 {
      margin: 0;
      font-size: 28px;
      letter-spacing: -0.04em;
    }
    .seg {
      padding: 10px 16px 0;
    }
    .empty {
      margin-left: auto;
      display: inline-flex;
      gap: 6px;
      align-items: center;
    }
  `,
})
export class DiscoveryFutureComponent {
  protected readonly views: readonly { id: View; label: string }[] = [
    { id: 'all', label: 'All' },
    { id: 'live', label: 'Live now' },
    { id: 'upcoming', label: 'Upcoming' },
  ];
  protected readonly $view = signal<View>('all');
  protected readonly $empty = signal(false);
  protected readonly $route = computed(() =>
    this.$view() === 'all' ? '/shows' : `/shows/${this.$view()}`,
  );
  protected readonly $live = computed(() =>
    this.$empty() ? [] : LISTED_SHOWS.filter((s) => s.live),
  );
  protected readonly $upcoming = computed(() =>
    this.$empty() ? [] : LISTED_SHOWS.filter((s) => !s.live),
  );
  protected time(offset: number): string {
    return localTime(offset);
  }
}
