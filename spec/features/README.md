---
format: https://specscore.md/features-index-specification
---

# AskStage.tv Features

Feature specifications for AskStage.tv. Each feature's specification lives here;
the product docs below stay in `sneat-co/backstage` and are linked, not copied.

## Index

| Feature | Status | Description |
|---------|--------|-------------|
| [Co-host seat — one show's board for a person outside the Space](co-host-seat/README.md) | Draft | An organiser adds a co-host (for example a freelancer hired from a job post) to one dated show: picks or creates a contact, picks host or moderator, copies a link. The co-host opens the link, signs in, and gets that show's board. They never join the Space. The role stays on the show's calendar entry keyed by contact; the person's user ID is listed on that entry's `userIDs`. The role key carries a seat: a random ID made at grant (the link is derived from it) and the contact's binding epoch, recorded at grant and re-recorded on every key of that contact on the entry when the claim binds the contact. Removing the role removes the seat, so the link is dead for ever; a later binding or status change, or actual membership departure, changes the epoch, so the seat is dead for ever, claimed or not. That includes a seat on another show granted before the person's first claim: the page shows it "link expired — re-add" (Decision 6). Entering the Contactus `excluded` role must also end a seat permanently, including for a never-member, but that requires the separately proposed and unapproved R3/A10 change below. While the contact holds a Space role the seat does not work; it works again only if the epoch did not change meanwhile. Product roles and `customer` never touch a seat (requires contactus PR 152 R1). |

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
