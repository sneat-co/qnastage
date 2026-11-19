// A decorative QR-like pattern, NOT a scannable code (no QR library).
import { ChangeDetectionStrategy, Component, input } from '@angular/core';

function pattern(): { x: number; y: number }[] {
  const cells: { x: number; y: number }[] = [];
  const finder = (x: number, y: number) =>
    (x < 7 && y < 7) || (x > 13 && y < 7) || (x < 7 && y > 13);
  for (let y = 0; y < 21; y++)
    for (let x = 0; x < 21; x++) {
      if (finder(x, y)) continue;
      if ((x * 7 + y * 13 + x * y) % 3 === 0) cells.push({ x, y });
    }
  return cells;
}

const CELLS = pattern();

@Component({
  selector: 'askstage-sd-qr',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <figure style="margin: 0; text-align: center">
      <svg
        viewBox="0 0 21 21"
        [attr.width]="size()"
        [attr.height]="size()"
        role="img"
        aria-label="QR placeholder (not a real code)"
      >
        <rect width="21" height="21" fill="#fff" />
        @for (f of finders; track $index) {
          <rect
            [attr.x]="f[0]"
            [attr.y]="f[1]"
            width="7"
            height="7"
            fill="#2e1845"
          />
          <rect
            [attr.x]="f[0] + 1"
            [attr.y]="f[1] + 1"
            width="5"
            height="5"
            fill="#fff"
          />
          <rect
            [attr.x]="f[0] + 2"
            [attr.y]="f[1] + 2"
            width="3"
            height="3"
            fill="#2e1845"
          />
        }
        @for (c of cells; track $index) {
          <rect
            [attr.x]="c.x"
            [attr.y]="c.y"
            width="1"
            height="1"
            fill="#2e1845"
          />
        }
      </svg>
      <figcaption class="sd-small sd-muted">QR placeholder</figcaption>
    </figure>
  `,
})
export class QrPlaceholderComponent {
  readonly size = input(112);
  protected readonly finders = [
    [0, 0],
    [14, 0],
    [0, 14],
  ];
  protected readonly cells = CELLS;
}
