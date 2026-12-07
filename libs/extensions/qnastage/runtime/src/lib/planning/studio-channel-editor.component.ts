import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  type OnChanges,
  output,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import {
  MAX_PAGE_CHANNELS,
  PAGE_CHANNEL_PLATFORMS,
  QNASTAGE_PLANNING_API,
  parsePageChannelInput,
  platformMeta,
  type PageChannel,
  type PageChannelPlatform,
} from './planning-api';
import { planningErrorText } from './planning-errors';

/**
 * Inline channel manager for a single AskStage page: add/remove up to 5
 * creator channels (YouTube, Twitch, Kick, TikTok, X, Instagram, Podcast, Other)
 * and persist them on the Space record via POST qnastage/set_space_channels.
 */
@Component({
  selector: 'qnastage-studio-channel-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonButton,
    IonInput,
    IonItem,
    IonList,
    IonNote,
    IonSelect,
    IonSelectOption,
  ],
  styles: `
    .editor {
      border-top: 1px solid var(--ion-border-color, #d9c9dc);
      padding: 12px 16px 16px;
      background: rgba(241, 232, 245, 0.25);
    }
    .editor-head {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      justify-content: space-between;
      gap: 4px 12px;
      margin-bottom: 10px;
      h3 {
        margin: 0;
        font-size: 14px;
        font-weight: 700;
        white-space: nowrap;
      }
    }
    .chips {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      margin-bottom: 10px;
    }
    .chip {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      padding: 4px 10px;
      border-radius: 999px;
      border: 1px solid var(--ion-border-color, #d9c9dc);
      background: var(--ion-card-background, #fffdf9);
      font-size: 13px;
      font-weight: 600;
    }
    .chip-platform {
      font-size: 11px;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: var(--ion-color-primary, #653c87);
    }
    .chip-remove {
      appearance: none;
      border: 0;
      background: transparent;
      color: var(--ion-color-medium, #66516f);
      cursor: pointer;
      font-size: 15px;
      line-height: 1;
      padding: 0 2px;
      &:hover {
        color: var(--ion-color-danger, #a92e21);
      }
    }
    .add-row {
      display: grid;
      grid-template-columns: minmax(120px, 155px) minmax(0, 1fr) auto;
      gap: 8px;
      align-items: end;
    }
    @media (max-width: 600px) {
      .add-row {
        grid-template-columns: 1fr;
      }
    }
    .add-row ion-item {
      --background: var(--ion-card-background, #fffdf9);
      --border-radius: 12px;
      border: 1px solid var(--ion-border-color, #d9c9dc);
      border-radius: 12px;
    }
    .editor-actions {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      margin-top: 12px;
    }
    .problem {
      color: var(--ion-color-danger, #a92e21);
      font-size: 13px;
      margin: 8px 0 0;
    }
    .hint {
      color: var(--ion-color-medium, #66516f);
      font-size: 13px;
      margin: 6px 0 0;
    }
  `,
  template: `
    <div class="editor enter" data-test="channel-editor">
      <div class="editor-head">
        <h3>Connected channels ({{ $draft().length }}/{{ maxChannels }})</h3>
        <ion-note class="hint">
          Link your YouTube, Twitch, Kick, TikTok, X, or podcast channels to
          this page.
        </ion-note>
      </div>

      @if ($draft().length) {
        <div class="chips" data-test="channel-editor-chips">
          @for (ch of $draft(); track ch.platform + ':' + ch.handle; let i = $index) {
            <span class="chip" data-test="channel-editor-chip">
              <span class="chip-platform">{{ meta(ch.platform).shortLabel }}</span>
              <span>{{ ch.handle }}</span>
              <button
                type="button"
                class="chip-remove"
                [attr.aria-label]="'Remove ' + ch.handle"
                [disabled]="$busy()"
                data-test="channel-editor-remove"
                (click)="removeAt(i)"
              >
                ×
              </button>
            </span>
          }
        </div>
      } @else {
        <p class="hint">No channels added yet.</p>
      }

      @if ($draft().length < maxChannels) {
        <form class="add-row" (submit)="$event.preventDefault(); addChannel()">
          <ion-list lines="none" style="background: transparent; padding: 0">
            <ion-item lines="none">
              <ion-select
                data-test="channel-editor-platform"
                label="Platform"
                labelPlacement="stacked"
                interface="popover"
                [value]="$platform()"
                [disabled]="$busy()"
                (ionChange)="onPlatformChange($any($event).detail.value)"
              >
                @for (p of platforms; track p.id) {
                  <ion-select-option [value]="p.id">{{
                    p.label
                  }}</ion-select-option>
                }
              </ion-select>
            </ion-item>
          </ion-list>
          <ion-list lines="none" style="background: transparent; padding: 0">
            <ion-item lines="none">
              <ion-input
                data-test="channel-editor-input"
                label="Channel handle or URL"
                labelPlacement="stacked"
                [placeholder]="$placeholder()"
                autocomplete="off"
                autocapitalize="off"
                [value]="$raw()"
                [disabled]="$busy()"
                (ionInput)="onRawInput($event.detail.value ?? '')"
              />
            </ion-item>
          </ion-list>
          <ion-button
            type="submit"
            fill="outline"
            size="small"
            data-test="channel-editor-add"
            [disabled]="$busy() || !$raw().trim()"
            >Add</ion-button
          >
        </form>
      }

      @if ($error(); as err) {
        <p class="problem" role="alert" data-test="channel-editor-error">
          {{ err }}
        </p>
      }

      <div class="editor-actions">
        <ion-button
          size="small"
          data-test="channel-editor-save"
          [disabled]="$busy()"
          (click)="save()"
          >{{ $busy() ? 'Saving…' : 'Save channels' }}</ion-button
        >
        <ion-button
          fill="outline"
          size="small"
          data-test="channel-editor-cancel"
          [disabled]="$busy()"
          (click)="closed.emit()"
          >Cancel</ion-button
        >
      </div>
    </div>
  `,
})
export class StudioChannelEditorComponent implements OnChanges {
  private readonly api = inject(QNASTAGE_PLANNING_API);

