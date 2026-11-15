// The host and moderator dashboard at /host/{code}: the waiting queue
// (approve, decline), the question on air (mark answered, hide), the approved
// list by votes (present, hide), the answered list (hide) and the audience's
// questions switch (pause, reopen any number of times, close for good). Typed questions only: no video-clip UI (clips are not
// approved) and no AI text.
// Flow map:
//   side menu "Host a show" / home "Hosting a show?" ──▶ /host (enter code) ──Open──▶ this page
//   this page ──Back──▶ /host
//   this page (signed out) ──Sign in──▶ /login#/host/{code} ──▶ back here
//   this page (unknown code, not staff, or no connection) ──Enter another code──▶ /host
//   this page ──Open the audience page──▶ /{code} (new tab)
//   every command ──▶ stays here; the lists refresh from the server
//   Delete (planning show) ──▶ /host (replaceUrl): the show no longer exists

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  OnDestroy,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { AlertController } from '@ionic/angular/alert-controller';
import { IonBackButton } from '@ionic/angular/ion-back-button';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonIcon } from '@ionic/angular/ion-icon';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonItemGroup } from '@ionic/angular/ion-item-group';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSegment } from '@ionic/angular/ion-segment';
import { IonSegmentButton } from '@ionic/angular/ion-segment-button';
import { IonSkeletonText } from '@ionic/angular/ion-skeleton-text';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonText } from '@ionic/angular/ion-text';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { loginRedirectPath } from '@sneat/auth-core';
import { AudienceBoardService } from '../audience/audience-board.service';
import { ASKSTAGE_AUDIENCE_VIEWER } from '../audience/audience-source';
import type { BoardRow } from '../board/board-sync';
import { HostBoardService, type QuestionCommand } from './host-board.service';
import {
  agoText,
  approvedActions,
  showActions,
  canFinish,
  groupApproved,
  isOver,
  orderQueue,
  permissionsOf,
  queueActions,
  submissionsActions,
  type DashboardContext,
} from './host-dashboard';
import type { WaitingQuestion } from './host-source';

type Tab = 'queue' | 'approved';

@Component({
  selector: 'askstage-host-dashboard-page',
  templateUrl: './host-dashboard-page.component.html',
  styleUrl: './host-dashboard-page.component.scss',
  providers: [AudienceBoardService, HostBoardService],
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonButtons,
    IonBackButton,
    IonButton,
    IonContent,
    IonCard,
    IonList,
    IonItem,
    IonItemGroup,
    IonItemDivider,
    IonLabel,
    IonNote,
    IonBadge,
    IonIcon,
    IonText,
    IonSegment,
    IonSegmentButton,
    IonSkeletonText,
    IonSpinner,
  ],
})
export class HostDashboardPageComponent implements OnDestroy {
  /** The show code, from the route (/host/{code}). */
  readonly code = input.required<string>();

  protected readonly board = inject(AudienceBoardService);
  protected readonly staff = inject(HostBoardService);
  private readonly alerts = inject(AlertController);
  private readonly router = inject(Router);
  private readonly viewer = inject(ASKSTAGE_AUDIENCE_VIEWER);

  /** Undefined until sign-in state is known. */
  protected readonly $signedIn = toSignal(this.viewer.signedIn);

  protected readonly skeletonRows = [1, 2, 3];
  protected readonly $tab = signal<Tab>('queue');
  private readonly $now = signal(Date.now());
  private readonly clockTimer = setInterval(
    () => this.$now.set(Date.now()),
    30_000,
  );

  protected readonly $answer = this.staff.$answer;
  protected readonly $role = computed(() => this.$answer()?.role);
  protected readonly $perm = computed(() => permissionsOf(this.$role()));
  protected readonly $title = computed(
    () => this.$answer()?.header.title || 'AskStage show',
  );
  // P6: the public fields from the highest version seen (BoardSync takes the
  // staff answer's fields too), so the dashboard and the list agree.
  protected readonly $state = computed(
    () => this.board.$view()?.state ?? this.$answer()?.state,
  );
  protected readonly $submissions = computed(
    () => this.board.$view()?.submissions ?? this.$answer()?.submissions,
  );
  protected readonly $over = computed(() => isOver(this.$state()));

  protected readonly $groups = computed(() =>
    groupApproved(this.board.$view()),
  );
  protected readonly $queue = computed(() => orderQueue(this.staff.$queue()));

  protected readonly $ctx = computed<DashboardContext>(() => ({
    role: this.$role(),
    state: this.$state(),
    submissions: this.$submissions(),
    onAir: this.board.$view()?.current,
    connected: this.staff.$connected(),
    busy: this.staff.$busy(),
  }));
  protected readonly $subActions = computed(() =>
    submissionsActions(this.$ctx()),
  );
  protected readonly $hasDate = computed(
    () => !!this.$answer()?.header.start,
  );
  protected readonly $show = computed(() =>
    showActions(this.$ctx(), this.$hasDate()),
  );
  protected readonly $startText = computed(() => {
    const start = this.$answer()?.header.start;
    const t = start ? Date.parse(start) : NaN;
    if (Number.isNaN(t)) return 'No date yet';
    return new Date(t).toLocaleString(undefined, {
      weekday: 'short',
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    });
  });

