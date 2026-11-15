// Local preview of the planning screens (localhost with ?demo-plan only): a
// signed-in planner with two invented Spaces and an in-memory planning API
// that answers like the slice 5 goldens. Loaded with a dynamic import
// (demo-planning-gate.ts), so a deployed page never downloads it.

import type { Provider } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ASKSTAGE_PLANNER,
  ASKSTAGE_PLANNING_API,
  type CreateShowBody,
  type EditShowBody,
  type PlannedShow,
  type PlanningApi,
  type ShowRefBody,
} from '@sneat/extension-askstage';
import { of } from 'rxjs';

const notFound = () =>
  new HttpErrorResponse({
    status: 404,
    error: {
      error: { code: 'show_not_found', message: 'No show has this code.' },
    },
  });

const CODE_ALPHABET = '23456789bcdfghjkmnpqrstvwxz';

export class DemoPlanningApi implements PlanningApi {
  private n = 0;
  readonly shows: PlannedShow[] = [
    {
      id: 'sh_demo0000000000000001',
      spaceID: 'demo-studio',
      state: 'planning',
      code: 'rc8zf4',
      title: 'AMA: home studios',
      description:
        'We talk about home studios: rooms, microphones and light.\nBring your questions.',
      createdBy: 'demo-planner',
      createdAt: '2026-11-15T10:00:00Z',
    },
    {
      id: 'sh_demo0000000000000002',
      spaceID: 'demo-studio',
      state: 'planning',
      code: 'k7f2xm',
      title: 'Mixing vocals, live',
      description: '',
      createdBy: 'demo-planner',
      createdAt: '2026-11-14T10:00:00Z',
    },
  ];

  async createShow(body: CreateShowBody): Promise<PlannedShow> {
    const id = `sh_demo${body.requestID.slice(0, 15)}`;
    const found = this.shows.find((s) => s.id === id);
    if (found) return found;
    this.n++;
    const code = Array.from(
      { length: 6 },
      (_, i) => CODE_ALPHABET[(this.n * 7 + i * 5) % CODE_ALPHABET.length],
    ).join('');
    const show: PlannedShow = {
      id,
      spaceID: body.spaceID,
      state: 'planning',
      code,
      title: body.title,
      description: body.description ?? '',
      createdBy: 'demo-planner',
      createdAt: new Date().toISOString(),
    };
    this.shows.unshift(show);
    return show;
  }

  async editShow(body: EditShowBody): Promise<PlannedShow> {
    const i = this.shows.findIndex((s) => s.id === body.showID);
    if (i < 0) throw notFound();
    this.shows[i] = {
      ...this.shows[i],
      ...(body.title !== undefined ? { title: body.title } : {}),
      ...(body.description !== undefined
        ? { description: body.description }
        : {}),
    };
    return this.shows[i];
  }

  async deleteShow(body: ShowRefBody): Promise<void> {
    const i = this.shows.findIndex((s) => s.id === body.showID);
    if (i >= 0) this.shows.splice(i, 1);
  }

  async planningShows(spaceID: string): Promise<readonly PlannedShow[]> {
    return this.shows.filter((s) => s.spaceID === spaceID);
  }

  async showByCode(code: string): Promise<PlannedShow> {
    const show = this.shows.find((s) => s.code === code);
    if (!show) throw notFound();
    return show;
  }
}

export function provideDemoPlanning(): Provider[] {
  return [
    { provide: ASKSTAGE_PLANNING_API, useValue: new DemoPlanningApi() },
    {
      provide: ASKSTAGE_PLANNER,
      useValue: {
        signedIn: of(true),
        spaces: of([
          { id: 'demo-studio', title: 'Demo studio' },
          { id: 'demo-club', title: 'Demo podcast club' },
        ]),
      },
    },
  ];
}
