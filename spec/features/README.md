---
format: https://specscore.md/features-index-specification
---

# AskStage.tv Features

Feature specifications for AskStage.tv. Each feature's specification lives here;
the product docs below stay in `sneat-co/backstage` and are linked, not copied.

## Index

| Feature | Status | Description |
|---------|--------|-------------|
| [Show length limit for paid video shows](show-length-limit/README.md) | Draft | Paid video shows include 600 to 3,600 in-room person-minutes per show according to audience bracket (decision L31). The separate elapsed-time rules specify two hours of live time at every price level, optional paid extensions up to four hours, host warnings and a two-minute wrap-up. They also specify provider and planning limits for unattended shows. The cost examples below use the original €9 floor and their stated assumptions. |
| [Streaming to Twitch](twitch-streaming/README.md) | Draft | A host can stream an AskStage video show to Twitch by choosing the Twitch preset and pasting their Twitch stream key. Twitch can be the only destination or one of two, for example Twitch plus YouTube. A Twitch creator can buy a paid show at the audience level read from their public follower total. Twitch stays a plain RTMP destination (decision B083): AskStage stores no Twitch credential and needs no OAuth. |
| [AskStage show payments and refunds](askstage-show-payments/README.md) | Implementing | What a show purchase includes, when it renews, and how an organizer returns unused shows. |
| [AskStage paid question boosts](askstage-paid-question-boosts/README.md) | Draft | Viewers can buy credits and boost a question. Credits pay for a question taken during a show. G20 verifies the debit and related earnings. |
| [AskStage partner channel destinations](askstage-partner-destinations/README.md) | Draft | A host can let one partner stream the host's AskStage show live to the partner's own YouTube or Twitch channel. The partner adds their channel from their own browser, so the host never sees, receives or stores the partner's stream key. |
| [Private follow-up rooms](private-follow-up-rooms/README.md) | Draft | Private follow-up rooms are required for the AskStage MVP. A host or moderator can move selected on-air participants into a private group follow-up. A caller whose turn ends sees a thank-you and can join an invitation or leave. |

## Product Docs

All in [`sneat-co/backstage` `docs/askstage/`](https://github.com/sneat-co/backstage/tree/main/docs/askstage):

- [Product spec](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_PRODUCT_SPEC.md)
- [Master brief](https://github.com/sneat-co/backstage/blob/main/docs/askstage/MASTER-BRIEF.md)
- [Architecture](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ARCHITECTURE.md)
- [Decisions](https://github.com/sneat-co/backstage/blob/main/docs/askstage/DECISIONS.md)
- [Storage sheets](https://github.com/sneat-co/backstage/blob/main/docs/askstage/STORAGE_SHEETS.md)
- [Implementation plan](https://github.com/sneat-co/backstage/blob/main/docs/askstage/IMPLEMENTATION_PLAN.md)
- [Phased plan](https://github.com/sneat-co/backstage/blob/main/docs/askstage/PHASED_PLAN.md)
- [MVP gap analysis](https://github.com/sneat-co/backstage/blob/main/docs/askstage/MVP_GAP_ANALYSIS.md)
- [Test plan](https://github.com/sneat-co/backstage/blob/main/docs/askstage/TEST_PLAN.md)
- [Deferred features](https://github.com/sneat-co/backstage/blob/main/docs/askstage/DEFERRED_FEATURES.md)

## Open Questions

None at this time.

---
*This document follows the https://specscore.md/features-index-specification*
