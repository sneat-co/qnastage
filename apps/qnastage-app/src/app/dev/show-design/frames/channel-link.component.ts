// Channel link (R6/R6b): qnastage.tv/youtube/@TheCreator is a dispatcher, never
// a page. One live show → /show/{code}; otherwise → /youtube/@TheCreator/profile.
// An unknown handle shows a not-found card without redirecting.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  inject,
  signal,
} from '@angular/core';
import { Router } from '@angular/router';
import { QnastageWordmarkComponent } from '../lib-deep';
import { LISTED_SHOWS, localTime, SHOW_CODE } from '../fixtures';
import { countdown, FRAME_IMPORTS, STARTS_AT, ticking } from './frame-kit';
import { QrPlaceholderComponent } from './qr-placeholder.component';

type ChannelState = 'one-live' | 'many-live' | 'idle' | 'unknown-handle';
const STATES: readonly ChannelState[] = [
  'one-live',
  'many-live',
  'idle',
  'unknown-handle',
];

@Component({
  selector: 'qnastage-sd-channel-link',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ...FRAME_IMPORTS,
    QnastageWordmarkComponent,
    QrPlaceholderComponent,
  ],
  template: `
    <qnastage-sd-styles />
    <ion-header class="ion-no-border"
      ><ion-toolbar><qnastage-wordmark slot="start" /></ion-toolbar
    ></ion-header>
    <ion-content>
      <div class="sd-page">
        <p class="sd-row" style="padding: 8px 12px 0; margin: 0">
          <qnastage-sd-tag scope="approved-r6c" />
          <span class="sd-small sd-muted" data-test="dispatch">{{
            $dispatch()
          }}</span>
        </p>
        @switch (state) {
          @case ('one-live') {
            <div class="redirect" role="status" aria-live="polite">
              <span class="spinner" aria-hidden="true"></span>
              Redirecting to /show/{{ code }}…
              <span class="sd-small sd-muted">(convenience redirect)</span>
            </div>
          }
          @case ('unknown-handle') {
            <ion-card>
              <ion-item-divider color="light"
                ><ion-label
                  ><h2>We can't find this channel</h2>
                  <p><qnastage-sd-tag scope="approved-r6c" /></p></ion-label
              ></ion-item-divider>
              <ion-list lines="none">
                <ion-item
                  ><ion-label class="ion-text-wrap"
                    >No QnAStage creator uses <b>youtube/&#64;NoSuchCreator</b>.
                    Check the link, or enter a show code.</ion-label
                  ></ion-item
                >
                <ion-item
                  ><ion-button
                    fill="outline"
                    (click)="say('Opens /app (simulated).')"
                    >Enter a show code</ion-button
                  ></ion-item
                >
              </ion-list>
            </ion-card>
          }
          @default {
            <section class="sd-hero profile">
              <span
                class="sd-avatar big"
                style="background: hsl(280 45% 45%)"
                aria-hidden="true"
                >TC</span
              >
              <div>
                <p class="sd-eyebrow">YouTube channel on QnAStage</p>
                <h1>The Creator</h1>
                <span class="sd-code">qnastage.tv/youtube/&#64;TheCreator</span>
              </div>
            </section>
            <div class="sd-grid">
              <div>
                @if (state === 'many-live') {
                  <ion-card>
                    <ion-item-divider color="light"
                      ><ion-label
                        ><h2>Live now</h2>
                        <p>
                          <qnastage-sd-tag
                            scope="approved-r6c"
                          /></p></ion-label
                      ><ion-badge slot="end" color="danger">{{
                        live.length
                      }}</ion-badge></ion-item-divider
                    >
                    <ion-list lines="full">
                      @for (s of live; track s.code) {
                        <ion-item
                          button
                          detail="true"
                          (click)="
                            say('Opens /show/' + s.code + ' (simulated).')
                          "
                        >
                          <ion-label class="ion-text-wrap"
                            ><h3>{{ s.title }}</h3>
                            <p>
                              Started {{ time(s.offsetMin) }} your time ·
                              /show/{{ s.code }}
                            </p></ion-label
                          >
                          <ion-badge slot="end" color="danger">LIVE</ion-badge>
                        </ion-item>
                      }
                    </ion-list>
                  </ion-card>
                }
                <ion-card>
                  <ion-item-divider color="light"
                    ><ion-label
                      ><h2>Next show</h2>
                      <p><qnastage-sd-tag scope="approved-r6c" /></p></ion-label
                  ></ion-item-divider>
                  <ion-list lines="none">
                    <ion-item
                      ><ion-label class="ion-text-wrap"
                        ><h3>Running your first marathon</h3>
                        <p>
                          {{ startText }} your time · starts in
                          {{ $countdown() }}
                        </p></ion-label
                      ></ion-item
                    >
                    <ion-item
                      ><ion-button
                        fill="clear"
                        (click)="say('Calendar file download is simulated.')"
                        >Add to calendar (.ics)</ion-button
                      ><qnastage-sd-sim
                    /></ion-item>
                  </ion-list>
                </ion-card>
                <ion-card>
                  <ion-item-divider color="light"
                    ><ion-label
                      ><h2>Recent shows</h2>
                      <p><qnastage-sd-tag scope="approved-r6c" /></p></ion-label
                  ></ion-item-divider>
                  <ion-list lines="full">
                    <ion-item
                      ><ion-label
                        ><h3>Ask a bread baker</h3>
                        <p>Ended · 3 days ago</p></ion-label
                      ></ion-item
                    >
                    <ion-item
                      ><ion-label
                        ><h3>Home studio on a budget</h3>
                        <p>Ended · last week</p></ion-label
                      ></ion-item
                    >
                  </ion-list>
                </ion-card>
              </div>
              <aside>
                <ion-card>
                  <ion-item-divider color="light"
                    ><ion-label
                      ><h2>Print this link / QR</h2>
                      <p>
                        <qnastage-sd-tag scope="approved-r6c" />
                        <qnastage-sd-tag
                          scope="exploratory"
                          note="QR"
                        /></p></ion-label
                  ></ion-item-divider>
                  <div class="print">
                    <qnastage-sd-qr [size]="128" />
                    <p class="sd-code">qnastage.tv/youtube/&#64;TheCreator</p>
                    <p class="sd-small">
                      One link that always opens what is live now, or the next
                      show.
                    </p>
                    <ion-button
                      size="small"
                      fill="outline"
                      (click)="say('Print dialog is simulated.')"
                      >Print card</ion-button
                    >
                  </div>
                </ion-card>
              </aside>
            </div>
          }
        }
        <p class="sd-note sd-small">
          Only public shows; unlisted/private never listed.
        </p>
        <p
          class="sd-note"
          role="status"
          aria-live="polite"
          data-test="announce"
        >
          {{ $announce() || 'Every action here is simulated.' }}
        </p>
      </div>
    </ion-content>
  `,
  styles: `
    .redirect {
      display: flex;
      gap: 10px;
      align-items: center;
      margin: 24px 16px;
      padding: 14px 16px;
      border-radius: 14px;
      background: var(--qnastage-panel);
      font-weight: 700;
    }
    .spinner {
      width: 16px;
      height: 16px;
      border-radius: 50%;
      border: 3px solid var(--qnastage-line);
      border-top-color: var(--qnastage-accent);
      animation: spin 800ms linear infinite;
    }
    @keyframes spin {
      to {
        transform: rotate(360deg);
      }
    }
    .profile {
      display: flex;
      gap: 16px;
      align-items: center;
    }
    .profile h1 {
      margin: 4px 0 6px;
    }
    .big {
      width: 72px;
      height: 72px;
      font-size: 22px;
    }
    .print {
      display: grid;
      justify-items: center;
      gap: 6px;
      padding: 14px 16px 16px;
      text-align: center;
    }
    .print p {
      margin: 0;
    }
  `,
})
export class ChannelLinkComponent {
  protected readonly code = SHOW_CODE;
  protected readonly state: ChannelState = (() => {
    const s = new URLSearchParams(globalThis.location?.search ?? '').get(
      'state',
    ) as ChannelState;
    return STATES.includes(s) ? s : 'idle';
  })();
  protected readonly live = LISTED_SHOWS.filter((s) => s.live);
  private readonly now = ticking();
  protected readonly $countdown = computed(() =>
    countdown(STARTS_AT - this.now()),
  );
  protected readonly startText = new Date(STARTS_AT).toLocaleString(undefined, {
    weekday: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
  protected readonly $announce = signal('');
  protected readonly $dispatch = computed(() =>
    this.state === 'one-live'
      ? '/youtube/@TheCreator → /show/' + SHOW_CODE
      : this.state === 'unknown-handle'
        ? '/youtube/@NoSuchCreator → not found (no redirect)'
        : '→ redirected from /youtube/@TheCreator to /youtube/@TheCreator/profile',
  );

  constructor() {
    if (this.state === 'one-live') {
      const router = inject(Router);
      // The dispatcher's redirect, shown for a moment: the show page is the MVP proposal frame.
      const timer = setTimeout(
        () =>
          void router.navigateByUrl(
            `/dev/show-design/frame/public-mvp?state=live&from=channel`,
            { replaceUrl: true },
          ),
        1600,
      );
      inject(DestroyRef).onDestroy(() => clearTimeout(timer));
    }
  }

  protected time(offset: number): string {
    return localTime(offset);
  }

  protected say(text: string): void {
    this.$announce.set(text);
  }
}
