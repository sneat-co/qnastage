export { provideAskstage } from './lib/provide-askstage';
export {
  askstageRoutes,
  hostCodeMatcher,
  showCodeMatcher,
} from './lib/askstage-routing';
export { SHOW_CODE_PATTERN, showCodeFrom } from './lib/audience/question-form';
export {
  ASKSTAGE_AUDIENCE_SOURCE,
  ASKSTAGE_AUDIENCE_VIEWER,
  type AudienceViewer,
  type AudienceSource,
  type MyQuestion,
  type MyQuestionsAnswer,
  type MyQuestionStatus,
  type StampDelivery,
  type SubmitQuestionBody,
  type SubmitQuestionResult,
  type VoteBody,
  type VoteResult,
  type WithdrawBody,
  type WithdrawResult,
} from './lib/audience/audience-source';
export {
  type AskstageErrorCode,
  errorCode,
  errorText,
  isTryAgain,
  tryAgainDelayMs,
} from './lib/api-errors';
export * from './lib/board/board-answers';
export {
  ASKSTAGE_PRESHOW_SOURCE,
  type PreShowFields,
  type PreShowSource,
  type ShowPerson,
  type SubscriptionAnswer,
} from './lib/preshow/preshow-source';
export {
  ASKSTAGE_HOST_SOURCE,
  type HostBoardAnswer,
  type HostSource,
  type QuestionCommandAnswer,
  type QuestionCommandBody,
  type QuestionStatus,
  type DeleteShowAnswer,
  type SetDateBody,
  type ShowCommandAnswer,
  type ShowCommandBody,
  type StaffRole,
  type SubmissionsAnswer,
  type SubmissionsBody,
  type WaitingQuestion,
} from './lib/host/host-source';
