---
format: https://specscore.md/feature-specification
status: Implementing
---

# Feature: AskStage show payments and refunds

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-show-payments?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-show-payments?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-show-payments?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/askstage/spec/features/askstage-show-payments?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

What a show purchase includes, when it renews, and how an organizer returns unused shows.

## Problem

Organizers need to know the full charge before buying, which shows are available now, and how much they can get back after using part of a discounted purchase. Two purchases at different prices can have different return values even when both have the same number of shows left.

## Behavior

### Buying shows

The organizer can explore any audience tier before signing in and can buy a pack or subscribe before creating their first show. They can enter a channel at checkout or use the channel from a draft show. At checkout, AskStage verifies the channel’s audience size and shows the resulting tier and EUR price before payment. A tier picked in the pricing table is an estimate. The single-show price is €19 for up to 999 subscribers or followers, €29 for 1,000–9,999, €39 for 10,000–99,999, €49 for 100,000–999,999, €59 for 1,000,000–9,999,999 and €69 for 10,000,000 or more. When subscriber counts are hidden or cannot be read, the pilot confirms the tier manually. Creators on other platforms use their follower count on that platform. All prices below derive from the single-show price in the verified tier.

| Offer | Price per show | Charge for the entry tier | When shows become available |
|---|---|---|---|
| Single show | Single-show price | €19 once | One show |
| Five-show pack | Single-show price less €4 | €75 once | All five after settlement, valid for twelve months |
| Ten-show pack | Single-show price less €8 | €110 once | All ten after settlement, valid for twelve months |
| Weekly plan | Single-show price less €10 | €36 every four weeks | One at the start of each of four weeks |
| Monthly plan | Single-show price less €11 | €96 per year | One at the start of each of twelve months |

Before payment the organizer sees the audience tier, price per show, total charge, renewal interval or one-time charge, grant schedule, expiry and the effect of an early return. Only verified successful settlement can grant shows. The paid amount and that purchase’s single-show price stay fixed for that purchase or paid period. Later price changes affect new offers.

### Booking and cancelling

A pack or paid subscription period covers a size bracket. The organizer can use it across their channels within the purchase’s existing Space and payer scope. At redemption, verify the channel for that show. A credit covers any channel up to the upper limit of its purchased bracket. If the channel is too large or its audience cannot be verified, leave the credit available. An accepted booking keeps its reservation when the same channel grows. A change of channel requires a fresh check before transferring the reservation. Reserve one show from the oldest eligible purchase that covers the booking date. Moving it preserves the reservation within the purchase’s validity. Cancelling before delivery restores that same show to its original purchase with its existing expiry. Confirmed delivery consumes one show. An unresolved booking must be cancelled, delivered or reconciled before a voluntary return can complete.

Under **Available shows**, group currently redeemable credits by their purchased audience bracket. Count each credit once. Exclude reserved shows, future grants and expired or closed purchases. Show one compact row for a single bracket and separate rows when there are several. Keep purchase-level expiry and return details available.

A directly charged single show has its own full-charge refund when it is cancelled before going live, never delivered, fails to start within 24 hours of its scheduled time, loses its calendar entry before going live, or receives payment after cancellation. Resolving the same covered booking under a pack or subscription restores its show unit once. A show counts as delivered after a total of ten minutes live on at least one destination. Process up to two non-delivery reimbursements automatically per creator per calendar month. Further non-delivery claims and incomplete evidence go to an operator. Statutory remedies follow their own process.

### Upgrading one show

The organizer can move one show to a larger size by paying the difference, instead of leaving a credit unused or booking again (owner, 19 November 2026: "we should implement upgrade"; DECISIONS L34). The upgrade applies:

- at redemption, when the show's verified channel is too large for the credit's bracket;
- for a directly charged single show whose channel is larger than the size it was bought at;
- when a partner channel destination needs a larger size ([partner destinations](../askstage-partner-destinations/README.md)).

