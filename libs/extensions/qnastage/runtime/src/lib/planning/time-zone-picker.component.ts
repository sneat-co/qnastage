// The date forms' time zone (founder, 2026-11-20: "Can we add timezone
// selector - a dropdown with text search?"). The browser's zone by default;
// a choice applies to this form only and is not stored: the show's start is
// saved as an absolute time, so the zone only says how the fields are read.
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonModal } from '@ionic/angular/ion-modal';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSearchbar } from '@ionic/angular/ion-searchbar';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';

export interface ZoneOption {
  readonly id: string;
  /** "Europe/Dublin" as words: "Europe / Dublin". */
  readonly name: string;
  /** "GMT+1", "GMT−5:30" now. */
  readonly offset: string;
}

/**
 * Every IANA zone the browser knows, UTC always among them (some engines
 * leave it out of supportedValuesOf), and `current` when it is a zone the
 * list lacks (an alias such as Europe/Kiev).
 */
export function allZones(current?: string): readonly string[] {
  const intl = Intl as unknown as {
    supportedValuesOf?: (key: string) => string[];
  };
  const zones = [...(intl.supportedValuesOf?.('timeZone') ?? [])];
  if (!zones.includes('UTC')) zones.unshift('UTC');
  if (current && !zones.includes(current) && zoneOffset(current) !== '')
    zones.push(current);
  return zones;
}

/** The zone's current offset as the browser names it, e.g. "GMT+1". */
export function zoneOffset(zone: string, at: Date = new Date()): string {
  try {
    const part = new Intl.DateTimeFormat('en-GB', {
      timeZone: zone,
      timeZoneName: 'shortOffset',
    })
      .formatToParts(at)
      .find((p) => p.type === 'timeZoneName');
    // ICU may write a negative offset with U+2212; searches type "-".
    return (part?.value ?? '').replace(/\u2212/g, '-');
  } catch {
    return '';
  }
}

export function zoneOption(zone: string, at?: Date): ZoneOption {
  return {
    id: zone,
    name: zone.replace(/_/g, ' ').replace(/\//g, ' / '),
    offset: zoneOffset(zone, at),
  };
}

/** The zone list, built once per page load (about 420 zones). */
let zoneOptions: readonly ZoneOption[] | undefined;

/** Zones whose name or offset contains every word of the query. */
export function matchZones(
  options: readonly ZoneOption[],
  query: string,
): readonly ZoneOption[] {
  const words = query
    .replace(/\u2212/g, '-')
    .toLowerCase()
    .split(/[\s/,_]+/)
    .filter(Boolean);
  if (!words.length) return options;
  return options.filter((o) => {
    const text = `${o.id} ${o.name} ${o.offset}`.toLowerCase();
    return words.every((w) => text.includes(w));
  });
}

@Component({
  selector: 'qnastage-time-zone-picker',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonButtons,
    IonContent,
    IonHeader,
    IonIcon,
    IonItem,
    IonLabel,
    IonList,
    IonModal,
    IonNote,
    IonSearchbar,
    IonTitle,
    IonToolbar,
  ],
  template: `
    <ion-item
      button
      lines="none"
      data-test="zone-picker"
      [disabled]="disabled()"
      (click)="open()"
    >
      <ion-label class="ion-text-wrap">
        <p>Time zone</p>
        <div class="zone-name" data-test="zone">{{ $current().name }}</div>
      </ion-label>
      <ion-note slot="end">{{ $current().offset }}</ion-note>
    </ion-item>
    <ion-modal
      [isOpen]="$open()"
      (didDismiss)="$open.set(false)"
      (didPresent)="focusSearch()"
    >
      <ng-template>
        <ion-header>
          <ion-toolbar>
            <ion-title>Time zone</ion-title>
            <ion-buttons slot="end">
              <ion-button data-test="zone-close" (click)="$open.set(false)"
                >Close</ion-button
              >
            </ion-buttons>
          </ion-toolbar>
          <ion-toolbar>
            <ion-searchbar
              #search
              data-test="zone-search"
              aria-label="Search time zones"
              placeholder="City, region or GMT+1"
              [debounce]="0"
              [value]="$query()"
              (ionInput)="$query.set($event.detail.value ?? '')"
            />
          </ion-toolbar>
        </ion-header>
        <ion-content>
          <ion-list>
            @for (o of $matches(); track o.id) {
              <ion-item
                button
                data-test="zone-option"
                [detail]="false"
                [attr.aria-current]="o.id === zone() ? 'true' : null"
                (click)="choose(o.id)"
              >
                @if (o.id === zone()) {
                  <ion-icon
                    slot="start"
                    name="checkmark"
                    aria-hidden="true"
                    color="primary"
                  />
                }
                <ion-label [class.chosen]="o.id === zone()">{{
                  o.name
                }}</ion-label>
                <ion-note slot="end">{{ o.offset }}</ion-note>
              </ion-item>
            } @empty {
              <ion-item lines="none" data-test="zone-none">
                <ion-label class="ion-text-wrap"
                  >No time zone matches “{{ $query() }}”.</ion-label
                >
              </ion-item>
            }
          </ion-list>
        </ion-content>
      </ng-template>
    </ion-modal>
  `,
  styles: `
    .chosen {
      font-weight: 700;
    }
    .zone-name {
      font-size: 16px;
    }
  `,
})
export class TimeZonePickerComponent {
  readonly zone = input.required<string>();
  readonly disabled = input(false);
  readonly zoneChange = output<string>();

  protected readonly $open = signal(false);
  protected readonly $query = signal('');
  protected readonly $current = computed(() => zoneOption(this.zone()));
  private readonly search = viewChild<IonSearchbar>('search');
  protected readonly $matches = computed(() => {
    // Built on first open, then shared by every picker on the page.
    zoneOptions ??= allZones().map((z) => zoneOption(z));
    // This picker's zone, when the browser's list lacks it (an alias).
    const current = this.zone();
    const options =
      zoneOptions.some((o) => o.id === current) || zoneOffset(current) === ''
        ? zoneOptions
        : [...zoneOptions, zoneOption(current)];
    return matchZones(options, this.$query());
  });

  protected open(): void {
    this.$query.set('');
    this.$open.set(true);
  }

  protected focusSearch(): void {
    void this.search()?.setFocus();
  }

  protected choose(zone: string): void {
    this.$open.set(false);
    if (zone !== this.zone()) this.zoneChange.emit(zone);
  }
}
