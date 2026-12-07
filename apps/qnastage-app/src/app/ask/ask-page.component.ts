import { DOCUMENT } from '@angular/common';
import { HttpParams } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  computed,
  effect,
  inject,
  input,
  type OnDestroy,
  type OnInit,
  signal,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { Meta, Title } from '@angular/platform-browser';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { IonContent } from '@ionic/angular/ion-content';
import { SneatApiService } from '@sneat/api';
import { AuthPanelComponent } from '@sneat/auth-ui';
import {
  QNASTAGE_PLANNER,
  QNASTAGE_TAB_STORE,
} from '@sneat/extension-qnastage';
import { firstValueFrom, map } from 'rxjs';
import { applyAskMeta, askMeta, resetAskMeta } from './ask-meta';

interface Question {
  readonly id: string;
  readonly text: string;
}

interface QuestionPage {
  readonly consentVersion?: string;
  readonly questions: readonly Question[];
  readonly next?: string;
}

interface Submission {
  readonly requestId: string;
  readonly text: string;
  readonly consentVersion: string;
  readonly userId?: string;
}

const teamHandles = new Set(['askstage', 'qnastage']);

@Component({
  selector: 'qnastage-ask-page',
  imports: [AuthPanelComponent, FormsModule, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <main [class.team-page]="teamPage()">
      @if (teamPage()) {
        <a class="home-link" href="/">AskStage.TV home</a>
        <header class="ask-hero">
          <div>
            <h1>Ask the <em>AskStage team</em></h1>
            <p>
              Ask about running your first show, working with a crew, or
              anything else about the product.
            </p>
          </div>
          <img
            src="assets/studio/ask.webp"
            width="900"
            height="600"
            alt="A woman wearing headphones speaks into a microphone."
          />
        </header>
      } @else {
        <a routerLink="/app">AskStage</a>
        <h1>Ask {{ handle() }}</h1>
      }

      @if (error(); as message) {
        <p role="alert">{{ message }}</p>
      }

      @if (receipt(); as id) {
        <section aria-label="Submission receipt">
          <p>Your question was sent for review.</p>
          <button type="button" [disabled]="busy()" (click)="withdraw(id)">
            Withdraw question
          </button>
          <a [routerLink]="['/ask', handle()]">Ask another question</a>
        </section>
      } @else if (page()) {
        <form class="question-form" (ngSubmit)="submit()">
          <label for="question">Your question</label>
          <textarea
            id="question"
            name="question"
            [(ngModel)]="text"
            required
            [readOnly]="!!pending()"
            maxlength="300"
            rows="4"
          ></textarea>
          <label>
            <input
              type="checkbox"
              name="consent"
              [(ngModel)]="consent"
              [disabled]="!!pending()"
              required
            />
            I agree that AskStage may publish this question if the Space
            approves it.
          </label>
          <button
            type="submit"
            [disabled]="
              busy() || !consent || !text.trim() || signedIn() === undefined
            "
          >
            {{ signedIn() === false ? 'Sign in to send' : 'Send question' }}
          </button>
        </form>
      } @else if (!error()) {
        <p role="status">Loading questions…</p>
      } @else {
        <button type="button" (click)="loadPublic()">Try again</button>
      }

      @if (showSignIn()) {
        <sneat-auth-panel [returnTo]="returnTo()" [showIntro]="false" />
        <button type="button" (click)="cancelSignIn()">Cancel sign-in</button>
      }
      @if (page(); as publicPage) {
        <h2>Published questions</h2>
        @for (question of publicPage.questions; track question.id) {
          <p>{{ question.text }}</p>
        } @empty {
          <p>No questions have been published yet.</p>
        }
        @if (publicPage.next; as next) {
          <button
            type="button"
            [disabled]="loadingPublic()"
            (click)="loadPublic(next)"
          >
            Load more
          </button>
        }
      }

      @if (signedIn() === false && !showSignIn()) {
        <p>
          <a routerLink="/login" [fragment]="path()">Sign in to moderate</a>
        </p>
      }

      @if (moderation(); as queue) {
        <h2>Moderation</h2>
        <button
          type="button"
          [disabled]="busy()"
          (click)="loadModeration('pending')"
        >
          Pending
        </button>
        <button
          type="button"
          [disabled]="busy()"
          (click)="loadModeration('approved')"
        >
          Published
        </button>
        @for (question of queue.questions; track question.id) {
          <article>
            <p>{{ question.text }}</p>
            @if (state() === 'pending') {
              <button
                type="button"
                [disabled]="busy()"
                (click)="moderate(question.id, 'approve')"
              >
                Approve
              </button>
            }
            <button
              type="button"
              [disabled]="busy()"
              (click)="moderate(question.id, 'reject')"
            >
              Remove
            </button>
          </article>
        } @empty {
          <p>No questions in this queue.</p>
        }
        @if (queue.next; as next) {
          <button
            type="button"
            [disabled]="busy()"
            (click)="loadModeration(state(), next)"
          >
            Load more
          </button>
        }
      }
    </main>
  `,
  styles: `
    main {
      max-width: 42rem;
      margin: auto;
      padding: 1.5rem;
    }
    .team-page {
      max-width: 64rem;
      padding: clamp(1rem, 4vw, 2rem);
    }
    .home-link {
      text-decoration: underline;
      text-underline-offset: 0.2em;
    }
    .ask-hero {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      align-items: center;
      gap: clamp(1rem, 4vw, 2.5rem);
      margin-block: 1rem 1.5rem;
      padding: clamp(1rem, 4vw, 2rem);
      border-radius: var(--qnastage-radius);
      background: var(--qnastage-hero);
    }
    .ask-hero h1 {
      margin-block: 0 0.75rem;
      font-size: clamp(2rem, 5vw, 3.5rem);
      font-weight: 700;
      line-height: 1.05;
    }
    .ask-hero em {
      display: block;
      color: var(--qnastage-plum);
      font-family: var(--qnastage-serif);
    }
    .ask-hero p {
      max-width: 37ch;
      margin: 0;
    }
    .ask-hero img {
      display: block;
      width: 100%;
      height: auto;
      border-radius: 1rem;
    }
    .team-page .question-form {
      padding: clamp(1rem, 4vw, 1.75rem);
      border: 1px solid var(--qnastage-line);
      border-radius: 1rem;
      background: var(--qnastage-surface);
    }
    .team-page .question-form button {
      justify-self: start;
      min-height: 2.75rem;
      border-radius: 999px;
    }
    @media (max-width: 40rem) {
      .ask-hero {
        grid-template-columns: minmax(0, 1fr);
      }
    }
    form,
    section {
      display: grid;
      gap: 1rem;
      margin-block: 1.5rem;
    }
    textarea {
      width: 100%;
      padding: 0.75rem;
    }
    button {
      font: inherit;
      color: var(--ion-color-primary-contrast);
      background: var(--ion-color-primary);
      padding: 0.65rem 1rem;
      border-radius: 0.35rem;
    }
    button:disabled {
      opacity: 0.55;
    }
    article,
    h2 {
      margin-block-start: 1.5rem;
    }
  `,
})
export class AskPageComponent implements OnInit, OnDestroy {
  readonly handle = input.required<string>();
  protected readonly teamPage = computed(() => teamHandles.has(this.handle()));
  protected readonly path = computed(
    () => '/ask/' + encodeURIComponent(this.handle()),
  );
  private readonly draftKey = computed(() =>
    this.teamPage()
      ? 'qnastage:team-ask:submission'
      : 'qnastage:ask:submission:' + this.handle(),
  );
  private readonly lifecycle = inject(DestroyRef);
  private readonly head = {
    title: inject(Title),
    meta: inject(Meta),
    document: inject(DOCUMENT),
  };
  private readonly api = inject(SneatApiService);
  private readonly planner = inject(QNASTAGE_PLANNER);
  private readonly tab = inject(QNASTAGE_TAB_STORE);
  private readonly router = inject(Router);
  protected readonly returnTo = computed(() => {
    const receipt = this.receipt();
    return receipt ? this.path() + '?question=' + receipt : this.path();
  });
  protected readonly signedIn = toSignal(this.planner.signedIn);
  private readonly userId = toSignal(this.planner.userID);
  private readonly account = toSignal(this.planner.account);
  private readonly query = toSignal(inject(ActivatedRoute).queryParamMap);
  protected readonly receipt = computed(() => {
    const id = this.query()?.get('question');
    return id && /^q_[0-9A-Za-z]{18}$/.test(id) ? id : null;
  });
  protected readonly page = signal<QuestionPage | undefined>(undefined);
  protected readonly moderation = signal<QuestionPage | undefined>(undefined);
  protected readonly state = signal<'pending' | 'approved'>('pending');
  protected readonly error = signal('');
  protected readonly busy = signal(false);
  protected readonly loadingPublic = signal(false);
  protected readonly showSignIn = signal(false);
  protected readonly pending = signal<Submission | undefined>(undefined);
  protected text = '';
  protected consent = false;

  constructor() {
    effect(() => {
      const user = this.userId();
      this.moderation.set(undefined);
      if (this.signedIn() && user) {
        void this.loadModeration('pending', undefined, true);
      }
    });
    effect(() => {
      if (
        !this.receipt() &&
        this.page()?.consentVersion &&
        this.signedIn() &&
        this.userId() &&
        this.account() === 'ready' &&
        this.showSignIn()
      ) {
        this.showSignIn.set(false);
        void this.submit();
      }
    });
  }

  ngOnInit(): void {
    const saved = this.tab.get(this.draftKey());
    if (saved) {
      try {
        const draft = JSON.parse(saved) as Submission;
        this.pending.set(draft);
        this.text = draft.text;
        this.consent = true;
        this.showSignIn.set(!draft.userId);
      } catch {
        this.tab.remove(this.draftKey());
      }
    }
    void this.loadPublic();
  }

  /**
   * False once the page is left, so a read still in flight cannot write the
   * next page's head. Ionic's router outlet keeps a page alive on forward
   * navigation without destroying it, so its route wrapper calls leave() and
   * enter() too.
   */
  private active = true;
  /** The Ask page whose head is in the document; none while the edge's is. */
  private static owner?: AskPageComponent;

  private applyHead(): void {
    AskPageComponent.owner = this;
    applyAskMeta(this.head, askMeta(this.handle()));
  }

  /**
   * Leaving the page (cached by Ionic, or destroyed): the defaults come back,
   * but only while the head is still this page's. Ionic initialises the next
   * page before the outgoing one's ionViewWillLeave, and destroys a popped
   * page after the next one entered, so the next page may already have set
   * its own head. So the page resets only the head it owns, or, before any
   * Ask page has written one, the edge-rendered head of this handle. A second
   * leave (ngOnDestroy after ionViewWillLeave) owns nothing and does nothing.
   */
  leave(): void {
    this.active = false;
    const owner = AskPageComponent.owner;
    if (
      owner === this ||
      (!owner && this.head.title.getTitle() === askMeta(this.handle()).title)
    ) {
      AskPageComponent.owner = undefined;
      resetAskMeta(this.head);
    }
  }

  /** Coming back to a cached page: its head again, once the page has loaded. */
  enter(): void {
    this.active = true;
    if (this.page()) this.applyHead();
  }

  ngOnDestroy(): void {
    this.leave();
  }

  protected async loadPublic(after?: string): Promise<void> {
    if (this.loadingPublic()) return;
    this.loadingPublic.set(true);
    try {
      const response = await firstValueFrom(
        this.api.getAsAnonymous<QuestionPage>(
          `qnastage/ask/${encodeURIComponent(this.handle())}`,
          after ? new HttpParams().set('after', after) : undefined,
        ),
      );
      this.page.set(this.append(this.page(), response, after));
      this.error.set('');
      // The edge renders this head for crawlers; the same one here keeps
      // in-app navigation consistent. Only a page that exists gets it.
      if (this.active) this.applyHead();
    } catch {
      this.error.set('The Ask page is unavailable. Try again.');
    } finally {
      this.loadingPublic.set(false);
    }
  }

  protected async submit(): Promise<void> {
    const consentVersion = this.page()?.consentVersion;
    if (this.busy() || !this.consent || !this.text.trim() || !consentVersion)
      return;
    const submission = this.pending() ?? {
      requestId: crypto.randomUUID(),
      text: this.text.trim(),
      consentVersion,
    };
    if (submission.consentVersion !== consentVersion) {
      this.cancelSignIn();
      this.error.set(
        'The publication terms changed. Review them before sending.',
      );
      return;
    }
    const userId = this.userId();
    if (this.signedIn() && !userId) return;
    if (submission.userId && submission.userId !== userId) {
      this.tab.remove(this.draftKey());
      this.pending.set(undefined);
      this.text = '';
      this.consent = false;
      this.error.set('The draft belonged to a different account.');
      return;
    }
    const bound = { ...submission, userId };
    this.pending.set(bound);
    this.tab.set(this.draftKey(), JSON.stringify(bound));
    if (!this.signedIn()) {
      this.showSignIn.set(true);
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const { id } = await firstValueFrom(
        this.api.post<{ id: string }>('qnastage/submit_ask_question', {
          handle: this.handle(),
          requestId: submission.requestId,
          text: submission.text,
          consentVersion: submission.consentVersion,
        }),
      );
      if (this.lifecycle.destroyed) return;
      this.tab.remove(this.draftKey());
      this.pending.set(undefined);
      this.text = '';
      this.consent = false;
      await this.router.navigate(['/ask', this.handle()], {
        queryParams: { question: id },
        replaceUrl: true,
      });
    } catch {
      this.error.set(
        'Your question could not be confirmed. Try sending it again.',
      );
    } finally {
      this.busy.set(false);
    }
  }

  protected cancelSignIn(): void {
    this.showSignIn.set(false);
    this.tab.remove(this.draftKey());
    this.pending.set(undefined);
    this.consent = false;
  }

  protected async loadModeration(
    state: 'pending' | 'approved',
    after?: string,
    silent = false,
  ): Promise<void> {
    const user = this.userId();
    if (!user) return;
    try {
      let params = new HttpParams()
        .set('handle', this.handle())
        .set('state', state);
      if (after) params = params.set('after', after);
      const response = await firstValueFrom(
        this.api.get<QuestionPage>('qnastage/ask_moderation', params),
      );
      if (user === this.userId()) {
        this.moderation.set(
          this.append(
            this.state() === state ? this.moderation() : undefined,
            response,
            after,
          ),
        );
        this.state.set(state);
      }
    } catch {
      if (!silent) this.error.set('The moderation queue could not be loaded.');
    }
  }

  protected async moderate(
    questionId: string,
    action: 'approve' | 'reject',
  ): Promise<void> {
    if ((await this.update(questionId, action)) && !this.lifecycle.destroyed) {
      await Promise.all([this.loadModeration(this.state()), this.loadPublic()]);
    }
  }

  protected async withdraw(questionId: string): Promise<void> {
    if (!this.signedIn()) {
      this.showSignIn.set(true);
      return;
    }
    if (
      (await this.update(questionId, 'withdraw')) &&
      !this.lifecycle.destroyed
    ) {
      this.showSignIn.set(false);
      await this.router.navigate(['/ask', this.handle()], { replaceUrl: true });
      await this.loadPublic();
    }
  }

  private async update(
    questionId: string,
    action: 'approve' | 'reject' | 'withdraw',
  ): Promise<boolean> {
    if (this.busy()) return false;
    this.busy.set(true);
    this.error.set('');
    try {
      await firstValueFrom(
        this.api.post('qnastage/update_ask_question', {
          handle: this.handle(),
          questionId,
          action,
        }),
      );
      return true;
    } catch {
      this.error.set('The question could not be updated. Try again.');
      return false;
    } finally {
      this.busy.set(false);
    }
  }

  private append(
    previous: QuestionPage | undefined,
    page: QuestionPage,
    after?: string,
  ): QuestionPage {
    return previous && after
      ? { ...page, questions: [...previous.questions, ...page.questions] }
      : page;
  }
}

@Component({
  selector: 'qnastage-ask-page-route',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AskPageComponent, IonContent],
  template: `
    <ion-content>
      @if (handle(); as selected) {
        @for (handle of [selected]; track handle) {
          <qnastage-ask-page [handle]="handle" />
        }
      }
    </ion-content>
  `,
})
export class AskPageRouteComponent {
  private readonly route = inject(ActivatedRoute);
  private readonly askPage = viewChild(AskPageComponent);

  // Ionic lifecycle: the outlet keeps this page alive under the next one.
  ionViewWillLeave(): void {
    this.askPage()?.leave();
  }

  ionViewWillEnter(): void {
    this.askPage()?.enter();
  }
  protected readonly handle = toSignal(
    this.route.paramMap.pipe(map((params) => params.get('handle'))),
    { initialValue: this.route.snapshot.paramMap.get('handle') },
  );
}
