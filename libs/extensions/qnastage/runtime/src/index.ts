export {
  paidShowAudienceBrackets,
  paidShowAudienceBracket,
} from './lib/planning/paid-show-audience-brackets';
export { CALLER_BROADCAST_NOTICE } from './lib/call-in/caller-broadcast-notice';
export {
  HOST_BROADCAST_NOTICE,
  HOST_BROADCAST_NOTICE_ID,
} from './lib/host/host-broadcast-notice';
export { QNASTAGE_APP_HOME } from './lib/app-home';
export { QNASTAGE_SINGLE_SHOW_TEST_CHECKOUT_ENABLED } from './lib/planning/single-show-checkout-api';
export { SingleShowCheckoutReturnComponent } from './lib/planning/single-show-checkout-return.component';
export {
  WITHDRAWAL_CONSENT_VERSION,
  WithdrawalConsentComponent,
  withdrawalConsentBody,
  withdrawalConsentText,
  type WithdrawalConsentBody,
} from './lib/planning/withdrawal-consent';
export {
  QNASTAGE_CALL_IN_CONSENT,
  type CallInConsent,
} from './lib/call-in/call-in-source';
export { provideQnastage } from './lib/provide-qnastage';
export {
  qnastageRoutes,
  askShowMatcher,
  prefixedCodeMatcher,
  studioNewShowMatcher,
  studioPageMatcher,
  studioShowMatcher,
} from './lib/qnastage-routing';
export {
  ASK_SEGMENT_PATTERN,
  DYNAMIC_SHOW_TARGETS,
  MAX_SHOW_SLUG_BYTES,
  MIN_SHOW_SLUG_BYTES,
  RESERVED_SHOW_SLUGS,
  defaultShowSlug,
  normalizeShowSlug,
  publicAskPagePath,
  publicQuestionPath,
  publicShowDisplay,
  publicShowLivePath,
  publicShowNextPath,
  publicShowPath,
  publicShowUrl,
  studioEditShowPath,
  studioNewShowPath,
  studioPagePath,
  studioShowPath,
  suggestAskHandle,
  validateShowSlug,
} from './lib/show-urls';
export {
  channelLinkGuard,
  channelLinkMatcher,
  channelProfileMatcher,
  ChannelLookup,
  QUESTION_ID_PATTERN,
  questionPageMatcher,
} from './lib/public/public-routing';
export {
  QNASTAGE_PUBLIC_PAGE_API,
  type AskShowResolution,
  type AskShowStatus,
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
  QNASTAGE_AUDIENCE_SOURCE,
  QNASTAGE_AUDIENCE_VIEWER,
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
  type QnastageErrorCode,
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
  QNASTAGE_HOST_SOURCE,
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
  qnastagePlanningRoutes,
  editShowMatcher,
  plannedShowMatch,
  plannedShowMatcher,
  plannerGuard,
  studioPlannedShowMatcher,
  PlanLookup,
} from './lib/planning/planning-routes';
export {
  QNASTAGE_PLANNING_API,
  type AskPageInfo,
  channelExternalUrl,
  COUNTERS_OF,
  type CreateShowBody,
  DEFAULT_CALLER_SECONDS,
  DEFAULT_VISIBILITY,
  type EditShowBody,
  MAX_ASK_HANDLE_BYTES,
  MAX_PAGE_CHANNELS,
  MIN_ASK_HANDLE_BYTES,
  NOT_STARTED_LIMIT,
  normalizeAskHandle,
  PAGE_CHANNEL_PLATFORMS,
  type PageChannel,
  type PageChannelPlatform,
  type PageChannelPlatformMeta,
  parsePageChannelInput,
  type PlannedShow,
  type PlanningApi,
  platformMeta,
  type ShowLevelKind,
  type ShowAnswer,
  type ShowDateBody,
  type ShowRefBody,
  type ShowVisibilityBody,
  type ShowState as PlannedShowState,
  type SpaceAskPageAnswer,
  type SpaceAskPageState,
  type StudioAskPageState,
  type SpaceChannelsAnswer,
  validateAskHandle,
} from './lib/planning/planning-api';
export { QNASTAGE_TIME_ZONE } from './lib/planning/plan-dates';
export { newPlanRequestID } from './lib/planning/plan-form';
export {
  QNASTAGE_REFERRAL_CONFIG,
  captureQnastageReferral,
  type QnastageReferralConfig,
  type ReferralDeviceStore,
  type ReferralObservation,
} from './lib/planning/referral-client';
export {
  QNASTAGE_PLANNING_DIALOGS,
  type ConfirmOptions,
  type PlanningDialogs,
} from './lib/planning/planning-dialogs';
export {
  QNASTAGE_PLANNER,
  type Planner,
  type PlanningSpace,
} from './lib/planning/planner';
export {
  QNASTAGE_DEVICE_STORE,
  QNASTAGE_SPACE_CREATOR,
  type CreateSpaceBody,
  QNASTAGE_TAB_STORE,
  LAST_PLANNING_SPACE_KEY,
  OrganiserSpace,
  OrganiserSpaceError,
  type SpaceCreator,
} from './lib/planning/organiser-space';
export { QNASTAGE_SUPPORT_EMAIL } from './lib/report/report-link';
export {
  SneatRoomAdmissionSource,
  type RoomAdmissionRequest,
  type RoomAdmissionResponse,
} from './lib/room/room-admission-source';

export { QNASTAGE_PUBLIC_CLIP_PLAYBACK } from './lib/board/approved-clip.component';
export {
  QNASTAGE_PARTICIPANT_CLIPS,
  type ParticipantClipConfig,
} from './lib/audience/participant-clip-api';

export { QNASTAGE_TEST_QUESTION_BOOSTS } from './lib/audience/question-boost.component';

export {
  playableStreams,
  pickStream,
  youtubeVideoIDFrom,
  twitchChannelFrom,
} from './lib/audience/stream-player';
export { StreamPlayerComponent } from './lib/audience/stream-player.component';
export { ShareLinkComponent } from './lib/brand/share-link.component';
export {
  QnastageDiscountLinks,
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
