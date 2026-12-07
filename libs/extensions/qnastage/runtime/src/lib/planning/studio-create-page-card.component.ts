import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSelect } from '@ionic/angular/ion-select';
import { IonSelectOption } from '@ionic/angular/ion-select-option';
import { errorCode } from '../api-errors';
import { OrganiserSpace } from './organiser-space';
import type { PlanningSpace } from './planner';
import {
  PAGE_CHANNEL_PLATFORMS,
  QNASTAGE_PLANNING_API,
  normalizeAskHandle,
  parsePageChannelInput,
  platformMeta,
  validateAskHandle,
  type AskPageInfo,
  type PageChannel,
  type PageChannelPlatform,
} from './planning-api';
import { planningErrorText } from './planning-errors';

export interface CreatedAskPage {
  readonly space: PlanningSpace;
  readonly askPage: AskPageInfo | null;
  readonly channels: readonly PageChannel[];
}

/**
 * Inline Studio card for creating a new AskStage creator page (Space)
 * associated with a YouTube, Twitch, Kick, TikTok, X, Instagram, or Podcast
 * channel and a permanent askstage.tv/ask/<handle> URL.
 */
@Component({
  selector: 'qnastage-studio-create-page-card',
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
    IonSelect,
    IonSelectOption,
  ],
  styles: `
    .grid-2 {
      display: grid;
      grid-template-columns: minmax(140px, 180px) minmax(0, 1fr);
      gap: 0 8px;
    }
    @media (max-width: 600px) {
      .grid-2 {
        grid-template-columns: 1fr;
      }
    }
    .preview-pill {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      padding: 4px 10px;
      border-radius: 999px;
      background: var(--qnastage-panel, #f1e8f5);
      color: var(--qnastage-ink, #2e1845);
      font-size: 13px;
      font-weight: 600;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      padding: 8px 16px 16px;
    }
    .hint {
      color: var(--ion-color-medium, #66516f);
      font-size: 13px;
    }
    :host-context(.studio-main) ion-card {
      margin-inline: 0;
    }
  `,
  template: `
    <ion-card class="enter" data-test="create-page-card">
      <ion-item-divider color="light">
        <ion-label><h2>New Ask page</h2></ion-label>
        <ion-button
          slot="end"
          fill="clear"
          size="small"
          [disabled]="$busy()"
          data-test="create-page-close"
          (click)="cancelled.emit()"
          >Close</ion-button
        >
      </ion-item-divider>
      <form (submit)="$event.preventDefault(); submit()">
        <ion-list lines="none">
          <ion-item>
            <ion-input
              data-test="new-page-title"
              label="Page name"
              labelPlacement="stacked"
              placeholder="e.g. Alex Live Gaming or Behind the Mic"
              autocomplete="off"
              [value]="$title()"
              [disabled]="$busy() || !!$createdSpace()"
              (ionInput)="onTitleInput($event.detail.value ?? '')"
            />
          </ion-item>

          <div class="grid-2">
            <ion-item>
              <ion-select
                data-test="new-page-platform"
                label="Primary channel"
                labelPlacement="stacked"
                interface="popover"
                [value]="$platform()"
                [disabled]="$busy() || !!$createdSpace()"
                (ionChange)="onPlatformChange($any($event).detail.value)"
              >
                @for (p of platforms; track p.id) {
                  <ion-select-option [value]="p.id">{{
                    p.label
                  }}</ion-select-option>
                }
              </ion-select>
            </ion-item>
            <ion-item>
              <ion-input
                data-test="new-page-channel"
                label="Channel handle or link (optional)"
                labelPlacement="stacked"
                [placeholder]="$channelPlaceholder()"
                autocomplete="off"
                autocapitalize="off"
                [value]="$channelRaw()"
                [disabled]="$busy() || !!$createdSpace()"
                (ionInput)="onChannelInput($event.detail.value ?? '')"
              />
            </ion-item>
          </div>

          @if ($parsedChannel()?.channel; as ch) {
            <ion-item lines="none">
              <span class="preview-pill" data-test="new-page-channel-preview">
                {{ meta(ch.platform).label }} · {{ ch.handle }}
              </span>
            </ion-item>
          } @else if ($parsedChannel()?.problem; as chErr) {
            <ion-item lines="none" data-test="new-page-channel-error">
              <ion-note color="danger" class="ion-text-wrap">{{
                chErr
              }}</ion-note>
            </ion-item>
          }

          <ion-item>
            <ion-input
              data-test="new-page-handle"
              label="Ask page handle"
              labelPlacement="stacked"
              [placeholder]="$suggestedHandle() || 'alexgaming'"
              autocomplete="off"
              autocapitalize="off"
              [value]="$handleRaw()"
              [disabled]="$busy()"
              (ionInput)="onHandleInput($event.detail.value ?? '')"
            />
          </ion-item>
          @if ($effectiveHandle().handle && !$effectiveHandle().problem) {
            <ion-item lines="none">
              <ion-note
                class="ion-text-wrap hint"
                data-test="new-page-handle-preview"
              >
                Public audience link:
                <strong>askstage.tv/ask/{{ $effectiveHandle().handle }}</strong>
              </ion-note>
            </ion-item>
          }

          @if ($error(); as err) {
            <ion-item lines="none" data-test="new-page-error">
              <ion-note color="danger" class="ion-text-wrap">{{
                err
              }}</ion-note>
            </ion-item>
          }
        </ion-list>

        <div class="actions">
          <ion-button
            type="submit"
            data-test="new-page-submit"
            [disabled]="$busy() || !$canSubmit()"
            >{{
              $busy()
                ? 'Creating…'
                : $createdSpace()
                  ? 'Save handle & open page'
                  : 'Create Ask page'
            }}</ion-button
          >
          @if ($createdSpace(); as space) {
            <ion-button
              fill="outline"
              data-test="new-page-skip-handle"
              [disabled]="$busy()"
              (click)="finishWithoutHandle(space)"
              >Open page without handle</ion-button
            >
          } @else {
            <ion-button
              fill="outline"
              data-test="new-page-cancel"
              [disabled]="$busy()"
              (click)="cancelled.emit()"
              >Cancel</ion-button
            >
          }
        </div>
      </form>
    </ion-card>
  `,
})
export class StudioCreatePageCardComponent {
  private readonly organiser = inject(OrganiserSpace);
  private readonly api = inject(QNASTAGE_PLANNING_API);

