import {
  ChangeDetectionStrategy,
  Component,
  input,
  model,
} from '@angular/core';
import { IonItem } from '@ionic/angular/ion-item';
import { IonInput } from '@ionic/angular/ion-input';

@Component({
  selector: 'askstage-show-channel-fields',
  imports: [IonItem, IonInput],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ion-item
      ><ion-input
        data-test="channel-platform"
        label="Channel platform"
        labelPlacement="stacked"
        [value]="platform()"
        [disabled]="disabled()"
        (ionInput)="platform.set($event.detail.value ?? '')"
    /></ion-item>
    <ion-item
      ><ion-input
        data-test="channel-handle"
        label="Channel @handle or ID"
        labelPlacement="stacked"
        helperText="We verify this channel’s audience when you publish with a show credit."
        [value]="handle()"
        [disabled]="disabled()"
        (ionInput)="handle.set($event.detail.value ?? '')"
    /></ion-item>
  `,
})
export class ShowChannelFieldsComponent {
  readonly disabled = input(false);
  readonly platform = model.required<string>();
  readonly handle = model.required<string>();
}
