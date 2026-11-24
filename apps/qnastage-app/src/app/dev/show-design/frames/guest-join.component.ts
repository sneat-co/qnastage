// Guest (participant) pre-join with the caption agreement (R4c/R4d): the
// moderator's line overwrites the user's unless the user rejects it; then the
// user does not join until both agree.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  signal,
} from '@angular/core';
import { IonTitle } from '@ionic/angular/ion-title';
import { type Caption, oneLineCaption, PEOPLE, SHOW_TITLE } from '../fixtures';
import { FRAME_IMPORTS } from './frame-kit';

type Agreement = 'pending' | 'agreed' | 'rejected';

@Component({
  selector: 'qnastage-sd-guest-join',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [...FRAME_IMPORTS, IonTitle],
  template: `
    <qnastage-sd-styles />
    <ion-header>
      <ion-toolbar color="light"
        ><ion-title
          ><span class="kicker">Joining as a guest</span><br />{{
            title
          }}</ion-title
        ></ion-toolbar
      >
    </ion-header>
    <ion-content>
      <div class="sd-page narrow">
        <p class="sd-row" style="padding: 8px 12px 0; margin: 0">
          <qnastage-sd-tag scope="missing" note="guest join R7.1a" />
          <qnastage-sd-tag scope="approved-r4cd" note="caption agreement" />
        </p>
        <ion-card>
          <ion-item-divider color="light"
            ><ion-label
              ><h2>Before you join</h2>
              <p><qnastage-sd-sim /></p></ion-label
          ></ion-item-divider>
          <div class="pad">
            <div
              class="sd-tile self"
              [style.background]="'hsl(' + me.hue + ' 35% 42%)'"
              role="img"
              aria-label="Simulated camera preview (no camera is used)"
            >
              {{ me.initials }}
              <span class="sd-cap" data-test="guest-caption">{{
                $shown()
              }}</span>
            </div>
            <p class="sd-small sd-muted">
              Simulated preview: the prototype never turns on your camera or
              microphone.
            </p>
          </div>
          @if ($status() === 'pending') {
            <div class="banner" role="alert" data-test="pending-banner">
              <b>The moderator edited your caption</b>
              <p>
                Your line: <q>{{ userLine }}</q>
              </p>
              <p>
                Moderator's line: <q>{{ modLine }}</q>
              </p>
              <div class="sd-row">
                <ion-button
                  size="small"
                  data-test="accept-mod"
                  (click)="accept()"
                  >Accept</ion-button
                >
                <ion-button
                  size="small"
                  fill="outline"
                  color="danger"
                  data-test="reject-mod"
                  (click)="reject()"
                  >Reject</ion-button
                >
              </div>
            </div>
          } @else if ($status() === 'rejected') {
            <div class="banner" role="status">
              <b
                >You kept your line: <q>{{ userLine }}</q></b
              >
              <p>The moderator needs to agree before you join.</p>
              <div class="sd-row sd-small">
                <span>Simulate moderator:</span>
                <ion-button
                  size="small"
                  fill="outline"
                  data-test="sim-mod-accept"
                  (click)="moderatorAccepts()"
                  >Accepts your line</ion-button
                >
                <qnastage-sd-sim />
              </div>
            </div>
          } @else {
            <p class="sd-note" data-test="agreed">
              Caption agreed: <q>{{ $shown() }}</q>
            </p>
          }
          <ion-list lines="none">
            <ion-item>
              <ion-button
                data-test="join"
                [disabled]="$status() === 'rejected'"
                (click)="
                  $announce.set(
                    'Join is simulated: the prototype never opens the room.'
                  )
                "
                >Join backstage</ion-button
              >
            </ion-item>
            @if ($status() === 'rejected') {
              <ion-item
                ><ion-note color="danger" data-test="join-blocked"
                  >Waiting for the moderator to agree on your caption</ion-note
                ></ion-item
              >
            } @else if ($status() === 'pending') {
              <ion-item
                ><ion-note
                  >The moderator's line applies unless you reject it
                  (R4d).</ion-note
                ></ion-item
              >
            }
          </ion-list>
        </ion-card>
        <p
          class="sd-note"
          role="status"
          aria-live="polite"
          data-test="announce"
        >
          {{ $announce() || 'Every action here is simulated.' }}
        </p>
      </div>
    </ion-content>
  `,
  styles: `
    .narrow {
      max-width: 560px;
    }
    .kicker {
      font: 600 11px/1.4 var(--qnastage-mono);
      letter-spacing: 0.12em;
      text-transform: uppercase;
      color: var(--qnastage-muted);
    }
    .pad {
      padding: 12px 16px 0;
    }
    .self {
      max-width: 420px;
    }
    .banner {
      margin: 8px 16px;
      padding: 10px 14px;
      border-radius: 12px;
      background: #fff1cf;
    }
    .banner p {
      margin: 4px 0;
      font-size: 14px;
    }
  `,
})
export class GuestJoinComponent {
  protected readonly title = SHOW_TITLE;
  protected readonly me = PEOPLE[2];
  private readonly user: Caption = { name: '', note: 'Marathon coach' };
  private readonly moderator: Caption = { name: 'Jon P', note: '' };
  protected readonly userLine = oneLineCaption(this.me, this.user);
  protected readonly modLine = oneLineCaption(this.me, this.moderator);
  protected readonly $status = signal<Agreement>('pending');
  private readonly $agreedOn = signal<'user' | 'moderator'>('moderator');
  protected readonly $announce = signal('');
  /** While pending, the moderator's version is the one shown (it overwrites). */
  protected readonly $shown = computed(() =>
    this.$status() === 'rejected' ||
    (this.$status() === 'agreed' && this.$agreedOn() === 'user')
      ? this.userLine
      : this.modLine,
  );

  protected accept(): void {
    this.$agreedOn.set('moderator');
    this.$status.set('agreed');
    this.$announce.set(
      "You accepted the moderator's caption. You can join (simulated).",
    );
  }

  protected reject(): void {
    this.$status.set('rejected');
    this.$announce.set(
      "You rejected the moderator's caption. Join waits until you both agree.",
    );
  }

  protected moderatorAccepts(): void {
    this.$agreedOn.set('user');
    this.$status.set('agreed');
    this.$announce.set(
      'The moderator accepted your line (simulated). You can join.',
    );
  }
}
