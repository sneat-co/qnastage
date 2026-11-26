import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonCardHeader } from '@ionic/angular/ion-card-header';
import { IonCardTitle } from '@ionic/angular/ion-card-title';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import type { StreamLayoutPreset } from './host-source';

const layouts = [
  { key: 'automatic', label: 'Automatic' },
  { key: 'side-by-side', label: 'Side by side' },
  { key: 'speaker-focus', label: 'Speaker focus' },
  { key: 'question-focus', label: 'Question focus' },
] as const satisfies readonly { key: StreamLayoutPreset; label: string }[];
type Layout = (typeof layouts)[number];

@Component({
  selector: 'qnastage-stream-layout-controls',
  imports: [IonButton, IonCard, IonCardContent, IonCardHeader, IonCardTitle],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ion-card>
      <ion-card-header>
        <ion-card-title>Broadcast layout</ion-card-title>
      </ion-card-header>
      <ion-card-content>
        @for (layout of availableLayouts(); track layout.key) {
          <ion-button
            size="small"
            [attr.aria-pressed]="currentLayout() === layout.key"
            [fill]="currentLayout() === layout.key ? 'solid' : 'outline'"
            [disabled]="busy() || !connected()"
            (click)="apply(layout)"
            >{{ layout.label }}</ion-button
          >
        }
        @if (notice(); as message) {
          <p role="status">{{ message }}</p>
        }
      </ion-card-content>
    </ion-card>
  `,
})
export class StreamLayoutControlsComponent {
  readonly code = input.required<string>();
  readonly connected = input.required<boolean>();
  readonly currentLayout = input<StreamLayoutPreset>();
  readonly settled = output<void>();
  readonly questionFocusAvailable = input(false);
  protected readonly availableLayouts = computed(() =>
    layouts.filter(
      ({ key }) => key !== 'question-focus' || this.questionFocusAvailable(),
    ),
  );
  protected readonly busy = signal(false);
  protected readonly notice = signal('');
  private readonly api = inject(SneatApiService);

  protected async apply(layout: Layout): Promise<void> {
    if (this.busy() || !this.connected()) return;
    this.busy.set(true);
    this.notice.set('Changing broadcast layout…');
    try {
      const response = await firstValueFrom(
        this.api.post<{ verticalStopped?: boolean }>(
          'qnastage/set_stream_layout',
          {
            code: this.code(),
            preset: layout.key,
          },
        ),
      );
      this.notice.set(
        response.verticalStopped
          ? `${layout.label} applied to landscape. The portrait feed stopped.`
          : `${layout.label} applied.`,
      );
    } catch {
      this.notice.set(
        'The broadcast layout could not be changed. Check the stream status.',
      );
    } finally {
      this.busy.set(false);
      this.settled.emit();
    }
  }
}
