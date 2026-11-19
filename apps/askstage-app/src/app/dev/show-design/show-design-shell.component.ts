// /dev/show-design: the comparison shell. Each pane is an iframe of
// /dev/show-design/frame/{variant}, rendered at the chosen viewport width and
// scaled to fit. Every control mirrors into the query string, so a URL
// reproduces a view.
import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  ElementRef,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { DomSanitizer, type SafeResourceUrl } from '@angular/platform-browser';
import { ActivatedRoute, Router } from '@angular/router';
import { IonContent } from '@ionic/angular/ion-content';
import { SharedStylesComponent } from './shared';

type Surface = 'public' | 'discovery' | 'studio' | 'channel';
type Mode = 'side' | 'single';
type Viewport = 'desktop' | 'mobile';

interface Variant {
  readonly id: string;
  readonly label: string;
  /** The address it represents. */
  readonly route: string;
  /** A frame other than {surface}-{id}, with a fixed state. */
  readonly frame?: string;
  readonly state?: string;
}

const VARIANTS: Record<Surface, readonly Variant[]> = {
  public: [
    {
      id: 'current',
      label: 'Current',
      route: '/k7f2xm (main is /show/k7f2xm since #115)',
    },
    { id: 'mvp', label: 'MVP', route: '/show/k7f2xm' },
    { id: 'future', label: 'Future', route: '/show/k7f2xm?stream=…' },
    {
      id: 'question',
      label: 'Question page',
      route: '/show/k7f2xm/q/q_3fK9…',
      frame: 'question-page',
    },
  ],
  discovery: [
    { id: 'current', label: 'Current', route: '/shows (My shows) · /app' },
    { id: 'future', label: 'Future', route: '/shows' },
  ],
  studio: [
    { id: 'current', label: 'Current', route: '/host/k7f2xm' },
    { id: 'mvp', label: 'MVP', route: '/studio/show/k7f2xm' },
    {
      id: 'future',
      label: 'Future',
      route: '/studio/show/k7f2xm (control room)',
    },
    {
      id: 'guest',
      label: 'Guest (participant)',
      route: 'guest pre-join (route not decided)',
      frame: 'guest-join',
    },
  ],
  // R6b: /youtube/@handle is a dispatcher; each pane is titled with its target.
  channel: [
    {
      id: 'one-live',
      label: 'One live',
      route: '/youtube/@TheCreator → /show/k7f2xm',
      frame: 'channel-link',
      state: 'one-live',
    },
    {
      id: 'many-live',
      label: 'Many live',
      route: '/youtube/@TheCreator/profile',
      frame: 'channel-link',
      state: 'many-live',
    },
    {
      id: 'idle',
      label: 'Idle',
      route: '/youtube/@TheCreator/profile',
      frame: 'channel-link',
      state: 'idle',
    },
    {
      id: 'unknown-handle',
      label: 'Unknown handle',
      route: '/youtube/@NoSuchCreator (not found)',
      frame: 'channel-link',
      state: 'unknown-handle',
    },
  ],
};

const STATES: Record<Surface, readonly string[]> = {
  public: ['scheduled', 'live', 'ended'],
  discovery: [],
  studio: ['scheduled', 'preparing', 'live', 'ended'],
  channel: [],
};

const STATE_LABELS: Record<string, string> = {
  scheduled: 'Scheduled',
  preparing: 'Preparing (room open, backstage)',
  live: 'Live',
  ended: 'Ended',
};

const WIDTH: Record<Viewport, number> = { desktop: 1280, mobile: 390 };
/** Render heights: taller side by side, so the narrow scaled panes show more of each page. */
const HEIGHT: Record<Mode, Record<Viewport, number>> = {
  side: { desktop: 2000, mobile: 1400 },
  single: { desktop: 1000, mobile: 844 },
};

const frameID = (surface: Surface, variant: Variant) =>
  variant.frame ?? `${surface}-${variant.id}`;

