// Shared prototype pieces: the scope tag every proposal module carries, the
// "simulated" mark, and the frame stylesheet (global, loaded once per frame).
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  ViewEncapsulation,
} from '@angular/core';

export type Scope =
  | 'built'
  | 'progress'
  | 'missing'
  | 'approved-r4c'
  | 'approved-r4cd'
  | 'approved-r6c'
  | 'ap7'
  | 'post'
  | 'lowcost'
  | 'p3'
  | 'p5'
  | 'exploratory'
  | 'spike';

export const SCOPE_LABELS: Record<Scope, string> = {
  built: 'MVP · built',
  progress: 'MVP · in progress',
  missing: 'MVP · missing',
  'approved-r4c': 'MVP · approved (R4c)',
  'approved-r4cd': 'MVP · approved (R4c/R4d)',
  'approved-r6c': 'MVP · approved (R6c, AP-6b/6d) · missing',
  ap7: 'MVP · approved (AP-7) · missing',
  post: 'Post-MVP',
  lowcost: 'Low-cost add · approved MVP (AP-3)',
  p3: 'Post-MVP P3',
  p5: 'Post-MVP P5',
  exploratory: 'Exploratory',
  spike: 'Exploratory (spike)',
};

@Component({
  selector: 'amastage-sd-tag',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<span class="sd-tag" [class]="'sd-tag sd-' + scope()"
    >{{ $label() }}
    @if (note()) {
      · {{ note() }}
    }
  </span>`,
})
export class ScopeTagComponent {
  readonly scope = input.required<Scope>();
  readonly note = input<string>();
  protected readonly $label = computed(() => SCOPE_LABELS[this.scope()]);
}

@Component({
  selector: 'amastage-sd-sim',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<span class="sd-sim">simulated</span>`,
})
export class SimTagComponent {}

