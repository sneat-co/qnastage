// Studio's Public / Unlisted switch (AP-6d) on /studio/show/{code}, in every
// state but cancelled (the planned page has its own while planning). The
// current value comes from the staff board (host role only, never cached);
// the change is saved by code with POST qnastage/set_show_visibility_by_code,
// which only the Space's owner or an admin may make: anyone else is told so.
// Flow map:
//   /studio/show/{code} (host) ──▶ this card ──toggle──▶ stays

import {
  ChangeDetectionStrategy,
  Component,
  Injectable,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { SneatApiService } from '@sneat/api';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonToggle } from '@ionic/angular/ion-toggle';
import { firstValueFrom } from 'rxjs';
import { errorText } from '../api-errors';

export type Visibility = 'public' | 'unlisted';

/** POST qnastage/set_show_visibility_by_code: the visibility after the step. */
@Injectable({ providedIn: 'root' })
export class ShowVisibilitySource {
  private readonly api = inject(SneatApiService);

  async set(code: string, visibility: Visibility): Promise<Visibility> {
    const answer = await firstValueFrom(
      this.api.post<{ visibility: Visibility }>(
        'qnastage/set_show_visibility_by_code',
        { code, visibility },
      ),
    );
    return answer.visibility;
  }
}

@Component({
  selector: 'qnastage-show-visibility',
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
    @if (state() !== 'cancelled') {
      <ion-card data-test="visibility-card">
        <ion-item-divider color="light">
          <ion-label><h2>Visibility</h2></ion-label>
        </ion-item-divider>
        <ion-list lines="none">
          <ion-item>
            <ion-toggle
              data-test="public"
              [checked]="$value() === 'public'"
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
  `,
})
export class ShowVisibilityComponent {
  readonly code = input.required<string>();
  readonly state = input<string | undefined>();
  /** From the staff board; a later board read follows unless a change is under way. */
  readonly visibility = input<Visibility | undefined>();
  /** The board answer it came with: every read reconciles, even an unchanged value. */
  readonly read = input<unknown>();

  private readonly source = inject(ShowVisibilitySource);
  private readonly saved = signal<Visibility | undefined>(undefined);
  private readsSinceSave = 0;
  /** Bumped per show: a save that settles after a switch (even back) is dropped. */
  private generation = 0;
  private lastBoard?: Visibility;
  protected readonly $busy = signal(false);
  protected readonly $error = signal('');
  protected readonly $value = computed(
    () => this.saved() ?? this.visibility() ?? 'unlisted',
  );

  constructor() {
    effect(() => {
      this.code();
      // Another show: nothing of the last one stays, even mid-save.
      untracked(() => {
        this.generation++;
        this.saved.set(undefined);
        this.$error.set('');
        this.$busy.set(false);
        this.lastBoard = undefined;
      });
    });
    effect(() => {
      const board = this.visibility();
      this.read();
      // The board answered again: it is the truth, unless a change is under
      // way. One read may have left before the save, so a read that still
      // disagrees rules only from the second one on. An error stays until
      // the value itself changes.
      untracked(() => {
        if (this.$busy()) return;
        if (board !== this.lastBoard) this.$error.set('');
        this.lastBoard = board;
        if (this.saved() === undefined) return;
        this.readsSinceSave++;
        if (board === this.saved() || this.readsSinceSave > 1)
          this.saved.set(undefined);
      });
    });
  }

  protected async set(on: boolean): Promise<void> {
    const visibility: Visibility = on ? 'public' : 'unlisted';
    const before = this.$value();
    if (this.$busy() || visibility === before) return;
    const code = this.code();
    const generation = this.generation;
    const current = () => generation === this.generation;
    this.$busy.set(true);
    this.$error.set('');
    this.saved.set(visibility);
    try {
      const now = await this.source.set(code, visibility);
      if (current()) {
        this.saved.set(now);
        this.readsSinceSave = 0;
        // What the board will say: a later read of it is no change.
        this.lastBoard = now;
      }
    } catch (err) {
      if (!current()) return;
      this.saved.set(before);
      this.readsSinceSave = 0;
      const status = err instanceof HttpErrorResponse ? err.status : 0;
      this.$error.set(
        status === 403 || status === 404
          ? "Only the team's owner or an admin can change this."
          : errorText(err, 'The visibility was not changed. Try again.'),
      );
    } finally {
      if (current()) this.$busy.set(false);
    }
  }
}
