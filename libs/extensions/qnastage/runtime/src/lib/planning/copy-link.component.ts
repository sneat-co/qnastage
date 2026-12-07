// A shareable link with a Copy button (the creator referral link on My
// profile, a voucher or code link in Studio). The field selects on focus so a
// refused clipboard can be copied by hand. Never a card: its host gives it one.
import {
  ChangeDetectionStrategy,
  Component,
  effect,
  input,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';

@Component({
  selector: 'qnastage-copy-link',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton],
  template: `
    @if (!compact()) {
      <label
        >{{ label()
        }}<input readonly [value]="url()" (focus)="field.select()" #field
      /></label>
    }
    <ion-button
      [size]="compact() ? 'small' : 'default'"
      [fill]="compact() ? 'clear' : 'solid'"
      data-test="copy-link"
      (click)="copy()"
      [disabled]="busy() || !url()"
      >{{ action() }}</ion-button
    >
    @if (message(); as text) {
      <p role="status">{{ text }}</p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    input {
      display: block;
      box-sizing: border-box;
      width: 100%;
      font: inherit;
      padding: 0.45rem;
    }
    p {
      margin: 0.25rem 0;
    }
  `,
})
export class CopyLinkComponent {
  readonly url = input.required<string>();
  readonly label = input('Link');
  /** Button caption; defaults to "Copy link". */
  readonly action = input('Copy link');
  /** Only the button (a list row's action); the link is not shown. */
  readonly compact = input(false);
  /** What a refused clipboard says. */
  readonly manual = input('Select the link and copy it manually.');
  protected readonly message = signal('');
  protected readonly busy = signal(false);

  constructor() {
    effect(() => {
      this.url();
      this.message.set('');
    });
  }

  protected async copy(): Promise<void> {
    const url = this.url();
    if (!url || this.busy()) return;
    this.busy.set(true);
    try {
      await navigator.clipboard.writeText(url);
      if (url === this.url()) this.message.set('Link copied.');
    } catch {
      if (url === this.url())
        this.message.set(this.compact() ? url : this.manual());
    } finally {
      this.busy.set(false);
    }
  }
}
