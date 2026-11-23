// Small helpers shared by the proposal frames.
import { DestroyRef, inject, signal } from '@angular/core';
import { IonBadge } from '@ionic/angular/ion-badge';
import { IonButton } from '@ionic/angular/ion-button';
import { IonCard } from '@ionic/angular/ion-card';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonItem } from '@ionic/angular/ion-item';
import { IonItemDivider } from '@ionic/angular/ion-item-divider';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import {
  ScopeTagComponent,
  SharedStylesComponent,
  SimTagComponent,
} from '../shared';

export const FRAME_IMPORTS = [
  IonContent,
  IonHeader,
  IonToolbar,
  IonCard,
  IonItemDivider,
  IonLabel,
  IonList,
  IonItem,
  IonBadge,
  IonButton,
  IonNote,
  ScopeTagComponent,
  SimTagComponent,
  SharedStylesComponent,
] as const;

/** A ticking clock (1 s), stopped with the component. */
export function ticking() {
  const now = signal(Date.now());
  const timer = setInterval(() => now.set(Date.now()), 1000);
  inject(DestroyRef).onDestroy(() => clearInterval(timer));
  return now;
}

export function countdown(ms: number): string {
  if (ms <= 0) return 'Starting now';
  const s = Math.floor(ms / 1000);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  return `${h}h ${String(m).padStart(2, '0')}m ${String(sec).padStart(2, '0')}s`;
}

export function clock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const m = Math.floor(s / 60);
  return `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;
}

/** Fixed when the frame loads: the show starts 2 h from then, or started 24 min before. */
export const LOADED_AT = Date.now();
export const STARTS_AT = LOADED_AT + 2 * 3600_000 + 14 * 60_000;
export const LIVE_SINCE = LOADED_AT - 24 * 60_000;
