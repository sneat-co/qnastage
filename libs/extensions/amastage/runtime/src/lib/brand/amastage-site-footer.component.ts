// The light footer of the public show page: the wordmark and the links back
// to the amastage.tv landing, as in its partials/footer.html.
import { ChangeDetectionStrategy, Component } from '@angular/core';
import {
  AMASTAGE_SITE_URL,
  AmastageWordmarkComponent,
} from './amastage-wordmark.component';

/** The landing pages the footer links to, in the landing footer's order. */
export const AMASTAGE_FOOTER_LINKS: readonly {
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
  selector: 'amastage-site-footer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AmastageWordmarkComponent],
  template: `<footer class="footer">
    <amastage-wordmark />
    <nav aria-label="AMAStage.tv">
      <ul>
        @for (l of links; track l.path) {
          <li>
            <a [href]="site + l.path">{{ l.label }}</a>
          </li>
        }
        <li><a href="mailto:privacy@amastage.tv">Privacy questions</a></li>
        <li><a href="mailto:support@amastage.tv">Support</a></li>
        <li><a href="mailto:partnership@amastage.tv">Partnerships</a></li>
      </ul>
    </nav>
    <p>A room full of people. A conversation together.</p>
  </footer>`,
  styles: `
    :host {
      display: block;
      /* site.css .footer .wordmark: 22px (23px under 700px); .footer .logo-mark 28px. */
      --amastage-wordmark-size: 22px;
      --amastage-wordmark-size-narrow: 23px;
      --amastage-mark-size: 28px;
    }
    .footer {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 4px 24px;
      margin-top: 24px;
      /* site.css .footer: padding-block 30px (25px under 700px). */
      padding: 30px 16px;
      border-top: 1px solid var(--amastage-line);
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
      color: var(--amastage-muted);
      font: 11px var(--amastage-mono);
      text-decoration: underline;
      text-underline-offset: 4px;
    }
    a:hover {
      color: var(--amastage-accent);
    }
    p {
      flex: 1 0 100%;
      margin: 0;
      color: var(--amastage-muted);
      font: 11px var(--amastage-mono);
    }
    @media (min-width: 760px) {
      nav {
        margin-left: auto;
      }
    }
    @media (max-width: 700px) {
      .footer {
        padding-block: 25px;
      }
    }
  `,
})
export class AmastageSiteFooterComponent {
  protected readonly site = AMASTAGE_SITE_URL;
  protected readonly links = AMASTAGE_FOOTER_LINKS;
}
