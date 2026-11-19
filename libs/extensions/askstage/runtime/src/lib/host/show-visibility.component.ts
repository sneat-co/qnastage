// Studio's Public / Unlisted switch (AP-6d) on /studio/show/{code}, for a
// show past planning (the planned page has its own). The show is read with
// show_by_code, which answers only its Space's owner or admin: anyone else
// (a moderator) sees no card. Saved through POST askstage/set_show_visibility;
// the answer's show is the truth. A cancelled show has no switch.
// Flow map:
//   /studio/show/{code} (owner or admin) ──▶ this card ──toggle──▶ stays

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonToggle } from '@ionic/angular/ion-toggle';
import {
  ASKSTAGE_PLANNING_API,
  type PlannedShow,
} from '../planning/planning-api';
import { planningErrorText } from '../planning/planning-errors';

@Component({
  selector: 'askstage-show-visibility',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonCard,
    IonItemDivider,
    IonLabel,
    IonList,
    IonItem,
    IonToggle,
    IonNote,
  ],
  template: `
    @if ($show(); as show) {
      @if (show.state !== 'cancelled') {
        <ion-card data-test="visibility-card">
          <ion-item-divider color="light">
            <ion-label><h2>Visibility</h2></ion-label>
          </ion-item-divider>
          <ion-list lines="none">
            <ion-item>
              <ion-toggle
                data-test="public"
                [checked]="show.visibility === 'public'"
                [disabled]="$busy()"
                (ionChange)="set($any($event).detail.checked)"
                >Public</ion-toggle
              >
            </ion-item>
            <ion-item>
              <ion-note class="ion-text-wrap"
                >Public: listed on your channel profile, and its question pages
                can be indexed by search engines. Unlisted: only people with the
                link.</ion-note
              >
            </ion-item>
            @if ($error(); as error) {
              <ion-item>
                <ion-note color="danger" role="alert" class="ion-text-wrap">{{
                  error
                }}</ion-note>
              </ion-item>
            }
          </ion-list>
        </ion-card>
      }
    }
  `,
})
export class ShowVisibilityComponent {
  readonly code = input.required<string>();
  /** The show's state from the dashboard, so a cancel hides the switch at once. */
  readonly state = input<string | undefined>();

  private readonly api = inject(ASKSTAGE_PLANNING_API);
  private readonly loaded = signal<PlannedShow | undefined>(undefined);
  protected readonly $busy = signal(false);
  protected readonly $error = signal('');
  protected readonly $show = computed(() => {
    const show = this.loaded();
    const state = this.state();
    return show && state === 'cancelled' ? { ...show, state } : show;
  });

  constructor() {
    effect((onCleanup) => {
      const code = this.code();
      let stale = false;
      onCleanup(() => (stale = true));
      untracked(() => this.loaded.set(undefined));
      this.api.showByCode(code).then(
        (show) => {
          if (!stale) this.loaded.set(show);
        },
        () => {
          // Not its owner or admin, or no answer: no switch.
        },
      );
    });
  }

  protected async set(on: boolean): Promise<void> {
    const show = this.loaded();
    const visibility = on ? 'public' : 'unlisted';
    if (!show || this.$busy() || visibility === (show.visibility ?? 'unlisted'))
      return;
    this.$busy.set(true);
    this.$error.set('');
    this.loaded.set({ ...show, visibility });
    try {
      this.loaded.set(
        await this.api.setShowVisibility({
          spaceID: show.spaceID,
          showID: show.id,
          visibility,
        }),
      );
    } catch (err) {
      this.loaded.set(show);
      this.$error.set(
        planningErrorText(err, 'The visibility was not changed. Try again.'),
      );
    } finally {
      this.$busy.set(false);
    }
  }
}