@Component({
  selector: 'askstage-sd-shell',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonContent, SharedStylesComponent],
  template: `
    <askstage-sd-styles />
    <ion-content>
      <div class="shell">
        <p class="banner" role="note">
          Prototype — fixture data, no real streams, charges, invites or writes
        </p>
        <div class="toolbar">
          <div class="group" role="group" aria-label="Surface">
            <span class="glabel" aria-hidden="true">Surface</span>
            @for (s of surfaces; track s.id) {
              <button
                type="button"
                class="sd-plain"
                data-test="surface"
                [attr.aria-pressed]="$surface() === s.id"
                (click)="set({ surface: s.id, variant: null, state: null })"
              >
                {{ s.label }}
              </button>
            }
          </div>
          <div class="group" role="group" aria-label="Mode">
            <span class="glabel" aria-hidden="true">Mode</span>
            <button
              type="button"
              class="sd-plain"
              [attr.aria-pressed]="$mode() === 'side'"
              (click)="set({ mode: 'side' })"
            >
              Side by side
            </button>
            <button
              type="button"
              class="sd-plain"
              [attr.aria-pressed]="$mode() === 'single'"
              (click)="set({ mode: 'single' })"
            >
              Single
            </button>
          </div>
          <div class="group" role="group" aria-label="Viewport">
            <span class="glabel" aria-hidden="true">Viewport</span>
            <button
              type="button"
              class="sd-plain"
              [attr.aria-pressed]="$viewport() === 'desktop'"
              (click)="set({ viewport: 'desktop' })"
            >
              Desktop 1280
            </button>
            <button
              type="button"
              class="sd-plain"
              [attr.aria-pressed]="$viewport() === 'mobile'"
              (click)="set({ viewport: 'mobile' })"
            >
              Mobile 390
            </button>
          </div>
          @if ($states().length) {
            <label class="group">
              <span class="glabel">State</span>
              <select
                data-test="state"
                [value]="$state()"
                (change)="set({ state: $any($event.target).value })"
              >
                @for (s of $states(); track s) {
                  <option [value]="s" [selected]="s === $state()">
                    {{ stateLabel(s) }}
                  </option>
                }
              </select>
            </label>
          }
          @if ($surface() === 'public') {
            <label class="group">
              <span class="glabel">Streams (Future)</span>
              <select
                data-test="streams"
                (change)="set({ streams: $any($event.target).value })"
              >
                <option value="both" [selected]="$streams() === 'both'">
                  YouTube + Twitch
                </option>
                <option value="youtube" [selected]="$streams() === 'youtube'">
                  YouTube only
                </option>
              </select>
            </label>
            <label class="group check">
              <input
                type="checkbox"
                data-test="low"
                [checked]="$low()"
                (change)="
                  set({ low: $any($event.target).checked ? '1' : null })
                "
              />
              <span>Show low-cost additions (MVP)</span>
            </label>
          }
        </div>
        @if ($mode() === 'single') {
          <div class="group variants" role="group" aria-label="Variant">
            <span class="glabel" aria-hidden="true">Variant</span>
            @for (v of $variants(); track v.id) {
              <button
                type="button"
                class="sd-plain"
                data-test="variant"
                [attr.aria-pressed]="$variant().id === v.id"
                (click)="set({ variant: v.id })"
              >
                {{ v.label }}
              </button>
            }
          </div>
        }
        <div #panes class="panes" [class.single]="$mode() === 'single'">
          @for (p of $panes(); track p.key) {
            <section
              class="pane"
              [style.width.px]="$paneWidth()"
              [attr.aria-label]="p.variant.label + ' pane'"
            >
              <h2 class="pane-title">
                <b>{{ p.variant.label }}</b> ·
                <code>{{ p.variant.route }}</code>
                <a class="open" [href]="p.raw" target="_blank" rel="noopener"
                  >open frame</a
                >
              </h2>
              <div class="viewport" [style.height.px]="$height() * $scale()">
                <iframe
                  [src]="p.src"
                  [title]="p.variant.label + ' — ' + p.variant.route"
                  [style.width.px]="$width()"
                  [style.height.px]="$height()"
                  [style.transform]="'scale(' + $scale() + ')'"
                  data-test="frame"
                ></iframe>
              </div>
            </section>
          }
        </div>
      </div>
    </ion-content>
  `,
  styles: `
    .shell {
      padding: 12px 16px 32px;
      color: var(--askstage-ink);
      background: var(--askstage-bg);
      min-height: 100%;
    }
    .banner {
      margin: 0 0 10px;
      padding: 8px 12px;
      border-radius: 10px;
      background: var(--askstage-gold);
      font-weight: 700;
    }
    .toolbar {
      display: flex;
      flex-wrap: wrap;
      gap: 10px 18px;
      align-items: center;
      margin-bottom: 10px;
    }
    .group {
      display: flex;
      flex-wrap: wrap;
      gap: 6px;
      align-items: center;
    }
    .variants {
      margin-bottom: 10px;
    }
    .glabel {
      font: 600 11px/1.4 var(--askstage-mono);
      letter-spacing: 0.1em;
      text-transform: uppercase;
      color: var(--askstage-muted);
    }
    select {
      font: inherit;
      padding: 5px 8px;
      border-radius: 8px;
      border: 1px solid var(--askstage-line);
      background: var(--askstage-surface);
      color: var(--askstage-ink);
    }
    .check input {
      width: 18px;
      height: 18px;
    }
    .panes {
      display: flex;
      gap: 12px;
      align-items: flex-start;
    }
    .panes.single {
      justify-content: center;
    }
    .pane {
      flex: none;
      min-width: 0;
    }
    .pane-title {
      margin: 0 0 6px;
      font-size: 13px;
      font-weight: 400;
      display: flex;
      gap: 6px;
      align-items: baseline;
      flex-wrap: wrap;
    }
    .pane-title code {
      font-family: var(--askstage-mono);
      font-size: 12px;
    }
    .open {
      margin-left: auto;
      font-size: 12px;
      color: var(--askstage-accent);
    }
    .viewport {
      position: relative;
      overflow: hidden;
      border: 1px solid var(--askstage-line);
      border-radius: 12px;
      background: #fff;
    }
    iframe {
      border: 0;
      transform-origin: 0 0;
      display: block;
      background: #fff;
    }
  `,
})
export class ShowDesignShellComponent {
  private readonly router = inject(Router);
  private readonly sanitizer = inject(DomSanitizer);
  private readonly query = toSignal(inject(ActivatedRoute).queryParamMap);
  private readonly panesRef = viewChild<ElementRef<HTMLElement>>('panes');
  private readonly $available = signal(1200);

