// The AMAStage.tv logo mark and wordmark, as on the amastage.tv landing
// (sneat-sites websites/amastage.tv partials/nav.html). Inline SVG, not an
// <img>, so it needs no asset and inherits nothing from the page.
import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/** The marketing site; the show page's logo and footer link back to it. */
export const AMASTAGE_SITE_URL = 'https://amastage.tv';

@Component({
  selector: 'amastage-wordmark',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<a class="wordmark" [href]="href()" aria-label="AMAStage.tv home"
    ><svg class="mark" viewBox="0 0 64 64" aria-hidden="true" focusable="false">
      <g transform="rotate(-6 31 34)">
        <rect x="7" y="10" width="45" height="50" rx="10" fill="#f6d38a" />
        <rect x="21.5" y="16.5" width="16" height="25" rx="8" fill="#2e1845" />
        <path
          d="M24.8 24h9.4M24.8 28.6h9.4M24.8 33.2h9.4"
          stroke="#f6d38a"
          stroke-width="2.3"
          stroke-linecap="round"
        />
        <path
          d="M17 32v1.6a12.5 12.5 0 0 0 25 0V32"
          fill="none"
          stroke="#2e1845"
          stroke-width="3.6"
          stroke-linecap="round"
        />
        <path
          d="M29.5 46.3v6M22.5 53.3h14"
          stroke="#2e1845"
          stroke-width="3.6"
          stroke-linecap="round"
        />
        <g class="up">
          <circle
            cx="51.5"
            cy="12.5"
            r="10.8"
            fill="#653c87"
            stroke="#fff8ee"
            stroke-width="3"
          />
          <path
            d="M51.5 18V7.5M47 12l4.5-4.5L56 12"
            fill="none"
            stroke="#fff8ee"
            stroke-width="3.1"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </g>
      </g></svg
    ><span class="text"><b>AMA</b>Stage<span class="tv">.tv</span></span></a
  >`,
  styles: `
    :host {
      display: inline-flex;
    }
    .wordmark {
      display: inline-flex;
      align-items: center;
      /* site.css .wordmark / .hands .wordmark: gap 10px, 28px (25px under 700px). */
      gap: 10px;
      min-height: 44px;
      color: var(--amastage-ink, #2e1845);
      text-decoration: none;
      font: 400 var(--amastage-wordmark-size, 28px) / 1 var(--amastage-sans);
      letter-spacing: -0.6px;
      white-space: nowrap;
    }
    b {
      font-weight: 700;
    }
    .tv {
      font-weight: 700;
      color: var(--amastage-accent, #653c87);
      letter-spacing: -0.3px;
    }
    /* site.css .logo-mark: 36px; 28px in the footer. */
    .mark {
      width: var(--amastage-mark-size, 36px);
      height: var(--amastage-mark-size, 36px);
      flex: none;
      transition: transform 0.25s ease;
    }
    .up {
      transition: transform 0.25s ease;
    }
    .wordmark:hover .mark,
    .wordmark:focus-visible .mark {
      transform: translateY(-3px) rotate(-4deg);
    }
    .wordmark:hover .up,
    .wordmark:focus-visible .up {
      transform: translate(1.5px, -1.5px);
    }
    .wordmark:focus-visible {
      outline: 3px solid var(--amastage-accent, #653c87);
      outline-offset: 4px;
    }
    @media (max-width: 700px) {
      .wordmark {
        font-size: var(--amastage-wordmark-size-narrow, 25px);
      }
    }
    @media (prefers-reduced-motion: reduce) {
      .mark,
      .up {
        transition: none;
      }
    }
  `,
})
export class AmastageWordmarkComponent {
  readonly href = input(AMASTAGE_SITE_URL);
}
