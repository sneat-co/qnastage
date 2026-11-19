---
format: https://specscore.md/idea-specification
status: Specifying
---

# Idea: AskStage partner channel destinations

**Status:** Specifying
**Date:** 2026-11-19
**Owner:** alex
**Promotes To:** askstage-partner-destinations
**Supersedes:** —
**Related Ideas:** extends:askstage-guest-experts-and-audience-topics

## Problem Statement

How might a creator run one AskStage show live on a partner's channel as well as their own, without the partner ever handing over a stream key?

## Context

Cross-repository relations (backstage Ideas): Extends [askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md). The root product Idea stays in backstage with the other Sneat product Ideas.

### Owner's words (19 November 2026)

- On the guest-growth guide: "Idea - bring your AskStage show to others channel".
- On the follow-up proposal "a partner could connect their own channel to your show, so they never hand over a stream key": "Yes, that would be great. Record idea and specify and create plan".
- For the public site the owner said to assume direct streaming to both YouTube and Twitch, and OBS, work at launch.

### What exists today

- **Multi-destination streaming is MVP scope.** Product spec R8.8 (MVP part a): "multiple destinations using stream URLs/keys (e.g. YouTube, Twitch, Facebook). No OAuth platform integration required." Failed destinations retry without disrupting the primary stream. Meetingus owns the streaming port (DECISIONS B083).
- **The current go-live takes one target.** In `sneat-co/askstage` at `03f1039`, `api4askstage.VideoStartBody` carries one ingest URL and stream key "never stored or logged". `facade4askstage.StreamTarget` redacts itself from `fmt` and `slog`, and the show record keeps only `stream.destinations[].label` and `health` (`dbo4askstage.ShowStream`). Errors are fixed codes because a provider message "may echo the stream key".
- **Guests join by a revocable link** (R7.1a, Invitus) and check their camera and microphone backstage (R6.7). Host, cohost and moderator authority comes from Space roles (R6.1a).
- **The public guide already describes the workaround.** `askstage.tv/guides/grow-as-ama-guest/`, section "Bring your show to another channel", tells the partner to share their stream key only with the host and to create a new one after the show.

### The gap

Today a second channel can only be added by someone who holds its stream key. For a partner's channel, that means the partner gives the host a credential that lets anyone stream anything to their channel until it is reset. Careful partners refuse. Careless ones forget to reset it.

## Recommended Direction

The partner adds their own channel to the host's show, from their own signed-in browser. The host never sees, receives or stores the key.

1. **The host invites a partner.** On a show, the host marks one guest (or invites one by link) as a *channel partner*. That grants a single permission: add a destination for this show.
2. **The partner connects their channel.** Backstage, the partner chooses *Stream to my channel*, names the channel (platform and channel link, used for the label and the audience check), and pastes their own ingest URL and key. The key stays in the partner's browser memory only.
3. **Their browser sends it at go-live.** When the show goes live, or later if the partner joins late, the partner's client sends the target directly to AskStage. AskStage forwards it to the provider exactly as the host's own target is handled today: never stored, never logged, never returned. The show record keeps only a label ("Twitch · partner name") and health.
4. **Either side can stop it.** The partner can stop their channel's output at any time, and so can the host, because it is the host's show. Neither stop affects the host's channel or other destinations.
5. **Later, no key at all.** A second phase lets the partner sign in to YouTube or Twitch and connect the channel, so AskStage creates the broadcast and fetches the ingest details server-side. That needs stored platform tokens and a storage review, so it is not in the first slice.

## Alternatives Considered

- **Keep sharing keys (status quo).** Free to build, but it asks partners to hand over a standing credential. The guide's advice to reset the key after the show is the mitigation, and it relies on people remembering.
- **The partner stores the key in AskStage ahead of the show.** Better scheduling (the partner need not be online at go-live), but it breaks the current rule that targets are never stored, and it needs a secret-storage design and the owner's approval of a new stored path. Deferred.
- **OAuth connection to YouTube and Twitch first.** No key handling at all and the best experience, but it needs platform API apps, consent screens and verification, plus token storage. Phase 2.
- **The partner restreams the host's YouTube stream with their own tool.** Possible today, but it adds latency, needs software on the partner's side, and the partner's audience cannot use the question page any differently. It is not a product feature.

## MVP Scope

Proposed, not decided: the first slice is the in-browser key flow (steps 1 to 4), one partner destination per show, for YouTube and Twitch, gated behind the multi-destination streaming of R8.8a. It is not a launch requirement unless the owner says so. The public guide keeps its key-sharing advice until this ships.

## Not Doing (and Why)

- **No stored keys and no stored platform tokens** in the first slice: both need a storage design and the owner's approval of the layout.
- **No revenue sharing between host and partner:** payments stay with the show's payer, and boosts with the host (money belongs to Paymentus).
- **No new roles database:** the channel-partner permission is a per-show grant on top of Space roles (R6.1).
- **No change to referral attribution** (L28 to L32).

## Key Assumptions to Validate

| Tier | Assumption | How to validate |
|---|---|---|
| Must-be-true | The video provider can add and remove one RTMP output while the others keep running | Provider test before Task 2 of the plan (not confirmed) |
| Must-be-true | Partners prefer not to share a stream key and will use the flow when offered | Ask the first pilot hosts who run a joint show; count partner flows started and finished |
| Should-be-true | An extra output does not cost much more than the first one | Provider pricing check: whether streaming is billed once per show or once per output (not confirmed) |
| Might-be-true | Joint shows bring the host new viewers or creators | Compare new followers and AskStage sign-ups after joint shows with solo shows |

## Graveyard Stress Test

Checked against [docs/graveyard/README.md](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/README.md) on 2026-11-19. This is a feature inside AskStage, not a new product.

1. **Default behaviour.** Partners share a stream key by message, restream with their own tools, or simply don't run joint shows. (Team observation of common practice; not measured.)
2. **Immediate advantage.** The partner keeps their key private and can stop their channel's output themselves during the show. The host gets a second audience without asking for a credential. (Hypothesis.)
3. **Participation burden.** The partner signs in, opens their platform's stream settings and pastes a key into their own browser, about what sharing it would take. The host grants one permission.
4. **Graveyard comparison.** "A new product must beat the user's current behaviour": here the current behaviour is sending a secret by chat, which the new flow beats on safety while costing about the same effort. "The participant doing the work needs immediate value": the partner doing the work is the one whose key is protected.
5. **Disproof.** Before building, offer the joint-show format to pilot hosts with the key-sharing workaround. If partners share keys without hesitation and nobody asks for a safer way, the advantage is too weak to build now.
6. **Evidence threshold.** Build if pilot hosts run joint shows and at least some partners decline or delay because of the key. Park if joint shows are rare or partners don't mind sharing. (Team proposal; the owner has asked for the spec and plan now.)

## SpecScore Integration

- **New Feature:** [askstage-partner-destinations](../features/askstage-partner-destinations/README.md).
- **Plan:** [askstage-partner-destinations](../plans/askstage-partner-destinations.md).
- **Existing work affected:** multi-destination streaming (R8.8, Meetingus); show roles (R6.1); guest invitations (R7.1, Invitus); the show record's `stream.destinations` (storage sheets); the public guide's "Bring your show to another channel" section.
- **Dependencies:** [askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md), [askstage-guest-experts-and-audience-topics](askstage-guest-experts-and-audience-topics.md), [ASKSTAGE_PRODUCT_SPEC.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_PRODUCT_SPEC.md) R6.1, R7.1, R8.8.

## Open Questions

Carried into the feature's Open Questions, where each has a recommended default.

---
*This document follows the https://specscore.md/idea-specification*