  protected readonly surfaces: readonly { id: Surface; label: string }[] = [
    { id: 'public', label: 'Public show' },
    { id: 'discovery', label: 'Discovery' },
    { id: 'studio', label: 'Studio' },
    { id: 'channel', label: 'Channel link' },
  ];

  protected readonly $surface = computed<Surface>(() => {
    const s = this.query()?.get('surface');
    return s === 'discovery' || s === 'studio' || s === 'channel'
      ? s
      : 'public';
  });
  protected readonly $variants = computed(() => VARIANTS[this.$surface()]);
  protected readonly $variant = computed(() => {
    const id = this.query()?.get('variant');
    const list = this.$variants();
    return list.find((v) => v.id === id) ?? list[list.length > 2 ? 1 : 0];
  });
  protected readonly $mode = computed<Mode>(() =>
    this.query()?.get('mode') === 'single' ? 'single' : 'side',
  );
  protected readonly $viewport = computed<Viewport>(() =>
    this.query()?.get('viewport') === 'mobile' ? 'mobile' : 'desktop',
  );
  protected readonly $states = computed(() => STATES[this.$surface()]);
  protected readonly $state = computed(() => {
    const s = this.query()?.get('state') ?? 'live';
    return this.$states().includes(s) ? s : 'live';
  });
  protected readonly $streams = computed(() =>
    this.query()?.get('streams') === 'youtube' ? 'youtube' : 'both',
  );
  protected readonly $low = computed(() => this.query()?.get('low') === '1');

  protected readonly $width = computed(() => WIDTH[this.$viewport()]);
  protected readonly $height = computed(
    () => HEIGHT[this.$mode()][this.$viewport()],
  );

  protected readonly $panes = computed(() => {
    const surface = this.$surface();
    const shown =
      this.$mode() === 'single' ? [this.$variant()] : this.$variants();
    const q = new URLSearchParams();
    if (this.$states().length) q.set('state', this.$state());
    q.set('streams', this.$streams());
    if (this.$low()) q.set('low', '1');
    return shown.map((variant) => {
      const vq = new URLSearchParams(q);
      if (variant.state) vq.set('state', variant.state);
      const raw = `/dev/show-design/frame/${frameID(surface, variant)}?${vq}`;
      return {
        key: raw,
        variant,
        raw,
        src: this.sanitizer.bypassSecurityTrustResourceUrl(
          raw,
        ) as SafeResourceUrl,
      };
    });
  });

  protected readonly $paneWidth = computed(() => {
    const n = this.$panes().length;
    const fit = (this.$available() - 12 * (n - 1)) / n;
    return Math.max(160, Math.min(fit, this.$width()));
  });
  protected readonly $scale = computed(() =>
    Math.min(1, this.$paneWidth() / this.$width()),
  );

  constructor() {
    const destroyRef = inject(DestroyRef);
    afterNextRender(() => {
      const el = this.panesRef()?.nativeElement;
      if (!el) return;
      const observer = new ResizeObserver(([entry]) =>
        this.$available.set(Math.floor(entry.contentRect.width)),
      );
      observer.observe(el);
      destroyRef.onDestroy(() => observer.disconnect());
    });
  }

  protected stateLabel(s: string): string {
    return STATE_LABELS[s] ?? s;
  }

  protected set(params: Record<string, string | null>): void {
    void this.router.navigate([], {
      queryParams: params,
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }
}
