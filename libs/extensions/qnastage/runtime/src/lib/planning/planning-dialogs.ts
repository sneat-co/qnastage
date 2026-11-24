// The planning screens' dialogs: a confirm as an ion-alert (it opens over the
// button that asked, with Ionic's own enter and leave transitions, which
// follow prefers-reduced-motion), and the share-link toast after Create.

import { inject, Injectable, InjectionToken } from '@angular/core';
import { AlertController } from '@ionic/angular/alert-controller';
import { ToastController } from '@ionic/angular/toast-controller';

export interface ConfirmOptions {
  readonly header: string;
  readonly message: string;
  /** The destructive button. */
  readonly confirmText: string;
  /** The button that changes nothing. */
  readonly keepText: string;
}

export interface PlanningDialogs {
  /** True only when the confirm button was pressed. */
  confirm(o: ConfirmOptions): Promise<boolean>;
  /** "Your plan is ready" with its link and a Copy button. */
  shareLink(code: string): Promise<void>;
}

/** The show's public address, as the organiser shares it. */
export function showLink(code: string): string {
  return `https://qnastage.tv/show/${code}`;
}

@Injectable({ providedIn: 'root' })
export class IonicPlanningDialogs implements PlanningDialogs {
  private readonly alerts = inject(AlertController);
  private readonly toasts = inject(ToastController);

  async confirm(o: ConfirmOptions): Promise<boolean> {
    const alert = await this.alerts.create({
      header: o.header,
      message: o.message,
      buttons: [
        { text: o.keepText, role: 'cancel' },
        { text: o.confirmText, role: 'destructive' },
      ],
    });
    await alert.present();
    const { role } = await alert.onDidDismiss();
    return role === 'destructive';
  }

  async shareLink(code: string): Promise<void> {
    const link = showLink(code);
    const toast = await this.toasts.create({
      message: `Your plan is ready: qnastage.tv/show/${code}`,
      duration: 8000,
      position: 'bottom',
      buttons: [
        {
          text: 'Copy',
          handler: () => {
            navigator.clipboard?.writeText(link).catch(console.error);
          },
        },
      ],
    });
    await toast.present();
  }
}

export const QNASTAGE_PLANNING_DIALOGS = new InjectionToken<PlanningDialogs>(
  'QNASTAGE_PLANNING_DIALOGS',
  { providedIn: 'root', factory: () => inject(IonicPlanningDialogs) },
);
