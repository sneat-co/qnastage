import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  inject,
  input,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { errorCode, errorText, viewerLimitText } from '../api-errors';
import { ViewerRolesSource } from './viewer-roles-source';

/**
 * Viewers of a video show, on the host dashboard (also for a demo): add a
 * person by their space contact ID, remove one. A viewer watches inside the
 * call, muted and with the camera off. A show has up to 20 viewers, a demo 2.
 * Entry: the host dashboard of a scheduled or live show. No exit: it works in place.
 * The server keeps no list for this screen, so it lists the viewers added in
 * this visit; a contact ID can also be removed by typing it.
 */
@Component({
  selector: 'askstage-host-viewers',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonCard,
    IonInput,
    IonItem,
    IonItemDivider,
    IonLabel,
    IonList,
    IonNote,
    IonSpinner,
  ],
  template: `
    <ion-card data-test="host-viewers">
      <ion-item-divider color="light">
        <ion-label><h2>Viewers</h2></ion-label>
      </ion-item-divider>
      <ion-list lines="none">
        <ion-item>
          <ion-note class="ion-text-wrap"
            >Viewers watch inside the video call, muted and with the camera off.
            {{
              demo() ? 'A demo can have up to 2.' : 'A show can have up to 20.'
            }}</ion-note
          >
        </ion-item>
        <ion-item>
          <ion-input
            data-test="viewer-contact"
            label="Space contact ID"
            labelPlacement="stacked"
            autocomplete="off"
            [value]="$contact()"
            [disabled]="$busy()"
            (ionInput)="$contact.set($any($event).detail.value ?? '')"
          />
        </ion-item>
        <ion-item>
          <ion-button
            data-test="add-viewer"
            [disabled]="$busy() || !$contact().trim()"
            (click)="add()"
            >Add viewer</ion-button
          >
          <ion-button
            fill="outline"
            color="medium"
            data-test="remove-viewer"
            [disabled]="$busy() || !$contact().trim()"
            (click)="remove($contact().trim())"
            >Remove viewer</ion-button
          >
          @if ($busy()) {
            <ion-spinner name="dots" />
          }
        </ion-item>
        @for (id of $added(); track id) {
          <ion-item data-test="viewer-row">
            <ion-label class="ion-text-wrap">{{ id }}</ion-label>
            <ion-button
              slot="end"
              fill="clear"
              size="small"
              [disabled]="$busy()"
              (click)="remove(id)"
              >Remove</ion-button
            >
          </ion-item>
        }
        @if ($message(); as m) {
          <ion-item>
            <ion-label
              class="ion-text-wrap"
              role="status"
              data-test="viewers-message"
              >{{ m }}</ion-label
            >
          </ion-item>
        }
        @if ($problem(); as p) {
          <ion-item color="danger">
            <ion-label
              class="ion-text-wrap"
              role="alert"
              data-test="viewers-problem"
              >{{ p }}</ion-label
            >
          </ion-item>
        }
      </ion-list>
    </ion-card>
  `,
})
export class HostViewersComponent {
  readonly code = input.required<string>();
  readonly demo = input(false);
  private readonly source = inject(ViewerRolesSource);
  private readonly life = new AbortController();
  protected readonly $contact = signal('');
  protected readonly $busy = signal(false);
  protected readonly $added = signal<readonly string[]>([]);
  protected readonly $message = signal('');
  protected readonly $problem = signal('');

  constructor() {
    inject(DestroyRef).onDestroy(() => this.life.abort());
  }

  protected async add(): Promise<void> {
    const id = this.$contact().trim();
    if (!id || this.$busy()) return;
    await this.run(async () => {
      const a = await this.source.grant(this.code(), id, this.life.signal);
      if (a?.contactID !== id || a.role !== 'viewer') throw new Error();
      this.$added.update((l) => (l.includes(id) ? l : [...l, id]));
      this.$contact.set('');
      this.$message.set('Viewer added. They can watch inside the call.');
    }, 'The viewer could not be added. Check the contact ID and your permission to assign roles.');
  }

  protected async remove(id: string): Promise<void> {
    if (!id || this.$busy()) return;
    await this.run(async () => {
      const a = await this.source.revoke(this.code(), id, this.life.signal);
      if (a?.contactID !== id) throw new Error();
      this.$added.update((l) => l.filter((x) => x !== id));
      if (this.$contact().trim() === id) this.$contact.set('');
      this.$message.set('Viewer removed. They cannot re-enter the call.');
    }, 'The viewer could not be removed. Try again.');
  }

  private async run(fn: () => Promise<void>, failure: string): Promise<void> {
    this.$busy.set(true);
    this.$message.set('');
    this.$problem.set('');
    try {
      await fn();
    } catch (e) {
      if (this.life.signal.aborted) return;
      this.$problem.set(
        errorCode(e) === 'viewer_limit'
          ? viewerLimitText(this.demo())
          : errorText(e, failure),
      );
    } finally {
      if (!this.life.signal.aborted) this.$busy.set(false);
    }
  }
}