  constructor() {
    effect(() => {
      const code = this.code();
      if (!this.$signedIn()) return;
      // The public list opens only once the server has accepted this person
      // as staff, so a refused dashboard reads nothing else.
      let boardOpen = false;
      this.staff.open(code, (fields) => {
        if (!boardOpen) {
          boardOpen = true;
          this.board.open(code);
        }
        this.board.seen(fields);
      });
    });
  }

  ngOnDestroy(): void {
    clearInterval(this.clockTimer);
    this.staff.close();
    this.board.close();
  }

  protected queueActions(q: WaitingQuestion) {
    return queueActions(this.$ctx(), q);
  }

  protected approvedActions(row: BoardRow) {
    const a = approvedActions(this.$ctx(), row);
    // Never act on a question whose text the page is withholding (P1).
    return row.text === undefined ? { ...a, hide: false, present: false } : a;
  }

  protected canFinish(row: BoardRow | undefined): boolean {
    return canFinish(this.$ctx(), row);
  }

  protected ago(q: WaitingQuestion): string {
    return agoText(q.submittedAt, this.$now());
  }

  protected onTab(ev: Event): void {
    const v = (ev as CustomEvent).detail?.value;
    if (v === 'queue' || v === 'approved') this.$tab.set(v);
  }

  protected run(command: QuestionCommand, id: string): void {
    void this.staff.command(command, id);
  }

  protected async confirmHide(row: BoardRow): Promise<void> {
    const onAir = row.id === this.board.$view()?.current;
    const alert = await this.alerts.create({
      header: onAir ? 'Hide the question on air?' : 'Hide this question?',
      message: onAir
        ? `“${row.text ?? ''}” goes off air and leaves the audience's list at once. It cannot be shown again.`
        : `“${row.text ?? ''}” leaves the audience's list at once and cannot be shown again.`,
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        {
          text: 'Hide',
          role: 'destructive',
          handler: () => this.run('hide', row.id),
        },
      ],
    });
    await alert.present();
  }

  protected async confirmClose(): Promise<void> {
    const alert = await this.alerts.create({
      header: 'Close questions?',
      message:
        'Nobody can send a new question for the rest of this show. Voting stays open until the show ends.',
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        {
          text: 'Close questions',
          role: 'destructive',
          handler: () => void this.staff.setSubmissions('closed'),
        },
      ],
    });
    await alert.present();
  }

  /** Set date: a stub picker until the calendar flow is wired (owner 06:55Z: a date creates the calendar entry). */
  protected async askDate(): Promise<void> {
    const alert = await this.alerts.create({
      header: this.$hasDate() ? 'Change the date' : 'Set the date',
      message: 'Setting a date does not publish the show.',
      inputs: [{ name: 'start', type: 'datetime-local' }],
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        {
          text: 'Save',
          handler: (v: { start?: string }) => {
            const t = v.start ? Date.parse(v.start) : NaN;
            if (Number.isNaN(t)) return false;
            void this.staff.setDate(new Date(t).toISOString());
            return true;
          },
        },
      ],
    });
    await alert.present();
  }

  protected async confirmPublish(): Promise<void> {
    await this.confirm(
      'Publish this show?',
      'Its public page appears and people can subscribe. Payment, or a show from your pack or subscription, is taken now.',
      'Publish',
      () => this.staff.showCommand('publish'),
    );
  }

  protected startShow(): void {
    void this.staff.showCommand('start');
  }

  protected async confirmCancel(): Promise<void> {
    await this.confirm(
      'Cancel this show?',
      'This is final. Subscribers are emailed, and waiting questions are not shown.',
      'Cancel show',
      () => this.staff.showCommand('cancel'),
      'Keep the show',
    );
  }

  protected async confirmEnd(): Promise<void> {
    await this.confirm(
      'End the show?',
      'Nothing can be put on air after this. Votes are counted; you can still hide a question.',
      'End show',
      () => this.staff.showCommand('end'),
    );
  }

  protected async confirmDelete(): Promise<void> {
    await this.confirm(
      'Delete this show?',
      'It has not been published. It is removed for good.',
      'Delete',
      async () => {
        if (await this.staff.showCommand('delete'))
          await this.router.navigateByUrl('/host', { replaceUrl: true });
      },
    );
  }

  private async confirm(
    header: string,
    message: string,
    ok: string,
    run: () => Promise<unknown>,
    cancel = 'Cancel',
  ): Promise<void> {
    const alert = await this.alerts.create({
      header,
      message,
      buttons: [
        { text: cancel, role: 'cancel' },
        {
          text: ok,
          role: ok === 'Publish' ? undefined : 'destructive',
          handler: () => void run().catch(console.error),
        },
      ],
    });
    await alert.present();
  }

  protected pause(): void {
    void this.staff.setSubmissions('paused');
  }

  protected resume(): void {
    void this.staff.setSubmissions('open');
  }

  protected signIn(): void {
    this.router
      .navigateByUrl(loginRedirectPath(this.router.url))
      .catch(console.error);
  }

  protected retry(): void {
    void this.staff.read();
    this.board.reconnect();
  }
}
