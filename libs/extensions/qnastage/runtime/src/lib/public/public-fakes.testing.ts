// Fixtures for the public page specs: answers shaped like the A10/A11 contract.
import { vi } from 'vitest';
import type {
  ChannelAnswer,
  PublicPageApi,
  PublicQuestionAnswer,
} from './public-page-api';

export const QID = 'q_AbCdEf0123456789xY';

export const QUESTION_ANSWER: PublicQuestionAnswer = {
  show: {
    code: 'k7f2xm',
    slug: '2026-11-17',
    askHandle: 'alex',
    title: 'Cooking on a budget',
    state: 'ended',
    visibility: 'public',
  },
  question: {
    id: QID,
    text: 'How do you plan a week of dinners for under €40?',
    number: 3,
    presentedAt: '2026-11-17T18:12:04Z',
    slug: 'how-do-you-plan-a-week-of-dinners',
    path: `/ask/alex/2026-11-17/q/${QID}/how-do-you-plan-a-week-of-dinners`,
    clip: { platform: 'youtube', videoID: 'dQw4w9WgXcQ', start: 724, end: 931 },
  },
};

export const CHANNEL: ChannelAnswer = {
  platform: 'youtube',
  channelID: 'UC123',
  handle: '@TheCreator',
  title: 'The Creator',
};

export function fakeApi(over: Partial<PublicPageApi> = {}) {
  return {
    channel: vi.fn(async () => CHANNEL),
    show: vi.fn(async () => ({ show: QUESTION_ANSWER.show })),
    question: vi.fn(async () => QUESTION_ANSWER),
    askShow: vi.fn(async (handle: string, target: string) => ({
      handle,
      target,
      status: 'found' as const,
      show: { ...QUESTION_ANSWER.show, askHandle: handle, slug: target },
    })),
    askQuestion: vi.fn(async () => QUESTION_ANSWER),
    ...over,
  };
}
