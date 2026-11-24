import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  Injector,
  input,
  signal,
  untracked,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { distinctUntilChanged, merge } from 'rxjs';
import { AMASTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import { AudienceBroadcastConsentService } from '../call-in/audience-broadcast-consent.service';
import type { CallInScope } from '../call-in/call-in-source';
import {
  AMASTAGE_HOST_BROADCAST_SOURCE,
  hostBroadcastEntered,
  hostBroadcastStatus,
  readHostBroadcastWording,
  type HostBroadcastSelection,
  type HostBroadcastStatus,
} from './host-broadcast-source';

export interface HostBroadcastContext extends CallInScope {
  readonly stage: () => CallInScope;
  readonly retireRoom: () => void;
  readonly unresolvedStageWrite: () => boolean;
  readonly setUnresolvedStageWrite: (unresolved: boolean) => void;
}

interface Operation {
  readonly owner: HostBroadcastContext;
  readonly scope: CallInScope;
  readonly abort: AbortController;
}

const unknownSelection =
  'We could not confirm your request. The stage status below is from a fresh check when available.';

function responseCode(error: unknown): string | undefined {
  const code = (error as { error?: { error?: { code?: unknown } } })?.error
    ?.error?.code;
  return typeof code === 'string' ? code : undefined;
}

function problem(error: unknown): string {
  const status = (error as { status?: number })?.status;
  if (status === 401 || status === 403 || status === 404)
    return 'Host stage selection is unavailable for this account or show.';
  if (status === 409) {
    return responseCode(error) === 'host_broadcast_not_ready'
      ? 'The stage is not ready. Check the stage status before trying again.'
      : 'The current show does not allow host stage selection.';
  }
  return 'Unable to check host stage selection.';
}

@Component({
  selector: 'amastage-host-broadcast-panel',
  templateUrl: './host-broadcast-panel.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonButton, IonCard, IonItem, IonItemDivider, IonLabel, IonList],
})
export class HostBroadcastPanelComponent {
  readonly context = input.required<HostBroadcastContext>();
  protected readonly wording = readHostBroadcastWording();
  protected readonly consent = inject(AudienceBroadcastConsentService);
  private readonly injector = inject(Injector);
  private readonly $snapshot = signal<HostBroadcastStatus | undefined>(
    undefined,
  );
  private readonly $pendingWrite = signal(false);
  private operation?: Operation;
  protected readonly $selection = signal<HostBroadcastSelection | undefined>(
    undefined,
  );
  protected readonly $intent = signal<HostBroadcastStatus | undefined>(
    undefined,
  );
  protected readonly $busy = signal(false);
  protected readonly $problem = signal<string | undefined>(undefined);
  protected readonly $notice = signal<string | undefined>(undefined);
  protected readonly $canSelect = computed(() => {
    const snapshot = this.$snapshot();
    return (
      !!snapshot &&
      this.stageAvailable() &&
      !this.$busy() &&
      !this.consent.$busy() &&
      snapshot.wording === this.wording?.wording &&
      (!snapshot.selected || snapshot.consent !== 'yes')
    );
  });

  constructor() {
    const viewer = inject(AMASTAGE_AUDIENCE_VIEWER);
    // The API may be awaiting an auth token. Retire the subscription in the
    // same viewer emission, before a new actor's token can resolve it.
    merge(
      viewer.signedIn.pipe(distinctUntilChanged()),
      viewer.userID.pipe(distinctUntilChanged()),
    )
      .pipe(takeUntilDestroyed())
      .subscribe(() => {
        this.consent.close();
        this.retireStage();
      });
    effect((onCleanup) => {
      const context = this.context();
      if (!context.current()) return;
      untracked(() => this.consent.open(context));
      onCleanup(() => this.consent.close());
    });
    effect((onCleanup) => {
      const context = this.context();
      const stage = context.stage();
      if (!this.wording || !context.current() || !stage.current()) return;
      untracked(() => void this.refresh());
      onCleanup(() => this.retireStage(true));
    });
  }

  protected stageAvailable(): boolean {
    const context = this.context();
    return !!this.wording && context.current() && context.stage().current();
  }

  protected canWithdraw(): boolean {
    return this.consent.canWithdraw(
      this.context(),
      this.hasUnresolvedStageWrite(),
    );
  }

  protected checkConsent(): void {
    if (!this.$busy()) void this.consent.check(this.context());
  }

  protected withdraw(): void {
    if (!this.canWithdraw()) return;
    const context = this.context();
    // Send only after both the old stage attempt and the old room have retired.
    void this.consent.withdraw(context, this.hasUnresolvedStageWrite(), () => {
      context.setUnresolvedStageWrite(false);
      this.retireStage();
      context.retireRoom();
    });
  }

  private hasUnresolvedStageWrite(): boolean {
    const owner = this.context();
    return (
      (this.operation?.owner === owner && this.$pendingWrite()) ||
      owner.unresolvedStageWrite()
    );
  }

  protected confirm(): void {
    if (this.$canSelect()) this.$intent.set(this.$snapshot());
  }

  protected cancel(): void {
    this.$intent.set(undefined);
  }

  protected async refresh(): Promise<void> {
    const operation = this.begin();
    if (!operation) return;
    try {
      await this.read(operation);
    } finally {
      this.settled(operation);
    }
  }

  protected async select(intent: HostBroadcastStatus): Promise<void> {
    if (
      !this.$canSelect() ||
      this.$intent() !== intent ||
      this.$snapshot() !== intent
    )
      return;
    const operation = this.begin();
    if (!operation) return;
    this.$pendingWrite.set(true);
    try {
      const answer = await this.injector
        .get(AMASTAGE_HOST_BROADCAST_SOURCE)
        .enter(
          {
            code: operation.scope.code,
            wording: intent.wording,
            token: intent.token,
            affirmative: true,
          },
          operation.abort.signal,
        );
      if (!this.current(operation)) return;
      if (!hostBroadcastEntered(answer))
        throw Error('Unconfirmed host broadcast entry');
      this.$selection.set({ consent: 'yes', selected: true });
      void this.consent.confirmOffer(this.context());
    } catch (error) {
      if (!this.current(operation)) return;
      const status = (error as { status?: number })?.status;
      const stale =
        status === 409 && responseCode(error) === 'host_broadcast_stale';
      if (stale || !status || status === 408 || status >= 500) {
        if (!stale) operation.owner.setUnresolvedStageWrite(true);
        this.$notice.set(
          stale
            ? 'The stage changed. Review the latest status before choosing again.'
            : unknownSelection,
        );
        await this.read(operation);
      } else {
        this.$problem.set(problem(error));
      }
    } finally {
      this.settled(operation);
    }
  }

  private begin(): Operation | undefined {
    if (!this.stageAvailable() || this.$busy()) return undefined;
    const owner = this.context();
    const operation = {
      owner,
      scope: owner.stage(),
      abort: new AbortController(),
    };
    this.operation = operation;
    this.$busy.set(true);
    this.$intent.set(undefined);
    this.$snapshot.set(undefined);
    this.$selection.set(undefined);
    this.$problem.set(undefined);
    this.$notice.set(undefined);
    return operation;
  }

  private current(operation: Operation): boolean {
    const context = this.context();
    return (
      this.operation === operation &&
      !operation.abort.signal.aborted &&
      context === operation.owner &&
      context.current() &&
      context.stage() === operation.scope &&
      operation.scope.current()
    );
  }

  private async read(operation: Operation): Promise<void> {
    try {
      const snapshot = hostBroadcastStatus(
        await this.injector
          .get(AMASTAGE_HOST_BROADCAST_SOURCE)
          .status(operation.scope.code, operation.abort.signal),
      );
      if (!this.current(operation)) return;
      const { consent, selected } = snapshot;
      this.$selection.set({ consent, selected });
      if (consent === 'yes') this.consent.notePossibleConsent(operation.owner);
      if (snapshot.wording !== this.wording?.wording) {
        this.$problem.set('Host stage consent wording is unavailable.');
        return;
      }
      this.$snapshot.set(snapshot);
    } catch (error) {
      if (this.current(operation)) this.$problem.set(problem(error));
    }
  }

  private settled(operation: Operation): void {
    if (this.operation !== operation) return;
    this.operation = undefined;
    this.$busy.set(false);
    this.$pendingWrite.set(false);
  }

  private retireStage(retainPending = false): void {
    if (retainPending && this.$pendingWrite()) {
      this.operation?.owner.setUnresolvedStageWrite(true);
    }
    this.operation?.abort.abort();
    this.operation = undefined;
    this.$busy.set(false);
    this.$pendingWrite.set(false);
    this.$intent.set(undefined);
    this.$snapshot.set(undefined);
    this.$selection.set(undefined);
    this.$problem.set(undefined);
    this.$notice.set(undefined);
  }
}
