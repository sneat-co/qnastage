// The per-person caption editor (addendum R4b): the name defaults to the
// profile's display title (full name, else user ID) and shows as the
// placeholder; the note is empty by default.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  output,
  signal,
  effect,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { type Caption, displayTitle, type FixturePerson } from '../fixtures';

@Component({
  selector: 'qnastage-sd-caption-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonItem, IonInput, IonButton],
  template: `
    <ion-item lines="none">
      <ion-input
        [attr.data-test]="'caption-name-' + person().userID"
        label="Name line"
        labelPlacement="stacked"
        maxlength="40"
        [placeholder]="$profileName()"
        [value]="$name()"
        (ionInput)="$name.set($any($event).detail.value ?? ''); emitDraft()"
      />
    </ion-item>
    <ion-item lines="none">
      <ion-input
        [attr.data-test]="'caption-note-' + person().userID"
        label="Note line (optional)"
        labelPlacement="stacked"
        maxlength="60"
        placeholder="e.g. Founder of QnAStage.tv"
        [value]="$note()"
        (ionInput)="$note.set($any($event).detail.value ?? ''); emitDraft()"
      />
    </ion-item>
    <ion-item lines="none">
      <ion-button
        size="small"
        (click)="saved.emit({ name: $name(), note: $note() })"
        >{{ saveLabel() }}</ion-button
      >
      <ion-button
        size="small"
        fill="clear"
        [disabled]="!$name()"
        (click)="$name.set(''); emitDraft()"
        >Reset to profile name</ion-button
      >
      <ion-button size="small" fill="clear" (click)="cancelled.emit()"
        >Cancel</ion-button
      >
    </ion-item>
  `,
})
export class CaptionEditorComponent {
  readonly person = input.required<FixturePerson>();
  readonly value = input<Caption | undefined>();
  readonly saveLabel = input('Save caption');
  readonly saved = output<Caption>();
  readonly cancelled = output<void>();
  /** Every keystroke, for a live tile preview. */
  readonly draft = output<Caption>();
  protected readonly $profileName = computed(() => displayTitle(this.person()));
  protected readonly $name = signal('');
  protected readonly $note = signal('');

  protected emitDraft(): void {
    this.draft.emit({ name: this.$name(), note: this.$note() });
  }

  constructor() {
    effect(() => {
      const v = this.value();
      this.$name.set(v?.name ?? '');
      this.$note.set(v?.note ?? '');
    });
  }
}
