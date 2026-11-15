// The light footer of the public show page: the wordmark and the links back
// to the askstage.tv landing, as in its partials/footer.html.
import { ChangeDetectionStrategy, Component } from '@angular/core';
import {
  ASKSTAGE_SITE_URL,
  AskstageWordmarkComponent,
} from './askstage-wordmark.component';

/** The landing pages the footer links to, in the landing footer's order. */
export const ASKSTAGE_FOOTER_LINKS: readonly {
  readonly label: string;
  readonly path: string;
}[] = [
  { label: 'How it works', path: '/how-it-works/' },
  { label: 'Pricing', path: '/pricing/' },
  { label: 'For your audience', path: '/for-your-audience/' },
  { label: 'Guides', path: '/guides/' },
  { label: 'Privacy', path: '/privacy/' },
  { label: 'Terms', path: '/terms/' },
];

@Component({
  selector: 'askstage-site-footer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AskstageWordmarkComponent],
  template: `<footer class="footer">
    <askstage-wordmark />
    <ul aria-label="AskStage.tv">
      @for (l of links; track l.path) {
        <li>
          <a [href]="site + l.path">{{ l.label }}</a>
        </li>
      }
    </ul>
    <p>A room full of people. A conversation together.</p>
  </footer>`,
  styles: `
    :host {
      display: block;
      --askstage-wordmark-size: 20px;
    }
    .footer {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 4px 24px;
      margin-top: 24px;
      padding: 16px;
      border-top: 1px solid var(--askstage-line);
    }
    ul {
      display: flex;
      flex-wrap: wrap;
      gap: 0 16px;
      margin: 0;
      padding: 0;
      list-style: none;
    }
    a {
      display: inline-flex;
      align-items: center;
      min-height: 44px;
      color: var(--askstage-muted);
      font: 12px var(--askstage-mono);
      text-decoration: underline;
      text-underline-offset: 4px;
    }
    a:hover {
      color: var(--askstage-accent);
    }
    p {
      flex: 1 0 100%;
      margin: 0;
      color: var(--askstage-muted);
      font: 12px var(--askstage-mono);
    }
    @media (min-width: 760px) {
      ul {
        margin-left: auto;
      }
    }
  `,
})
export class AskstageSiteFooterComponent {
  protected readonly site = ASKSTAGE_SITE_URL;
  protected readonly links = ASKSTAGE_FOOTER_LINKS;
}
