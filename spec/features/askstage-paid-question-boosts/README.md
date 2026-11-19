---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: AskStage paid question boosts

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-paid-question-boosts?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-paid-question-boosts?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-paid-question-boosts?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-paid-question-boosts?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

Viewers can buy credits and boost a question. Credits pay for a question taken during a show. G20 verifies the debit and related earnings.

## Problem

Viewers want to give a question more weight while the host keeps editorial control. The viewer needs to see when credits are reserved, when they can be reused, and what event actually spends them.

## Behavior

Paid question boosts are required for the MVP by [decision L33](https://github.com/sneat-co/backstage/blob/main/docs/askstage/DECISIONS.md). A viewer boost credit is a purchased unit for giving questions priority. Show credits cover a creator’s hosting entitlement. Viewers buy boost credits separately, reserve them on a question, and can change or withdraw the reservation until presentation. The viewer can ask, vote and call in for free. Reservations affect ranking with diminishing returns from additional credits. The host still chooses which question to take. A debit requires the server to establish that the question was actually taken during the show. U05 must identify the qualifying action. Approving, upvoting or moving a question into the queue leaves the reservation open.

AskStage supplies the authorized question and show events. Paymentus owns credit purchases, holds, release, settlements, refunds, VAT and payee earnings. The eligible revenue after VAT is shared 80% to the creator and 20% to AskStage. Paymentus must confirm how processor fees, refunds and sub-cent amounts affect the postings before G20 passes. Where the creator has a qualifying fixed referral, the referrer earns 10% of the creator’s earnings. AskStage funds it. A boost payment alone earns no 25% hosting commission. If the creator later pays for and delivers an eligible show from their balance, that separate hosting transaction follows L29. [Product requirements R5.11–R5.15 and R9.9–R9.14](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_PRODUCT_SPEC.md) · [Paymentus money ownership](https://github.com/sneat-co/paymentus/blob/main/spec/features/wallet-money-movements/README.md)

## Acceptance Criteria

### AC: purchase-and-reserve

The viewer sees the price and number of credits before buying. R9.9 specifies a €0.10 base per credit, fixed packs and a custom amount. The specified credits have no expiry, subject to legal validation before sale. Successful payment grants the purchased amount once, including on duplicate confirmation. Pending, failed and reversed funding cannot increase spendable credits. A viewer cannot spend another viewer’s credits or reserve the same balance twice.

### AC: present-or-release

Before broadcast and while the show is live, an eligible viewer can reserve credits, see the resulting rank, adjust the amount or withdraw. G20 stays open until U04 supplies the diminishing-return formula and its expected rankings. Verify the implementation against those examples. Curating or queuing the question spends zero. U05 remains open on whether the host putting the question on air or marking it answered triggers settlement. A pre-live board change cannot by itself prove the question was taken during the show. Record the qualifying action, its authorized actor and the earning organizer before enabling settlement. Declining or withdrawing an unpresented question, ending the show with it unanswered, or cancelling the show makes the credits available again. Concurrent withdrawal and settlement can apply only one financial transition. The losing action observes the committed outcome, including after a retry.

### AC: earnings-and-reversal

For an exact-cent TEST example, take an original gross allocation of €12.50 with €2.50 recorded VAT and zero processor fees. Of the resulting €10, read back €8 creator earnings and €2 platform share. A qualifying partner is owed €0.80 funded by AskStage and the creator keeps €8. With no eligible referral the creator still gets €8. Replaying the event creates no duplicate earnings. An authorized reversal reconciles the original credit spend, creator earnings and partner earning once, according to the Paymentus reversal policy. The viewer, host and support views distinguish reserved, spent, released and reversed outcomes.

### AC: refund-and-free-participation

Unused purchased credits are refundable at their actual paid value under R9.11. A pending dispute, active reservation or prior spend must not allow a refund above the verified remaining paid value. Free votes, questions and call-ins work with zero purchased credits. No boost guarantees an answer. The [G20 launch rehearsal](https://github.com/sneat-co/backstage/blob/main/docs/askstage/TEST_PLAN.md#g20-paid-question-boost-acceptance) exercises the complete journey with distinct viewer, host and partner accounts.

## Open Questions

The launch requirement is approved. This feature remains Draft while the detailed rules are open. U04 requires authoritative ranking and manipulation rules with examples. U05 and U14 require the precise settlement action, authority to reverse it, interruption handling and refundable credit terms. The organizer receiving earnings must be bound to the show independently of which staff member pressed the button. Before enabling sales, validate the credit and tax terms, original paid-value allocation and rounding with Paymentus. The MVP decision grants no authorization for a LIVE transaction or new storage schema.

---
*This document follows the https://specscore.md/feature-specification*
