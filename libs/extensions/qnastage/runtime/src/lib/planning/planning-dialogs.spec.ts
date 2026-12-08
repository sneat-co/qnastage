import { TestBed } from '@angular/core/testing';
import { AlertController } from '@ionic/angular/alert-controller';
import { ToastController } from '@ionic/angular/toast-controller';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CANCEL_CONFIRM } from './planning-actions';
import { IonicPlanningDialogs, showLink } from './planning-dialogs';

interface Button {
  text: string;
  role?: string;
  handler?: () => void;
}

function setup(role: string | undefined) {
  const alerts: { header: string; message: string; buttons: Button[] }[] = [];
  const toasts: { message: string; buttons: Button[] }[] = [];
  const presented: string[] = [];
  TestBed.configureTestingModule({
    providers: [
      {
        provide: AlertController,
        useValue: {
          create: async (o: (typeof alerts)[number]) => {
            alerts.push(o);
            return {
              present: async () => presented.push('alert'),
              onDidDismiss: async () => ({ role }),
            };
          },
        },
      },
      {
        provide: ToastController,
        useValue: {
          create: async (o: (typeof toasts)[number]) => {
            toasts.push(o);
            return { present: async () => presented.push('toast') };
          },
        },
      },
    ],
  });
  return {
    dialogs: TestBed.inject(IonicPlanningDialogs),
    alerts,
    toasts,
    presented,
  };
}

afterEach(() => TestBed.resetTestingModule());

describe('IonicPlanningDialogs', () => {
  it('confirms as an ion-alert: true only for the destructive button', async () => {
    const yes = setup('destructive');
    expect(await yes.dialogs.confirm(CANCEL_CONFIRM)).toBe(true);
    expect(yes.alerts[0]).toEqual({
      header: 'Cancel this show?',
      message:
        'The show page will say Cancelled. Questions will no longer be shown. This cannot be undone.',
      buttons: [
        { text: 'Keep the show', role: 'cancel' },
        { text: 'Cancel show', role: 'destructive' },
      ],
    });
    expect(yes.presented).toEqual(['alert']);
    TestBed.resetTestingModule();
    for (const role of ['cancel', 'backdrop', undefined]) {
      const no = setup(role);
      expect(await no.dialogs.confirm(CANCEL_CONFIRM)).toBe(false);
      TestBed.resetTestingModule();
    }
  });

  it('shows the share link in a toast whose Copy button copies it', async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    const { dialogs, toasts, presented } = setup(undefined);
    await dialogs.shareLink('alex/2026-12-20');
    expect(toasts[0].message).toBe(
      'Your plan is ready: askstage.tv/ask/alex/2026-12-20',
    );
    expect(presented).toEqual(['toast']);
    const copy = toasts[0].buttons.find((b) => b.text === 'Copy');
    copy?.handler?.();
    expect(writeText).toHaveBeenCalledWith(
      'https://askstage.tv/ask/alex/2026-12-20',
    );
    expect(showLink('alex/2026-12-20')).toBe(
      'https://askstage.tv/ask/alex/2026-12-20',
    );
  });
});