The amount is the difference between the two sizes' per-show prices for the same offer the show came from: single show, pack, weekly or monthly plan. Each offer's discount is a fixed amount off the single-show price, so the difference equals the single-show price difference, €10 per size step. Upgrading two steps costs €20.

Before payment, the organizer sees both sizes, the amount, and that it applies to this show only. The upgrade is its own one-off charge tied to that show, settled through Paymentus like a directly charged single show. Only verified settlement applies it. Only that show moves to the larger size and its room allowance (L31). The purchase's other shows keep their size.

If the show is cancelled before going live, or qualifies for a non-delivery refund, the upgrade charge is returned in full once, alongside the show's own refund or restored credit. A voluntary return of the purchase is calculated as before and does not include upgrade charges. An upgrade of an undelivered show is returned when its booking is cancelled. A referred creator's upgrade is a hosting payment for referral commission (L29).

### Returning unused shows

A voluntary return closes the entire remaining entitlement from **one** unexpired pack or the current paid subscription period. Paymentus quotes the greater of zero and **amount paid for that purchase minus the number of its delivered shows multiplied by its purchase-time single-show price**. A customer may keep all remaining shows instead. A zero quote preserves them and creates no debt. The commercial calculation applies to organizer shows only.

Confirmation identifies the purchase, delivered count, unused shows to give up, amount and destination. A confirmed positive return credits the original payer’s shared EUR balance once. Eligible withdrawal to the original payment method is a separate Paymentus operation. Contact support for a payment error, non-delivery, or applicable statutory withdrawal or refund. The voluntary formula and balance-credit process do not restrict statutory remedies.

### Renewing or stopping a subscription

Before the next charge, recheck the audience used to price the subscription. Show the channel, new bracket, total price and billing period. If the price changes in either direction, require the payer to accept the new price before charging. Without a current verification, or without acceptance of a changed price, do not bill or grant the next period. Show the payer what is needed to renew and when their existing paid period ends. This hold must take effect before any provider-initiated debit, including when a background job is unavailable. The current paid period retains its original terms.

Stopping renewal prevents future billing once the provider acknowledges cancellation. It preserves shows and future scheduled grants already paid for until the exact paid-through time. Unused shows expire at the end of the paid period without rollover. A positive early return for the current period instead ends that period, cancels its remaining grants and stops renewal. A prior paid period stays distinct from a later invoice. The original payer can stop renewal even after losing team access or when the next invoice has been delayed.

## Dependencies

