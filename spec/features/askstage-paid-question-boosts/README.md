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

Paid question boosts are required for the MVP by [decision L33](https://github.com/sneat-co/backstage/blob/main/docs/askstage/DECISIONS.md). A viewer boost credit is a purchased unit for giving questions priority. Show credits cover a creator’s hosting entitlement. Viewers buy boost credits separately, reserve them on a question, and can change or withdraw the reservation until the first live on-air take. The viewer can ask, vote and call in for free. Reservations affect ranking with diminishing returns from additional credits. The host still chooses which question to take. The first time a host with hosting authority for this show puts that question on air during the live show, Paymentus spends the reserved credits once. Approving, upvoting or moving a question into the queue leaves the reservation open.

AskStage supplies the authorized question and show events. Paymentus owns credit purchases, holds, release, settlements, refunds, VAT and payee earnings. The eligible revenue after VAT is shared 80% to the creator and 20% to AskStage. Paymentus must confirm how processor fees, refunds and sub-cent amounts affect the postings before G20 passes. Where the creator has a qualifying fixed referral, the referrer earns 10% of the creator’s earnings. AskStage funds it. A boost payment alone earns no 25% hosting commission. If the creator later pays for and delivers an eligible show from their balance, that separate hosting transaction follows L29. [Product requirements R5.11–R5.15 and R9.9–R9.14](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_PRODUCT_SPEC.md) · [Paymentus money ownership](https://github.com/sneat-co/paymentus/blob/main/spec/features/wallet-money-movements/README.md)

| Actor | Authority in this flow |
| --- | --- |
| Viewer | Buys credits and reserves, adjusts or withdraws their own boost before the live take. |
| Show host | Holds hosting authority for this show and can explicitly take an eligible question on air. |
| Moderator | May request a mistake reversal. U05 must settle who may execute it and on what evidence before launch. |
| Earning organizer | Receives the verified creator share. Paymentus checks the payee separately from whoever pressed the on-air button. |

## Acceptance Criteria

### AC: purchase-and-reserve

The viewer sees the price and number of credits before buying. R9.9 specifies €0.10 per credit. The smallest pack is 50 credits for €5. The same minimum applies to a custom purchase. A viewer can reserve as little as one credit from their balance. The specified credits have no expiry, subject to legal validation before sale. Successful payment grants the purchased amount once, including on duplicate confirmation. Pending, failed and reversed funding cannot increase spendable credits. A viewer cannot spend another viewer’s credits or reserve the same balance twice.

### AC: rank-waiting-questions

For each waiting question, add the free vote count to the square root of its total currently funded, reserved boost credits across all viewers. Sort by this score from highest to lowest, preserving fractional differences. Equal scores put the earlier public question number first. Questions receive that number in order of their first public approval. Recalculate when votes or funded reservations change. The host chooses what goes on air.

One, four and nine reserved credits add one, two and three points respectively. Two viewers reserving two credits each have the same effect as one viewer reserving four. Three free votes and four reserved credits tie with five free votes. At equal free votes, four reserved credits outrank three, and three outrank two. Released, spent or invalidated funding contributes zero.

### AC: present-or-release

Until a question is first taken live, an eligible viewer may reserve credits, see its rank, adjust the amount or withdraw. Queueing, previewing and starting the show spend zero.

Only a host with hosting authority for this show can explicitly take the question live. In one transaction the server checks host authority, the live show, and the original question’s eligibility. A withdrawn, rejected, hidden or otherwise ineligible question cannot be taken live. Refusal writes no take or spend. For an eligible question the server writes `liveTake.at` (server time) and `liveTake.by` (host ID) if absent on its private question. Simultaneous host actions, later takes, finish and hide preserve the first pair. Both fields stay private. The earning organizer is verified separately from the host who took the question.

The first live take fixes which reservations qualify. G20 runs AskStage and Paymentus against the same local Firestore emulator project and the same database. Each Paymentus reservation change reads the original AskStage question in the transaction that writes the reservation. Before enabling a shared deployment, verify both components use the same database and can read both records in that transaction. If they cannot, keep paid boosts disabled. The database’s transaction commit order resolves concurrent changes. A retried transaction rechecks the original question. A reserve, adjustment or withdrawal committed first affects the amount to spend. If the take commits first, the viewer can no longer make that change, even while Paymentus is still posting. Paymentus spends each qualifying reservation once against its show-scoped question and original live take. Restart after a partial posting and verify that the remaining reservations are spent, with no duplicate debit or earning. Marking the question answered adds no spend.

Withdrawing or declining a question, or closing or cancelling its show before a live take, releases the outstanding reservations. A settled reservation follows the separate reversal procedure.

### AC: earnings-and-reversal

For an exact-cent TEST example, take an original gross allocation of €12.50 with €2.50 recorded VAT and zero processor fees. Of the resulting €10, read back €8 creator earnings and €2 platform share. A qualifying partner is owed €0.80 funded by AskStage and the creator keeps €8. With no eligible referral the creator still gets €8. Replaying the event creates no duplicate earnings. A moderator can request reversal of a mistaken take. Before launch, U05 must define the authorization, evidence and deadline for completing it. The approved procedure must reconcile the original spend and both earnings once. The viewer, host and support views distinguish reserved, spent, released and reversed outcomes.

### AC: refund-and-free-participation

R9.11 sets actual paid value as the basis for refunding unused credits. G20 requires the specific U14 refund conditions before rehearsing that refund. A pending dispute, active reservation or prior spend must not allow a refund above the verified remaining paid value. Free votes, questions and call-ins work with zero purchased credits. No boost guarantees an answer. The [G20 launch rehearsal](https://github.com/sneat-co/backstage/blob/main/docs/askstage/TEST_PLAN.md#g20-paid-question-boost-acceptance) exercises the complete journey with distinct viewer, host and partner accounts.

## Open Questions

The launch requirement is approved. This feature remains Draft while the detailed rules are open. U04 defines the ranking and the effect of splitting reservations across accounts. Any further anti-manipulation rules remain open. The owner chose the live on-air action on 19 November. U05 and U14 still cover adjustment, reversal, interruption handling and refundable credit terms. The organizer receiving earnings must be bound to the show independently of which staff member pressed the button. Before enabling sales, validate the credit and tax terms, original paid-value allocation and rounding with Paymentus. The owner approved these two fields on the existing private question. Enabling sales still requires G20 and Paymentus validation.

---
*This document follows the https://specscore.md/feature-specification*