/** Frame styles: unencapsulated so every frame component shares one sheet. */
@Component({
  selector: 'amastage-sd-styles',
  changeDetection: ChangeDetectionStrategy.OnPush,
  encapsulation: ViewEncapsulation.None,
  template: '',
  styles: `
    .sd-page {
      max-width: 1120px;
      margin: 0 auto;
      padding: 0 0 32px;
      color: var(--amastage-ink);
    }
    .sd-tag {
      display: inline-block;
      margin: 2px 0;
      padding: 2px 8px;
      border-radius: 999px;
      font: 700 10px/1.5 var(--amastage-mono);
      letter-spacing: 0.06em;
      text-transform: uppercase;
      border: 1px solid currentColor;
      white-space: normal;
      max-width: 100%;
      vertical-align: middle;
    }
    .sd-built {
      color: #2f6b3a;
      background: #e6f3e7;
    }
    .sd-progress {
      color: #7a5200;
      background: #fff1cf;
    }
    .sd-missing {
      color: var(--amastage-live);
      background: #fbe4e0;
    }
    .sd-approved-r4c,
    .sd-approved-r4cd,
    .sd-approved-r6c {
      color: #1f5f73;
      background: #e1f1f6;
    }
    .sd-lowcost {
      color: #6b4a00;
      background: #fff8e6;
      border-style: dashed;
    }
    .sd-p3,
    .sd-p5 {
      color: var(--amastage-accent);
      background: var(--amastage-panel);
    }
    .sd-ap7 {
      color: #7a5200;
      background: #fff1cf;
      border-style: dashed;
    }
    .sd-post {
      color: var(--amastage-accent);
      background: var(--amastage-panel);
    }
    .sd-exploratory,
    .sd-spike {
      color: #555;
      background: #eee;
      border-style: dotted;
    }
    .sd-sim {
      display: inline-block;
      margin-left: 6px;
      padding: 1px 6px;
      border-radius: 6px;
      font: 600 10px/1.5 var(--amastage-mono);
      color: var(--amastage-muted);
      background: repeating-linear-gradient(
        45deg,
        #fff,
        #fff 4px,
        #f1e8f5 4px,
        #f1e8f5 8px
      );
      border: 1px solid var(--amastage-line);
      vertical-align: middle;
    }
    .sd-module {
      position: relative;
    }
    .sd-tagline {
      display: flex;
      flex-wrap: wrap;
      gap: 6px;
      align-items: center;
      padding: 6px 16px 0;
    }
    .sd-candidate {
      outline: 2px dashed #c79a2a;
      outline-offset: 3px;
    }
    .sd-hero {
      margin: 12px 10px 4px;
      padding: 20px 16px 18px;
      border-radius: var(--amastage-radius);
      background: var(--amastage-hero);
    }
    .sd-hero h1 {
      margin: 6px 0 12px;
      font-size: 28px;
      font-weight: 700;
      line-height: 1.02;
      letter-spacing: -0.055em;
    }
    .sd-eyebrow {
      margin: 0;
      font: 600 11px/1.4 var(--amastage-mono);
      letter-spacing: 0.16em;
      text-transform: uppercase;
      color: var(--amastage-accent);
    }
    .sd-chip {
      display: inline-flex;
      align-items: center;
      gap: 7px;
      padding: 5px 11px;
      border-radius: 999px;
      font: 700 11px/1.4 var(--amastage-mono);
      letter-spacing: 0.08em;
      text-transform: uppercase;
      background: var(--amastage-surface);
      color: var(--amastage-muted);
    }
    .sd-chip.live {
      background: var(--amastage-live);
      color: #fff;
    }
    .sd-chip.scheduled {
      background: var(--amastage-ink);
      color: var(--amastage-bg);
    }
    .sd-code {
      font: 700 11px/1.4 var(--amastage-mono);
      letter-spacing: 0.1em;
      color: var(--amastage-muted);
    }
    .sd-grid {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
    }
    @media (min-width: 900px) {
      .sd-grid {
        grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr);
      }
    }
    .sd-row {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      align-items: center;
    }
    .sd-muted {
      color: var(--amastage-muted);
    }
    .sd-small {
      font-size: 12px;
    }
    .sd-bar {
      height: 8px;
      border-radius: 4px;
      background: var(--amastage-panel);
      overflow: hidden;
    }
    .sd-bar > span {
      display: block;
      height: 100%;
      background: var(--amastage-accent);
      width: 0;
      transition: width 600ms ease-out;
    }
    .sd-avatar {
      display: inline-grid;
      place-items: center;
      width: 40px;
      height: 40px;
      border-radius: 50%;
      font: 700 13px/1 var(--amastage-sans);
      color: #fff;
      flex: none;
    }
    .sd-tile {
      position: relative;
      aspect-ratio: 16/9;
      border-radius: 10px;
      overflow: hidden;
      display: grid;
      place-items: center;
      color: #fff;
      font-weight: 700;
    }
    .sd-tile .sd-cap {
      position: absolute;
      left: 6px;
      bottom: 6px;
      right: 6px;
      padding: 3px 7px;
      border-radius: 6px;
      background: rgba(46, 24, 69, 0.78);
      font: 12px/1.3 var(--amastage-sans);
      text-align: left;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .sd-tile .sd-cap b {
      display: block;
      font-size: 13px;
    }
    .sd-tile .sd-cap span {
      display: block;
      font-weight: 400;
      opacity: 0.9;
    }
    .sd-note {
      margin: 8px 16px;
      padding: 8px 12px;
      border-radius: 10px;
      background: var(--amastage-panel);
      font-size: 13px;
    }
    .sd-room-blocked {
      position: fixed;
      z-index: 99999;
      left: 50%;
      bottom: 16px;
      transform: translateX(-50%);
      padding: 10px 16px;
      border-radius: 10px;
      background: var(--amastage-ink);
      color: #fff;
      font-size: 14px;
    }
    button.sd-plain {
      font: inherit;
      border: 1px solid var(--amastage-line);
      background: var(--amastage-surface);
      color: var(--amastage-ink);
      border-radius: 999px;
      padding: 6px 12px;
      cursor: pointer;
    }
    button.sd-plain[aria-pressed='true'] {
      background: var(--amastage-accent);
      color: #fff;
      border-color: var(--amastage-accent);
    }
    button.sd-plain:focus-visible {
      outline: 3px solid var(--amastage-gold);
      outline-offset: 2px;
    }
  `,
})
export class SharedStylesComponent {}