- [Paymentus](https://github.com/sneat-co/backstage/blob/main/spec/features/paymentus/README.md) owns the financial quote, credit, withdrawal and reconciliation. AskStage owns the offer and booking and delivery evidence.

## References

- [Paymentus wallet money movements](https://github.com/sneat-co/paymentus/blob/main/spec/features/wallet-money-movements/README.md)
- [Purchase-time pricing and refund terms](https://github.com/sneat-co/backstage/blob/5a542925987a29efe7a361ca266c48b5f149a72e/docs/askstage/CURRENT_PRICING_POLICY.md)
- [AskStage show and charge decisions](https://github.com/sneat-co/backstage/blob/main/docs/askstage/STORAGE_SHEETS.md)

## Acceptance Criteria

### AC: audience-at-purchase-and-redemption

A creator with 950 verified subscribers buys five shows for €75 in the up-to-999 bracket. If that channel reaches 1,000 before the next redemption, the pack cannot fund the new booking. The available balance stays the same. The creator can book a show on another channel with 800 subscribers from the same pack. A booking accepted at 950 stays funded if that channel subsequently grows. After three delivered shows, the original pack’s €19 single-show price still leaves €18 refundable.

### AC: available-by-bracket

With two currently available credits purchased in the 1,000–9,999 bracket and three in the 10,000–99,999 bracket, the wallet shows five available shows and two rows with counts of two and three. Even though the higher bracket can cover a smaller channel, its credits appear only in their purchased bracket. A reservation reduces just the row that funded it. Cancelling before delivery restores the unit to that row within its original validity.

### AC: renewal-price-consent

If a subscriber’s next four-week charge changes from €36 to €76, no €76 charge or new paid period can be created before the payer accepts that quote. A later change to the amount requires fresh consent. The current period retains its original release schedule and terms. If a fresh check confirms the existing price, the existing renewal authorization applies.

### AC: offer-disclosure

At all six tier boundaries, home, pricing and checkout agree on per-show prices. Before payment, checkout shows the selected offer’s actual total and billing interval and links to a signed-out policy and FAQ at `/payment-and-refund-policy/`. The FAQ explains returns, expiry and renewal with the same examples as checkout.

### AC: partial-return

With an entry-tier €19 single-show price and no unresolved reservations, the customer sees these alternatives before confirming. Each positive amount is the credit for giving up all shows listed in that row.

| Purchase | Delivered | Shows remaining, including future grants | Voluntary credit |
|---|---:|---:|---:|
| €75 five-show pack | 0 | 5 | €75 |
| €75 five-show pack | 3 | 2 | €18 |
| €75 five-show pack | 4 | 1 | €0, keep the show |
| €110 ten-show pack | 5 | 5 | €15 |
| €110 ten-show pack | 6 | 4 | €0, keep four shows |
| €36 four-week period | 1 | 3 | €17 |
| €96 annual period | 3 | 9 | €39 |

### AC: independent-purchases

A payer owns a €75 five-show pack and a €110 ten-show pack. Three deliveries all came from the five-show pack. Returning its two remaining shows credits €18. The ten-show pack retains all ten shows and its own €110 return value, subject to its expiry and booking state. A later change of list price leaves both quotes unchanged.

### AC: booking-resolution

A cancelled or moved booking retains its original purchase association. A cancelled undelivered booking restores exactly one unit. A pending booking prevents final confirmation. A delivery that races a return changes the quote or completes after the confirmed return only if it draws on a different valid entitlement.

### AC: renewal-choice

Stopping renewal shows the paid-through date and time, remaining grants and provider-confirmed status. A positive early return discloses the unused and future shows being surrendered. A zero quote leaves future grants and renewal intact unless the payer separately stops renewal. An expired paid period alone cannot mark the subscription stopped.

### AC: settlement-and-retry

A duplicate payment event grants one entitlement. A retried positive return updates the payer’s EUR balance once and closes the corresponding rights once. A stale quote, failed charge or quarantined payment cannot yield a new credit. A pending accepted return can resume after an interrupted cancellation or wallet write.

### AC: service-and-statutory-remedies

A directly charged single show cancelled before it goes live receives its full original charge back once. A pack booking in the same circumstances restores its original show unit once. The FAQ provides a contact path for payment errors, non-delivery and statutory remedies independent of the voluntary return amount.

### AC: one-show-upgrade

A creator holds a five-show pack bought for €75 in the up-to-999 bracket (€15 per show). They book a show on a channel with 1,200 verified subscribers. The pack cannot fund it at its size, so they are offered an upgrade of €10, the difference between €25 and €15 per show for a pack. After settlement, that show is in the 1,000–9,999 bracket with its room allowance, and the pack's four other shows stay in the up-to-999 bracket. A retried or duplicate upgrade charges once. If the show is cancelled before going live, the €10 is returned once and the pack's show unit is restored. A later voluntary return of the pack ignores the upgrade.

## Open Questions

1. **The upgrade charge does not exist in Paymentus yet.** It needs a one-off charge tied to a show, with VAT, receipt and journal entries, under the same gate as other creator payments (G5, L26). Until it exists, the cases above behave as today: the credit stays available, and a larger partner channel is refused.

---
*This document follows the https://specscore.md/feature-specification*
