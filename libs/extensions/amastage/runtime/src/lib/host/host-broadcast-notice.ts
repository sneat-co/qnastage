import type { HostBroadcastWording } from './host-broadcast-source';

// The identifier must equal the sneat-go host option CallInWording. The host
// sends it back unchanged when giving broadcast consent, and the server
// refuses any other value. A change to the text below requires a fresh
// identifier and matching server configuration.
export const HOST_BROADCAST_NOTICE_ID = 'amastage-host-broadcast-v1';

export const HOST_BROADCAST_NOTICE: HostBroadcastWording = Object.freeze({
  wording: HOST_BROADCAST_NOTICE_ID,
  text: 'I agree that my camera and microphone go out on the live stream while I am on stage. Viewers on the show’s public channels can see my video and hear my voice, and the streaming platforms can keep a permanent recording for public replay. I can withdraw consent for future broadcast, but AMAStage cannot remove what has already aired.',
});
