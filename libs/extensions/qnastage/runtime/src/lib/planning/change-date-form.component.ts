// The date form of a published show, opened under its "My shows" row
// (change_show_date). /{code} of a published show is the public audience
// page, so this is the one place its organiser moves the start after the
// visit that published it. Same fields, sentences and API call as the planned
// page's date card; a published show's date can't be removed, so there is no
// Remove here. Entry: the row's "Change date". Exit: Save (the row shows the
// new start) or Cancel (the row is unchanged).

import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  OnInit,
  output,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import {
  dateDiffers,
  QNASTAGE_TIME_ZONE,
  type DateDraft,
  dateProblems,
  draftOf,
  durationChoices,
  durationText,
  slotOf,
  todayIn,
} from './plan-dates';
import { QNASTAGE_PLANNING_API, type PlannedShow } from './planning-api';
import { planningErrorText } from './planning-errors';

import { TimeZonePickerComponent } from './time-zone-picker.component';

@Component({
  selector: 'qnastage-change-date-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './planning-page.scss',
  imports: [
    TimeZonePickerComponent,
    IonButton,
    IonInput,
    IonItem,
    IonLabel,
    IonNote,
    IonSelect,
    IonSelectOption,
    IonSpinner,
  ],
  template: `
    <div class="date-panel" data-test="date-form" animate.enter="enter">
      <div class="date-grid">
        <ion-item>
          <ion-input
            type="date"
            label="Date"
            labelPlacement="stacked"
            data-test="date"
            [min]="today()"
            [value]="$draft().date"
            [disabled]="$busy()"
            (ionInput)="setDraft({ date: $any($event).detail.value ?? '' })"
          />
        </ion-item>
        <ion-item>
          <ion-input
            type="time"
            label="Start time"
            labelPlacement="stacked"
            data-test="time"
            [value]="$draft().time"
            [disabled]="$busy()"
            (ionInput)="setDraft({ time: $any($event).detail.value ?? '' })"
          />
        </ion-item>
        <ion-item>
          <ion-select
            label="Length"
            labelPlacement="stacked"
            interface="popover"
            data-test="duration"
            [value]="$draft().durationMinutes"
            [disabled]="$busy()"
            (ionChange)="
              setDraft({ durationMinutes: +$any($event).detail.value })
            "
          >
            @for (m of durations($draft().durationMinutes); track m) {
              <ion-select-option [value]="m">{{
                durationOf(m)
              }}</ion-select-option>
            }
          </ion-select>
        </ion-item>
      </div>
      <qnastage-time-zone-picker
        [zone]="$zone()"
        [disabled]="$busy()"
        (zoneChange)="setZone($event)"
      />
      <ion-item lines="none">
        <ion-note class="ion-text-wrap hint" data-test="move-note"
          >The start can move at most twice after publishing.</ion-note
        >
      </ion-item>
      <ion-item lines="none">
        <ion-note class="ion-text-wrap hint" data-test="public-note"
          >The public show page shows the new date as soon as you
          save.</ion-note
        >
      </ion-item>
      @if ($tried()) {
        @for (p of $problems(); track p) {
          <ion-item lines="none" animate.enter="enter" animate.leave="leave">
            <ion-label class="ion-text-wrap problem" data-test="date-problem">{{
              p
            }}</ion-label>
          </ion-item>
        }
      }
      @if ($error(); as e) {
        <ion-item lines="none" animate.enter="enter" animate.leave="leave">
          <ion-label class="ion-text-wrap problem" data-test="date-error">{{
            e
          }}</ion-label>
        </ion-item>
      }
      <div class="actions">
        @if (dateChanged()) {
          <ion-button
            data-test="save-date"
            animate.enter="enter"
            [disabled]="$busy()"
            (click)="save()"
          >
            @if ($busy()) {
              <ion-spinner name="dots" aria-hidden="true" />
              <span class="sr-only">Saving</span>
            } @else {
              Save date
            }
          </ion-button>
        }
        <ion-button
          fill="clear"
          data-test="cancel-date"
          [disabled]="$busy()"
          (click)="closed.emit()"
          >Cancel</ion-button
        >
      </div>
    </div>
  `,
})
export class ChangeDateFormComponent implements OnInit {
  private readonly api = inject(QNASTAGE_PLANNING_API);
  private readonly zone = inject(QNASTAGE_TIME_ZONE);
  /** The form's time zone: the browser's until the user picks another (not stored). */
  protected readonly $zone = signal(this.zone);

  /** The published show whose start moves. */
  readonly show = input.required<PlannedShow>();
  /** change_show_date's answer. */
  readonly saved = output<PlannedShow>();
  readonly closed = output<void>();

  protected readonly durations = durationChoices;
  protected readonly durationOf = durationText;
  protected readonly today = () => todayIn(this.$zone());
  protected readonly $draft = signal<DateDraft>(draftOf({}, this.$zone()));
  protected readonly $problems = signal<string[]>([]);
  protected readonly $tried = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);
  protected readonly $busy = signal(false);

  ngOnInit(): void {
    this.$draft.set(draftOf(this.show(), this.$zone()));
    this.$problems.set(dateProblems(this.$draft(), this.$zone()));
  }

  /** Save shows only once the start or length would move (founder, 2026-11-20). */
  protected dateChanged(): boolean {
    return dateDiffers(this.show(), this.$draft(), this.$zone());
  }

  protected setZone(zone: string): void {
    this.$zone.set(zone);
    this.$problems.set(dateProblems(this.$draft(), zone));
  }

  protected setDraft(change: Partial<DateDraft>): void {
    this.$draft.update((d) => ({ ...d, ...change }));
    this.$problems.set(dateProblems(this.$draft(), this.$zone()));
  }

  protected async save(): Promise<void> {
    if (this.$busy()) return;
    this.$tried.set(true);
    this.$error.set(undefined);
    // Fresh at submit time: the start can pass while the form sits open.
    this.$problems.set(dateProblems(this.$draft(), this.$zone(), new Date()));
    if (this.$problems().length) return;
    const show = this.show();
    this.$busy.set(true);
    try {
      const moved = await this.api.changeShowDate({
        spaceID: show.spaceID,
        showID: show.id,
        ...slotOf(this.$draft(), this.$zone()),
      });
      this.saved.emit(moved);
    } catch (err) {
      this.$error.set(
        planningErrorText(
          err,
          'We could not tell whether the date was saved. Reload the page to check.',
          'change-date',
        ),
      );
    } finally {
      this.$busy.set(false);
    }
  }
}
