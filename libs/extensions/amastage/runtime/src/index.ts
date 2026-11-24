export {
  paidShowAudienceBrackets,
  paidShowAudienceBracket,
} from './lib/planning/paid-show-audience-brackets';
export { CALLER_BROADCAST_NOTICE } from './lib/call-in/caller-broadcast-notice';
export {
  HOST_BROADCAST_NOTICE,
  HOST_BROADCAST_NOTICE_ID,
} from './lib/host/host-broadcast-notice';
export { AMASTAGE_APP_HOME } from './lib/app-home';
export { AMASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from './lib/planning/single-show-checkout-api';
export { SingleShowCheckoutReturnComponent } from './lib/planning/single-show-checkout-return.component';
export {
  WITHDRAWAL_CONSENT_VERSION,
  WithdrawalConsentComponent,
  withdrawalConsentBody,
  withdrawalConsentText,
  type WithdrawalConsentBody,
} from './lib/planning/withdrawal-consent';
export {
  AMASTAGE_CALL_IN_CONSENT,
  type CallInConsent,
} from './lib/call-in/call-in-source';
export { provideAmastage } from './lib/provide-amastage';
export {
  amastageRoutes,
  prefixedCodeMatcher,
  showCodeMatcher,
  studioShowMatcher,
} from './lib/amastage-routing';
export {
  channelLinkGuard,
  channelLinkMatcher,
  channelProfileMatcher,
  ChannelLookup,
  QUESTION_ID_PATTERN,
  questionPageMatcher,
} from './lib/public/public-routing';
export {
  AMASTAGE_PUBLIC_PAGE_API,
  type ChannelAnswer,
  type PublicPageApi,
  type PublicQuestion,
  type PublicQuestionAnswer,
  type PublicShow,
  type PublicShowAnswer,
  type QuestionClip,
  type ShowVisibility,
} from './lib/public/public-page-api';
export { ShowCodeEntryComponent } from './lib/audience/show-code-entry.component';
export { SHOW_CODE_PATTERN, showCodeFrom } from './lib/audience/question-form';
export {
  AMASTAGE_AUDIENCE_SOURCE,
  AMASTAGE_AUDIENCE_VIEWER,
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
  type AmastageErrorCode,
  errorCode,
  errorText,
  isTryAgain,
  tryAgainDelayMs,
} from './lib/api-errors';
export * from './lib/board/board-answers';
export {
  type PreShowFields,
  type ShowPerson,
} from './lib/preshow/preshow-source';
export {
  AMASTAGE_HOST_SOURCE,
  type HostBoardAnswer,
  type HostSource,
  type QuestionCommandAnswer,
  type QuestionCommandBody,
  type QuestionStatus,
  type ShowCommandAnswer,
  type ShowCommandBody,
  type StaffRole,
  type SubmissionsAnswer,
  type SubmissionsBody,
  type WaitingQuestion,
} from './lib/host/host-source';
export {
  amastagePlanningRoutes,
  editShowMatcher,
  plannedShowMatch,
  plannedShowMatcher,
  plannerGuard,
  studioPlannedShowMatcher,
  PlanLookup,
} from './lib/planning/planning-routes';
export {
  AMASTAGE_PLANNING_API,
  COUNTERS_OF,
  type CreateShowBody,
  DEFAULT_CALLER_SECONDS,
  DEFAULT_VISIBILITY,
  type EditShowBody,
  NOT_STARTED_LIMIT,
  type PlannedShow,
  type PlanningApi,
  type ShowLevelKind,
  type ShowAnswer,
  type ShowDateBody,
  type ShowRefBody,
  type ShowVisibilityBody,
  type ShowState as PlannedShowState,
} from './lib/planning/planning-api';
export { AMASTAGE_TIME_ZONE } from './lib/planning/plan-dates';
export { newPlanRequestID } from './lib/planning/plan-form';
export {
  AMASTAGE_REFERRAL_CONFIG,
  captureAmastageReferral,
  type AmastageReferralConfig,
  type ReferralDeviceStore,
  type ReferralObservation,
} from './lib/planning/referral-client';
export {
  AMASTAGE_PLANNING_DIALOGS,
  type ConfirmOptions,
  type PlanningDialogs,
} from './lib/planning/planning-dialogs';
export {
  AMASTAGE_PLANNER,
  type Planner,
  type PlanningSpace,
} from './lib/planning/planner';
export {
  AMASTAGE_DEVICE_STORE,
  AMASTAGE_SPACE_CREATOR,
  type CreateSpaceBody,
  AMASTAGE_TAB_STORE,
  LAST_PLANNING_SPACE_KEY,
  OrganiserSpace,
  OrganiserSpaceError,
  type SpaceCreator,
} from './lib/planning/organiser-space';
export { AMASTAGE_SUPPORT_EMAIL } from './lib/report/report-link';
export {
  SneatRoomAdmissionSource,
  type RoomAdmissionRequest,
  type RoomAdmissionResponse,
} from './lib/room/room-admission-source';

export { AMASTAGE_PUBLIC_CLIP_PLAYBACK } from './lib/board/approved-clip.component';
export {
  AMASTAGE_PARTICIPANT_CLIPS,
  type ParticipantClipConfig,
} from './lib/audience/participant-clip-api';

export { AMASTAGE_TEST_QUESTION_BOOSTS } from './lib/audience/question-boost.component';

export {
  playableStreams,
  pickStream,
  youtubeVideoIDFrom,
  twitchChannelFrom,
} from './lib/audience/stream-player';
export { StreamPlayerComponent } from './lib/audience/stream-player.component';
export { ShareLinkComponent } from './lib/brand/share-link.component';
export {
  AmastageDiscountLinks,
  appliedDiscount,
  paidCentsOf,
  DISCOUNT_LINKS_KEY,
  discountReasonText,
  isDiscountCodeID,
  isVoucherID,
  LINK_CHANNEL_TEXT,
  type FirstDiscount,
} from './lib/planning/discount-links';
export { CopyLinkComponent } from './lib/planning/copy-link.component';
