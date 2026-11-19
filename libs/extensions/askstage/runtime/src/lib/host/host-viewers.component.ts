import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
  untracked,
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
import {
  ViewerRolesSource,
  type ShowContact,
  type ShowViewers,
} from './viewer-roles-source';

/**
 * Viewers of a video show, on the host dashboard (also for a demo): add a
 * person by their space contact ID, remove one. A viewer watches inside the
 * call, muted and with the camera off. A show has up to 20 viewers, a demo 2.
 * Entry: the host dashboard of a scheduled or live show. No exit: it works in place.
 * The current viewers (with names) come from show_viewers and are read again
 * after every add or remove. The host finds people to add with a
 * search-as-you-type over show_contacts (the Space's people, by name); the
 * typed contact ID is a fallback shown only when that search is unavailable.
 */
/** Unicode code points, the way the server counts a search. */
function runeCount(s: string): number {
  return [...s].length;
}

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
            data-test="viewer-search"
            label="Add a viewer"
            labelPlacement="stacked"
            placeholder="Search people by name"
            autocomplete="off"
            [value]="$query()"
            [disabled]="$busy() || $searchUnavailable()"
            (ionInput)="onQuery($any($event).detail.value ?? '')"
          />
          @if ($searching()) {
            <ion-spinner slot="end" name="dots" />
          }
        </ion-item>
        @if ($searchHint(); as hint) {
          <ion-item>
            <ion-note
              class="ion-text-wrap"
              role="status"
              data-test="search-hint"
              >{{ hint }}</ion-note
            >
          </ion-item>
        }
        @for (c of $results(); track c.contactID) {
          <ion-item data-test="search-result">
            <ion-label class="ion-text-wrap">{{
              c.name || c.contactID
            }}</ion-label>
            <ion-button
              slot="end"
              size="small"
              data-test="add-result"
              [disabled]="$busy()"
              (click)="add(c.contactID)"
              >Add</ion-button
            >
          </ion-item>
        }
        @if ($searchUnavailable()) {
          <ion-item>
            <ion-note class="ion-text-wrap" data-test="search-unavailable">{{
              $searchNotAllowed()
                ? 'You can add viewers by their contact ID.'
                : 'Searching people is not available right now. You can add or remove a viewer by its contact ID.'
            }}</ion-note>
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
              (click)="add($contact().trim())"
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
          </ion-item>
        }
        @if ($busy()) {
          <ion-item><ion-spinner name="dots" /></ion-item>
        }
        @if ($list(); as list) {
          <ion-item data-test="viewer-count">
            <ion-label
              >{{ list.viewers.length }} of {{ list.limit }} viewers</ion-label
            >
          </ion-item>
          @for (v of list.viewers; track v.contactID) {
            <ion-item data-test="viewer-row">
              <ion-label class="ion-text-wrap">{{
                v.name || v.contactID
              }}</ion-label>
              <ion-button
                slot="end"
                fill="clear"
                size="small"
                [disabled]="$busy()"
                (click)="remove(v.contactID)"
                >Remove</ion-button
              >
            </ion-item>
          } @empty {
            <ion-item>
              <ion-note class="ion-text-wrap">No viewers yet.</ion-note>
            </ion-item>
          }
        } @else if ($listProblem()) {
          <ion-item>
            <ion-note class="ion-text-wrap" data-test="viewer-list-problem"
              >The list of viewers is not available right now. You can still add
              or remove a viewer by contact ID.</ion-note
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
  protected readonly $query = signal('');
  protected readonly $searching = signal(false);
  protected readonly $searchUnavailable = signal(false);
  /** 404: the host is not a member of the Space, so there is nobody to search. */
  protected readonly $searchNotAllowed = signal(false);
  protected readonly $searchProblem = signal('');
  private readonly $found = signal<readonly ShowContact[] | undefined>(
    undefined,
  );
  /** Matches that are not viewers already. */
  protected readonly $results = computed(() => {
    const have = new Set(this.$list()?.viewers.map((v) => v.contactID));
    return (this.$found() ?? []).filter((c) => !have.has(c.contactID));
  });
  protected readonly $searchHint = computed(() => {
    const q = this.$query().trim();
    if (this.$searchUnavailable() || this.$searching() || !q) return '';
    if (this.$searchProblem()) return this.$searchProblem();
    if (runeCount(q) < 2) return 'Type at least 2 letters.';
    if (runeCount(q) > 64) return 'Use 2 to 64 letters.';
    const found = this.$found();
    if (found === undefined) return '';
    if (!found.length) return 'No one matches. Check the spelling.';
    return this.$results().length
      ? ''
      : 'Everyone who matches is a viewer already.';
  });
  private searchTimer?: ReturnType<typeof setTimeout>;
  private searchSeq = 0;
  protected readonly $busy = signal(false);
  protected readonly $list = signal<ShowViewers | undefined>(undefined);
  protected readonly $listProblem = signal(false);
  protected readonly $message = signal('');
  protected readonly $problem = signal('');

  protected onQuery(value: string): void {
    this.$query.set(value);
    clearTimeout(this.searchTimer);
    const seq = ++this.searchSeq;
    const q = value.trim();
    this.$found.set(undefined);
    this.$searchProblem.set('');
    // The server counts Unicode code points: 2 to 64.
    if (runeCount(q) < 2 || runeCount(q) > 64) {
      this.$searching.set(false);
      return;
    }
    this.$searching.set(true);
    this.searchTimer = setTimeout(() => void this.search(q, seq), 300);
  }

  private async search(q: string, seq: number): Promise<void> {
    try {
      const found = await this.source.contacts(
        this.code(),
        q,
        this.life.signal,
      );
      if (seq !== this.searchSeq || this.life.signal.aborted) return;
      this.$found.set(found);
    } catch (e) {
      if (seq !== this.searchSeq || this.life.signal.aborted) return;
      // Only "not available" (503) or "not allowed" (404) turns search off; a bad
      // query (400) or a network error leaves it on, and the next keystroke retries.
      const status = (e as { status?: number })?.status;
      if (status === 503 || status === 404) {
        this.$searchUnavailable.set(true);
        this.$searchNotAllowed.set(status === 404);
      } else {
        this.$searchProblem.set(
          status === 400
            ? 'Use 2 to 64 letters.'
            : 'The search did not work. Type again to retry.',
        );
      }
    } finally {
      if (seq === this.searchSeq) this.$searching.set(false);
    }
  }

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      clearTimeout(this.searchTimer);
      this.life.abort();
    });
    effect(() => {
      const code = this.code();
      untracked(() => void this.refresh(code));
    });
  }

  /** The show's current viewers, with names (host, Space owner or admin only). */
  private async refresh(code: string): Promise<void> {
    try {
      const list = await this.source.list(code, this.life.signal);
      if (this.code() !== code || this.life.signal.aborted) return;
      this.$list.set(list);
      this.$listProblem.set(false);
    } catch {
      if (this.code() !== code || this.life.signal.aborted) return;
      this.$list.set(undefined);
      this.$listProblem.set(true);
    }
  }

  protected async add(id: string): Promise<void> {
    if (!id || this.$busy()) return;
    await this.run(async () => {
      const a = await this.source.grant(this.code(), id, this.life.signal);
      if (a?.contactID !== id || a.role !== 'viewer') throw new Error();
      this.$contact.set('');
      this.$query.set('');
      this.$found.set(undefined);
      this.$message.set('Viewer added. They can watch inside the call.');
      await this.refresh(this.code());
    }, 'The viewer could not be added. Check the contact ID and your permission to assign roles.');
  }

  protected async remove(id: string): Promise<void> {
    if (!id || this.$busy()) return;
    await this.run(async () => {
      const a = await this.source.revoke(this.code(), id, this.life.signal);
      if (a?.contactID !== id) throw new Error();
      if (this.$contact().trim() === id) this.$contact.set('');
      this.$message.set('Viewer removed. They cannot re-enter the call.');
      await this.refresh(this.code());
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
