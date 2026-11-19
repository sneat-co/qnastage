---
format: https://specscore.md/features-index-specification
---

# AskStage.tv Features

Feature specifications for AskStage.tv. Each feature's specification lives here;
the product docs below stay in `sneat-co/backstage` and are linked, not copied.

## Index

| Feature | Status | Description |
|---------|--------|-------------|
| [Show length limit for paid video shows](show-length-limit/README.md) | Draft | Paid video shows include 600 to 3,600 in-room person-minutes per show according to audience bracket (decision L31). The separate elapsed-time rules below specify a hard length limit: 2 hours included at every price level, optional paid extensions up to 4 hours of live time, host warnings and a 2-minute wrap-up, and the same limits enforced at the video provider so a forgotten room cannot run away. The planning screen is capped to match. The loss per show is bounded: the typical show is profitable, and the unextended 9 EUR show can cost more than it earned (with recording on, a once-extended one can too). |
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