  readonly created = output<CreatedAskPage>();
  readonly cancelled = output<void>();

  protected readonly platforms = PAGE_CHANNEL_PLATFORMS;
  protected readonly meta = platformMeta;

  protected readonly $title = signal('');
  protected readonly $platform = signal<PageChannelPlatform>('youtube');
  protected readonly $channelRaw = signal('');
  protected readonly $handleRaw = signal('');
  protected readonly $handleEdited = signal(false);
  protected readonly $busy = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);
  /** Remembered if create_space succeeded but handle claim conflicted, so retry never creates a duplicate page. */
  protected readonly $createdSpace = signal<PlanningSpace | undefined>(
    undefined,
  );
  private savedChannels: readonly PageChannel[] = [];
  private requestID?: string;

  protected readonly $channelPlaceholder = computed(
    () => platformMeta(this.$platform()).placeholder,
  );

  protected readonly $parsedChannel = computed(() => {
    const raw = this.$channelRaw().trim();
    if (!raw) return undefined;
    return parsePageChannelInput(raw, this.$platform());
  });

  protected readonly $suggestedHandle = computed(() => {
    const ch = this.$parsedChannel()?.channel;
    if (ch) return normalizeAskHandle(ch.handle);
    const title = this.$title().trim();
    return title ? normalizeAskHandle(title) : '';
  });

  protected readonly $effectiveHandle = computed(() => {
    const raw = this.$handleEdited()
      ? this.$handleRaw().trim()
      : this.$handleRaw().trim() || this.$suggestedHandle();
    if (!raw) return { handle: '' };
    return validateAskHandle(raw);
  });

  protected readonly $canSubmit = computed(() => {
    if (this.$createdSpace()) {
      const h = this.$effectiveHandle();
      return !!h.handle && !h.problem;
    }
    if (!this.$title().trim()) return false;
    const ch = this.$parsedChannel();
    if (ch?.problem) return false;
    const h = this.$effectiveHandle();
    if (this.$handleRaw().trim() && h.problem) return false;
    return true;
  });

  protected onTitleInput(value: string): void {
    this.$title.set(value);
    this.$error.set(undefined);
  }

  protected onPlatformChange(value: PageChannelPlatform): void {
    this.$platform.set(value);
    this.$error.set(undefined);
  }

  protected onChannelInput(value: string): void {
    this.$channelRaw.set(value);
    this.$error.set(undefined);
    const detected = parsePageChannelInput(value, this.$platform()).channel;
    if (detected && detected.platform !== this.$platform()) {
      this.$platform.set(detected.platform);
    }
  }

  protected onHandleInput(value: string): void {
    this.$handleEdited.set(true);
    this.$handleRaw.set(value);
    this.$error.set(undefined);
  }

  protected finishWithoutHandle(space: PlanningSpace): void {
    this.created.emit({
      space,
      askPage: null,
      channels: this.savedChannels,
    });
  }

  protected async submit(): Promise<void> {
    if (this.$busy() || !this.$canSubmit()) return;
    const title = this.$title().trim();
    const channel = this.$parsedChannel()?.channel;
    const wantedHandle = this.$effectiveHandle();

    this.$busy.set(true);
    this.$error.set(undefined);
    try {
      let space = this.$createdSpace();
      if (!space) {
        this.requestID ??= `qnastage-page-${globalThis.crypto?.randomUUID?.() ?? `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`}`;
        space = await this.organiser.createPage(title, this.requestID);
        this.$createdSpace.set(space);
        if (channel && this.api.setSpaceChannels) {
          this.savedChannels = await this.api
            .setSpaceChannels(space.id, [channel])
            .catch(() => [] as readonly PageChannel[]);
        } else if (channel) {
          this.savedChannels = [channel];
        }
      }

      let askPage: AskPageInfo | null = null;
      if (wantedHandle.handle && !wantedHandle.problem && this.api.claimAskPage) {
        try {
          askPage = await this.api.claimAskPage(space.id, wantedHandle.handle);
        } catch (err) {
          const taken = errorCode(err) === 'ask_handle_unavailable';
          this.$handleEdited.set(true);
          this.$handleRaw.set(wantedHandle.handle);
          this.$error.set(
            taken
              ? `Your page "${space.title}" was created, but "${wantedHandle.handle}" is already taken. Try another handle or open the page now.`
              : `Your page "${space.title}" was created, but we could not claim "${wantedHandle.handle}" yet. Retry or open the page now.`,
          );
          return;
        }
      }

      this.created.emit({
        space,
        askPage,
        channels: this.savedChannels,
      });
    } catch (err) {
      this.$error.set(
        planningErrorText(
          err,
          'We could not create your new Ask page right now. Please try again.',
        ),
      );
    } finally {
      this.$busy.set(false);
    }
  }
}
