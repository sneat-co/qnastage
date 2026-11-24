// Dev-only prototype (/dev/show-design): deep imports of library internals the
// public index does not export. The mock spec allows deep imports; nothing in
// production imports this file, and the whole folder is removable.
/* eslint-disable @nx/enforce-module-boundaries */
export { AudiencePageComponent } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/audience/audience-page.component';
export { HostDashboardPageComponent } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/host/host-dashboard-page.component';
export { VideoStartPanelComponent } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/host/video-start-panel.component';
export {
  GoLiveRefused,
  VideoStartSource,
  type VideoStartPicture,
  type VideoStartTarget,
} from '../../../../../../libs/extensions/qnastage/runtime/src/lib/host/video-start-source';
export {
  PRESETS,
  type BackgroundOption,
  type StreamChannel,
  type StreamChannelsAnswer,
} from '../../../../../../libs/extensions/qnastage/runtime/src/lib/host/video-picture';
export { QNASTAGE_HOST_BROADCAST_SOURCE } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/host/host-broadcast-source';
export { ViewerRolesSource } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/host/viewer-roles-source';
export { ViewerRoleSource } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/room/viewer-role-source';
export { SneatRoomAdmissionSource } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/room/room-admission-source';
export { QNASTAGE_CALL_IN_SOURCE } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/call-in/call-in-source';
export { QNASTAGE_CALL_IN_PROMPT_SOURCE } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/call-in/call-in-prompt-source';
export { QNASTAGE_CALL_IN_TURN_SOURCE } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/call-in/call-in-turn-source';
export { QNASTAGE_BROADCAST_CONSENT_SOURCE } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/call-in/broadcast-consent-source';
export { ParticipantClipApi } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/audience/participant-clip-api';
export { QnastageWordmarkComponent } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/brand/qnastage-wordmark.component';
export type { PlannedShow } from '../../../../../../libs/extensions/qnastage/runtime/src/lib/planning/planning-api';