  readonly spaceID = input.required<string>();
  readonly initial = input<readonly PageChannel[]>([]);
  readonly saved = output<readonly PageChannel[]>();
  readonly closed = output<void>();

  protected readonly platforms = PAGE_CHANNEL_PLATFORMS;
  protected readonly maxChannels = MAX_PAGE_CHANNELS;
  protected readonly meta = platformMeta;

  protected readonly $draft = signal<readonly PageChannel[]>([]);
  protected readonly $platform = signal<PageChannelPlatform>('youtube');
  protected readonly $raw = signal('');
  protected readonly $busy = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);
  protected readonly $placeholder = computed(
    () => platformMeta(this.$platform()).placeholder,
  );

  private initialized = false;

  ngOnChanges(): void {
    if (!this.initialized) {
      this.$draft.set([...this.initial()]);
      this.initialized = true;
    }
  }

  protected onPlatformChange(value: PageChannelPlatform): void {
    this.$platform.set(value);
    this.$error.set(undefined);
  }

  protected onRawInput(value: string): void {
    this.$raw.set(value);
    this.$error.set(undefined);
  }

  protected addChannel(): void {
    const parsed = parsePageChannelInput(this.$raw(), this.$platform());
    if (parsed.problem || !parsed.channel) {
      this.$error.set(parsed.problem ?? 'Enter a valid channel.');
      return;
    }
    const next = parsed.channel;
    const exists = this.$draft().some(
      (c) =>
        c.platform === next.platform &&
        c.handle.toLowerCase() === next.handle.toLowerCase(),
    );
    if (exists) {
      this.$error.set(`${next.handle} is already listed on this page.`);
      return;
    }
    if (this.$draft().length >= MAX_PAGE_CHANNELS) {
      this.$error.set(`You can connect up to ${MAX_PAGE_CHANNELS} channels.`);
      return;
    }
    this.$draft.update((list) => [...list, next]);
    this.$raw.set('');
    this.$error.set(undefined);
  }

  protected removeAt(index: number): void {
    this.$draft.update((list) => list.filter((_, i) => i !== index));
    this.$error.set(undefined);
  }

  protected async save(): Promise<void> {
    if (this.$busy()) return;
    // If the user typed a channel into the input and clicked Save directly, include it.
    if (this.$raw().trim()) {
      const before = this.$draft().length;
      this.addChannel();
      if (this.$error() || this.$draft().length === before) return;
    }
    if (!this.api.setSpaceChannels) {
      this.saved.emit(this.$draft());
      return;
    }
    this.$busy.set(true);
    this.$error.set(undefined);
    try {
      const updated = await this.api.setSpaceChannels(
        this.spaceID(),
        this.$draft(),
      );
      this.saved.emit(updated);
    } catch (err) {
      this.$error.set(
        planningErrorText(
          err,
          'We could not save your channels right now. Please try again.',
        ),
      );
    } finally {
      this.$busy.set(false);
    }
  }
}
