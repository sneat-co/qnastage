// "Find a co-host" section of the planned show page: a ready freelance job post
// built from the show, in the browser. Nothing is stored or sent; there is no
// list of co-hosts and no co-host access (a separate spec).
// Entry: the planned show page (after create, and after publish). Exit: none,
// the organiser copies the text and posts it on a site of their choice.

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { ASKSTAGE_TIME_ZONE } from './plan-dates';
import { cohostPostText, isPublished, languageWords } from './cohost-post';
import type { PlannedShow } from './planning-api';

@Component({
  selector: 'askstage-cohost-post',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonIcon,
    IonCard,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonNote,
  ],
  styles: `
    .panel {
      position: relative;
      box-sizing: border-box;
      width: 100%;
      padding: 12px 48px 12px 14px;
      border-radius: 12px;
      background: var(--askstage-panel, var(--ion-color-light));
      color: var(--ion-color-light-contrast, inherit);
    }
    .post {
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      margin: 0;
      font: inherit;
      font-size: 14px;
    }
    .copy {
      position: absolute;
      top: 4px;
      right: 4px;
      margin: 0;
    }
    .enter {
      animation: cohost-enter 180ms ease-out both;
    }
    @keyframes cohost-enter {
      from {
        opacity: 0;
        transform: translateY(6px);
      }
      to {
        opacity: 1;
        transform: none;
      }
    }
    @media (prefers-reduced-motion: reduce) {
      .enter {
        animation: none;
      }
    }
  `,
  template: `
    @if (visible()) {
      <ion-card data-test="cohost">
        <ion-item-divider color="light">
          <ion-label><h2>Find a co-host</h2></ion-label>
        </ion-item-divider>
        <ion-list lines="none">
          <ion-item>
            <ion-label class="ion-text-wrap" data-test="cohost-nudge">
              @if (published()) {
                Your show is public. Add its link to a job post and find a
                co-host.
              } @else {
                Want a co-host? Get a ready job post for your show.
              }
            </ion-label>
            <ion-button
              slot="end"
              fill="outline"
              size="small"
              data-test="cohost-toggle"
              [attr.aria-expanded]="$open()"
              (click)="$open.set(!$open())"
              >{{ $open() ? 'Hide' : 'Job post' }}</ion-button
            >
          </ion-item>
          @if ($open()) {
            <ion-item class="enter" data-test="cohost-open">
              <div class="panel">
                <ion-button
                  class="copy"
                  fill="clear"
                  size="small"
                  data-test="cohost-copy"
                  [attr.data-state]="$copied() ? 'copied' : 'idle'"
                  [attr.aria-label]="$copied() ? 'Copied' : 'Copy job post'"
                  (click)="copy()"
                >
                  <ion-icon
                    slot="icon-only"
                    [name]="$copied() ? 'checkmark-outline' : 'copy-outline'"
                  />
                </ion-button>
                <pre class="post" data-test="cohost-text">{{ text() }}</pre>
              </div>
            </ion-item>
            <ion-item class="enter">
              <ion-note class="ion-text-wrap" data-test="cohost-hint"
                >Post it on any freelance site.</ion-note
              >
            </ion-item>
            @if ($copyFailed()) {
              <ion-item>
                <ion-label
                  class="ion-text-wrap"
                  color="danger"
                  data-test="cohost-copy-failed"
                  >Copy did not work. Select the text and copy it.</ion-label
                >
              </ion-item>
            }
          }
        </ion-list>
      </ion-card>
    }
  `,
})
export class CohostPostComponent {
  private readonly zone = inject(ASKSTAGE_TIME_ZONE);

  readonly show = input.required<PlannedShow>();

  private copiedTimer: ReturnType<typeof setTimeout> | undefined;

  protected readonly $open = signal(false);
  protected readonly $copied = signal(false);
  protected readonly $copyFailed = signal(false);
  /** Planned or published; nothing to recruit for once cancelled or over. */
  protected readonly visible = computed(
    () => this.show().state === 'planning' || isPublished(this.show()),
  );
  protected readonly published = computed(() => isPublished(this.show()));
  protected readonly text = computed(() =>
    cohostPostText(this.show(), {
      zone: this.zone,
      locale: navigator.language,
      language: languageWords(navigator.language),
      origin: 'https://askstage.tv',
    }),
  );

  protected async copy(): Promise<void> {
    this.$copyFailed.set(false);
    try {
      await navigator.clipboard.writeText(this.text());
      this.$copied.set(true);
      clearTimeout(this.copiedTimer);
      this.copiedTimer = setTimeout(() => this.$copied.set(false), 2000);
    } catch {
      this.$copied.set(false);
      this.$copyFailed.set(true);
    }
  }
}
