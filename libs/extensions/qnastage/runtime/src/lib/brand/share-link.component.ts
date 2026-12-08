// B2: share or copy a show's one link (askstage.tv/show/{code}), on the show
// page and in Studio. "Share" opens the device's share sheet where the browser
// has one (Web Share); "Copy link" puts the link on the clipboard. Both stay
// on this page; the result is announced politely.

import { DOCUMENT } from '@angular/common';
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
import { IonButton } from '@ionic/angular/ion-button';

/** The canonical address of a show's page under /ask/{handle}/{slug}. */
export function showURL(handle: string, slug: string): string {
  return `https://askstage.tv/ask/${handle}/${slug}`;
}

@Component({
  selector: 'qnastage-share-link',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton],
  template: `
    <ion-button
      size="small"
      fill="outline"
      data-test="copy-link"
      (click)="copy()"
      >Copy link</ion-button
    >
    @if (canShare) {
      <ion-button
        size="small"
        fill="outline"
        data-test="share-link"
        (click)="share()"
        >Share</ion-button
      >
    }
    <span class="said" role="status" aria-live="polite">{{ said() }}</span>
  `,
  styles: `
    :host {
      display: inline-flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 4px;
    }
    .said {
      font-size: 0.85em;
      color: var(--ion-color-medium);
    }
  `,
})
export class ShareLinkComponent {
  readonly handle = input<string>('');
  readonly slug = input<string>('');
  /** Optional explicit URL override. */
  readonly href = input<string>('');
  readonly title = input('');

  private readonly nav = inject(DOCUMENT).defaultView?.navigator;
  protected readonly canShare = typeof this.nav?.share === 'function';
  protected readonly said = signal('');
  private readonly url = computed(() => {
    const explicit = this.href().trim();
    if (explicit) return explicit;
    const h = this.handle().trim();
    const s = this.slug().trim();
    return h && s ? showURL(h, s) : 'https://askstage.tv/shows/';
  });
  // Another show (the page is reused): nothing said yet.
  private readonly forget = effect(() => {
    this.url();
    untracked(() => this.said.set(''));
  });

  protected async copy(): Promise<void> {
    try {
      if (!this.nav?.clipboard) throw new Error('no clipboard');
      await this.nav.clipboard.writeText(this.url());
      this.said.set('Link copied');
    } catch {
      this.said.set(`Copy this link: ${this.url()}`);
    }
  }

  protected async share(): Promise<void> {
    try {
      await this.nav?.share({
        title: this.title() || 'AskStage show',
        text: 'Ask and vote on the questions',
        url: this.url(),
      });
      this.said.set('');
    } catch (err) {
      // The viewer closed the sheet: nothing to say.
      if ((err as DOMException)?.name !== 'AbortError')
        this.said.set(`Copy this link: ${this.url()}`);
    }
  }
}
