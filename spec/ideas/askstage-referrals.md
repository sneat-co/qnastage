---
format: https://specscore.md/idea-specification
status: Draft
---

# Idea: AskStage creator referrals and influencer partnerships

**Status:** Draft
**Date:** 2026-11-16
**Owner:** ai
**Promotes To:** —
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

How might AskStage.tv pay existing creators, influencers, agencies, viewers and other partners a recurring share for bringing new creators who actually host successful shows, funded from AskStage's own revenue, without ever reducing a referred creator's payout, without any money mechanics in AskStage, and without making fake referrals worth the effort?

## Context

Cross-repository relations (backstage Ideas): Extends [askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md); Depends on [shared-notifications](https://github.com/sneat-co/backstage/blob/main/spec/ideas/shared-notifications.md). The root product Idea stays in backstage with the other Sneat product Ideas.

**Sources of decisions.** (1) The owner's written brief of 2026-11-16, "Record Creator Referral & Influencer Partnership Program" (13 sections). (2) His answers and statements of 2026-11-16, given in conversation, to questions the coordinator put to him in chat; the questions and the chosen options are quoted as put in that chat ([Questions as put](#questions-and-options-as-put)). The register quotes both exactly and adds nothing to a quote; every interpretation is in [Readings](#readings-not-his-words), with who made it. Elsewhere, **Agent's proposal** and **Agent's reading** mark this document's own, and **Assumption** marks a number with no documented source.

**Read on 2026-11-16** (`origin/main` unless named): backstage `docs/askstage/`; `sneat-co/askstage` `68810ed` (pricing document at `cacf7cac5170`); `sneat-co/commitius` `72dc23f14948` and `integration/cm-peer-groups` `654f398`; `sneat-co/paymentus` `42fefed6e1e3` and open PR 201 (head `23cb3af`); `sneat-co/sneat-core-modules` `8d740faf3367`; `sneat-co/sneat-go` `c422041ed7bd`. No running product was checked.

**House rules.** Money movement, balances, holds, payouts, ledgers and VAT belong to Paymentus ([money-belongs-to-paymentus](https://github.com/sneat-co/backstage/blob/main/spec/rules/money-belongs-to-paymentus/README.md); S15 in [DECISIONS.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/DECISIONS.md)): this document states terms and names the Paymentus capabilities it needs. VAT decision D-120 (a) is cited, not reopened. Every stored layout needs the owner's approval before it is built (S22; [storage-layout-needs-human-approval](https://github.com/sneat-co/backstage/blob/main/spec/rules/storage-layout-needs-human-approval/README.md)). Notifications use the shared Sneat notifications ([shared-notifications](https://github.com/sneat-co/backstage/blob/main/spec/ideas/shared-notifications.md)); today that is sneat-go's notificator, because sneat-notify does not exist yet (S18).

### What exists today

- **B177** (`DECISIONS.md:290`, `:684`; `decisions.yaml`), verbatim: *"After pilot, pursue combined growth: scale targeted outreach, creator introductions/referrals (no payment system), and content/SEO/case studies."* Superseded in part by L28.
- **No referral spec or code in AskStage, and no creator-registration route.** The backend's staff routes start at `create_show` ("New show"; `sneat-co/askstage` `backend/api4askstage/plans.go:21-38`). The first "New show" creates the creator's team Space (owner, 2026-11-16: "Yes."). Each show belongs to one Space, a user may have several Spaces, and the Space's owner and admins organise (B104, B105; [STORAGE_SHEETS.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/STORAGE_SHEETS.md) decision 7).
- **Prices:** €9 / 19 / 29 / 39 / 49 / 59 a show by YouTube subscribers (L14–L16, [PHASED_PLAN.md:37-46](https://github.com/sneat-co/backstage/blob/main/docs/askstage/PHASED_PLAN.md)), read as VAT-inclusive (`PHASED_PLAN.md:35`). Text shows are free ([SHOW_PUBLISH_SHEET.md:28](https://github.com/sneat-co/backstage/blob/main/docs/askstage/SHOW_PUBLISH_SHEET.md)). Extensions are €4 per 30 minutes (`show-length-limit/README.md:94`, askstage).
- **Multi-show plans:** pack of 4 at €34, weekly plan at €33 every 4 weeks, pack of 10 at €81, yearly-billed monthly plan at €92, "in a later addendum" ([drafts/SHOW_VIDEO_PUBLISH_DRAFT.md:77](https://github.com/sneat-co/backstage/blob/main/docs/askstage/drafts/SHOW_VIDEO_PUBLISH_DRAFT.md)). A plan refund deducts held shows at the pay-as-you-go price, and "A show not held is not used." (`STORAGE_SHEETS.md:60`, `:112`). The pricing document has a 30-day pass instead, €27–€177 for up to 5 shows, and lifts B098 for the pass only (P4, `competitor-pricing-2026-11.md:130-141`, `:155-164`, askstage). See contradiction 6.
- **Pilot hosts pay:** "No free pilot shows, pilots pay." ([ASKSTAGE_GTM_PLAN.md:126](https://github.com/sneat-co/backstage/blob/main/docs/askstage/ASKSTAGE_GTM_PLAN.md)).
- **Audience money (P2 boosts, P6 tickets; not built):** 80% creator / 20% platform, basis open (R9.14; C06, `DECISIONS.md:63`). Upvotes are free (B040); only paid boosts and tickets are money.
- **Founding Creator Program:** 0% platform share on the first completed AMA (B166); it does not make a session free (D8).
- **B098** (`DECISIONS.md:216`): "No promo-code engine, volume discounts, or ticket-linked credits" in the MVP.
- **Cost rule:** a show's running cost stays under 50% of its price, with a target under 10% (`STORAGE_SHEETS.md:46`).
- **Marketing budget:** €700 for Nov–Jan, and each spend needs the owner's approval (`ASKSTAGE_GTM_PLAN.md:343-358`).

**CommittedMe** (rulings cited as CommittedMe's, not AskStage's): a built member referral programme (`commitius` `spec/features/committedme-accountability/growth.md`, `backend/cmfinance4commitius/referrals.go`); mentor referral terms (`marketing/gtm/mentor-referral-economics.md:207-246`); mentor payout rulings MP-1 to MP-24 (`spec/features/committedme-accountability/mentors.md:129-152`). AskStage takes only what reading R4 names.

**Paymentus:** payee balances and payouts (`payee-payouts/README.md`, every REQ "not yet implemented"); open PR 201, a set of proposals not yet approved (payee = any end user; a `referral_commission` earning; after-VAT base; the one balance is the shared Sneat wallet; OQ-12 on the withdrawal ceiling); the direct one-off charge for show fees, which is card-only, "never through a wallet" (`direct-service-charge/README.md:15`, `:213`; Draft); wallet credit, spend and withdrawal exist in code (`sneat-core-modules` `wallet/facade4wallet/wallet_move.go`).

## Decision register

IDs are local to this idea (`AR-…`). Nothing here is built.

### Approved: the owner's brief, 2026-11-16 (verbatim)

| ID | The brief's words | § |
|---|---|---|
| AR-A1 | "Explicitly record that B177 is superseded by the decision to introduce a paid creator referral program." | 11 |
| AR-A2 | "Acquisition of new AskStage creators. Recruitment through existing creators. Recruitment through influencers, agencies and external partners. Recurring incentives for bringing successful creators. Sustainable acquisition costs funded from AskStage's revenue." "The program should encourage referrers to recruit creators who actually host successful shows, rather than merely creating accounts." | 2 |
| AR-A3 | "All referral commissions are funded by AskStage." "The referred creator's payout must never be reduced because of a referral commission." | 3 |
| AR-A4 | "Do not describe 4.8% of gross revenue as universally correct; it depends on how gross revenue and VAT are defined." | 3 |
| AR-A5 | "Referrers may include: Existing AskStage creators. Approved external influencers. Agencies. Other approved creator-acquisition partners." "A referrer should not be required to host paid shows themselves." | 5 |
| AR-A6 | "The previous CommittedMe requirement of four paid sessions per month, and the suggested AskStage alternative of one paid show per month, should not be adopted as a standard eligibility requirement." | 5 |
| AR-A7 | "Audience members do not automatically receive referral commissions merely for referring other audience members." | 5 |
| AR-A9 | "The existing proposal intentionally has no fixed commission cap based on platform margin." "Do not silently introduce such a cap." | 9 |
| AR-A10 | "Do not finalize forfeiture of earned commissions on account closure without reviewing contractual and legal implications." | 8 |
| AR-A11 | "Cash payout availability and conversion rules must be clearly documented." "Avoid implying that cash is immediately withdrawable." | 8 |
| AR-A12 | "The default collaboration model should prioritize the influencer's existing audience." "Do not require every influencer partnership to include cash compensation." "Record these as commercial options, not finalized universal entitlements." "Include requirements for transparent sponsorship disclosures and content usage rights." | 10 |
| AR-A13 | "Do not automatically carry over every CommittedMe policy. Reuse relevant concepts and infrastructure while respecting AskStage's different business model." | 1 |
| AR-A14 | "Eligibility should instead depend on:" "Valid account and identity where required. Legitimate referral activity. Compliance with platform policies. Fraud prevention. Applicable payout requirements." | 5 |
| AR-A15 | "A qualified referral occurs when a new creator registers or applies through a valid referral link." | 3 |

AR-A8 (the bonus) is superseded (see Superseded).

### Current default (the brief's word)

| ID | The brief's words | § |
|---|---|---|
| AR-D1 | "Six months." "Six months is the current default, not an irrevocable lifetime policy." | 4 |

### Proposals (the brief's)

| ID | The brief's words | § |
|---|---|---|
| AR-P1 | "The referrer receives 6% of eligible payments made by the referred creator for hosting shows." Examples: "Individual show fees (€9–€59). Future 30-day passes, when introduced." | 3 |
| AR-P2 | "The referrer receives 6% of the referred creator's eligible earnings from: Paid question boosts/upvotes. Ticketed sessions." "Creator earnings are calculated after applicable VAT and the platform revenue split." | 3 |
| AR-P3 | "Starts when the referred creator completes their first paid show." "Referral attribution happens earlier, at registration/application." | 4 |
| AR-P4 | "Referral attribution occurs through registration or application using a referral link. No retroactive referral claims by default. No self-referrals. No artificial second accounts. Suspicious referral activity may be investigated." | 7 |
| AR-P8 | "The proposed acquisition model is:" "1. AskStage approaches an influencer. 2. The influencer receives an offer that may combine free premium access, referral commissions and optional cash compensation. 3. The influencer hosts a live AMA on AskStage.tv. 4. The AMA focuses primarily on the influencer, their interests and audience questions, not on advertising AskStage. 5. The influencer introduces AskStage naturally as a platform they are trying. 6. The influencer publishes the recording on their YouTube channel and invites `@AskStageTV` as an official collaborator. 7. AskStage may feature the video in its channel playlists/homepage and publish authorized highlights. 8. The influencer can recruit other creators using their referral link. 9. Successful recruited creators generate eligible recurring referral commissions." "Potential offers include: Free premium access for a limited period. Standard referral commissions. Optional qualified activation bonuses. Optional fixed appearance fees. Assistance producing and promoting the first AMA." | 10 |

### Owner's words: answers, statements and direction, 2026-11-16 (verbatim)

His words exactly as typed, nothing added. *Kind* says whether a row decides (decision), gives a direction that is not yet a final rule (direction), or asks back (question). What a short answer means is under Readings; the question each lettered answer replied to is under [Questions as put](#questions-and-options-as-put).

| ID | His words | Kind | Date |
|---|---|---|---|
| AR-O1 | "1 - do we need bonus at all?", then "1 remove bonus for now" | question back, then decision | 2026-11-16 |
| AR-O2 | "2 - I tend to like B. What abuse? If we make unit economic to be profitable should be fine?", then "2 ok" | question back, then decision | 2026-11-16 |
| AR-O3 | "3 - ok, but let's simplify attribution - either first or last link wins.", then "3 last it is" | decision | 2026-11-16 |
| AR-O4 | "4 a, with minimum payout of 100 euro." | decision | 2026-11-16 |
| AR-O6 | "6 a" | decision | 2026-11-16 |
| AR-O7 | "7 a" | decision | 2026-11-16 |
| AR-O8 | "8 b" | decision | 2026-11-16 |
| AR-O9 | "9 a" | decision | 2026-11-16 |
| AR-O10 | "10 I do  not see difference between a and b - is one of those", then "Balance doesn't know where money came from. We've discussed it many times including CommittedMe- I asked before not to ask this again" | decision | 2026-11-16 |
| AR-O11 | "11 a" | decision | 2026-11-16 |
| AR-O12 | "12 a" | decision | 2026-11-16 |
| AR-O13 | "13 a" | decision | 2026-11-16 |
| AR-O14 | "14 b" | decision | 2026-11-16 |
| AR-O15 | "15 one of non recurring  plans for free A single show or pack" | decision | 2026-11-16 |
| AR-O16 | "16 b" | decision | 2026-11-16 |
| AR-O17 | "Make sure referral codes based on invitus" | instruction | 2026-11-16 |
| AR-O18 | "CommittedMe and AskStage are very similar and part of Videoroomius" | statement | 2026-11-16 |
| AR-O19 | "1 ok" | decision | 2026-11-16 |
| AR-O20 | "2 yes, we will have payout soon" | decision | 2026-11-16 |
| AR-O21 | "3 yes, we can send promo voucher/code for a free show. Just 1 show is enough for start." | decision | 2026-11-16 |
| AR-O22 | "1 yes" | decision | 2026-11-16 |
| AR-O23 | "2 approved for new record. But think of it should be under user record or under extension? I tend to thin /users/id/ext/invitus/products/product-id", then "Item 2 my path" | decision (the location; the fields are still to be shown) | 2026-11-16 |
| AR-O24 | "Fine to store in browser. I'd prefer to store list of all referrers. Maybe capped at 10? Decide which to credit at server side, store all. Will help with disputes." | decision; the cap of 10 is direction ("Maybe") | 2026-11-16 |
| AR-O25 | "You should really challenge me if referrals should be part of invites. I think yes because in other products they can be used to onboard users to space. And even here - user can invite host as member of space(join space with a role)  who becomes indoended  customer as well" | direction: his view, and a request to be challenged | 2026-11-16 |
| AR-O26 | "1. Yes , fail and top up? And she can pay from wallet balance and top up if need higher level? Ideally we'd want to be able to pay with both balance and card in one purchase. Like 19 from balance, 30 outstanding paid by card. 3. Yes. Can upgrade show at any time." | direction, not a final rule (questions and "Ideally") | 2026-11-16 |
| AR-O27 | "1. Ok for account 2 ok 3. Per show 4 yes" | decision | 2026-11-16 |
| AR-O28 | "We should distinguish invites with security code (like password) for joining and referral invites that are just red codes. A big question is it ok to save in user browser the invite security codes? Probably not. We need to store only referral codes, right?  The invite to join should be always acruoned on page opened from the link or user need to enter security code manually" | direction (questions ending "right?" and "Probably") | 2026-11-16 |
| AR-O29 | "4 will be answered next week" | status (the adviser questions, same message as AR-O19 to AR-O21) | 2026-11-16 |
| AR-O30 | "Important- I am not that interested in text show. It is available as free plan for marketing purposes but not really something we will promote or expect any benefits from. It's just cheap and basically free to have. I am interested in video room and streaming and referral program. Must have for launch" | decision (priority) | 2026-11-16 |
| AR-O31 | "Audience paid questions will be in scope for MVP" | statement (scope; conflicts with the plan's later boosts and tickets phases, open question 15) | 2026-11-19 |
| AR-O32 | "I am thinking 20% max" (asked whether AskStage can afford a 30% recurring commission) | direction (rate ceiling) | 2026-11-19 |
| AR-O33 | "We spend only on recorded questions or viewer brought to backstage room or on air." "Out of all viewers maybe 10% max will record question and there's cap on number of participants in rooms (let's say 12 same time with backstage and follow up rooms)" | statement (cost model) | 2026-11-19 |
| AR-O34 | "I think we should consider small channels as lead loss and attribute to marketing expenses but I doubt rooms will be full on small channels unless it is used not as intended. We can limit max length to 1 hour for small channels? Or better limit number of in-room minutes and number of recorded videos" | direction | 2026-11-19 |
| AR-O35 | "Let's put minutes cap on small tiers, round numbers: 500 minutes, 1000, 1500, 2000, etc for each tier +500 minutes." "And limit on number of recorded minutes per each tier." | decision (allowance shape; recorded-minute values not given) | 2026-11-19 |
| AR-O36 | "Can we afford 30%? Should we?" | question | 2026-11-19 |
| AR-O37 | "How about 25%? A quarter of earning as commission sounds solid?", then "I meant our earnings. I think we should have 6% for N months on creator earnings" | preference, not a decision (creator-earnings base: 6%, window N open) | 2026-11-19 |
| AR-O38 | "Can we afford 25% on creator purchases gross before VAT deduction? That would be simpler" "I'd prefer 20% with vat then 25 without" | preference, not a decision (20% including VAT over 25% excluding VAT) | 2026-11-19 |
| AR-O39 | "It's not a decision. I'd prefer quarter with vat included if affordable" | preference, not a decision (hosting base: 25% of the VAT-inclusive amount, if affordable) | 2026-11-19 |
| AR-O40 | "25% on gross approved" "Limit starts with 10 hours (600 minutes) and adds 10 hours with each tier" "12 month (1 year) on all" "Same card check ok to specify but deferred." | decision | 2026-11-19 |
| AR-O41 | "Can we afford 10% on creators earnings gross?", then "How about 10% of what creator earns (we don't talk about VAT)" "So 6.50", then, asked whether to record it with the founding-AMA exclusion, "Yes" and "What is founding ama and why it's a problem?" | decision (rate); the exclusion was accepted in the same "Yes" that asked what it is | 2026-11-19 |
| AR-O42 | "I think this founding ama waiver is unnecessary complication" (after the founding first AMA's 0% platform share, B166, and its effect on the referral commission were explained) | direction (drop the waiver) | 2026-11-19 |
| AR-O43 | "I will give them credits for free shows. One show or pack of 5 maybe. I don't want additional temporary machinery around commissions" | direction (founding benefit: free show credits; no commission exceptions) | 2026-11-19 |
| AR-O44 | "I think 1 year period should start from moment a user registered", then "I mean registers with AskStage. It can have sneat user reccord before with other product", then "Let's say from moment they buy some creator product or create creator profile", then "Let's simplify. 1 year since we associated user with referral code", then "I don't believe it happens at first show. We should know what to associated with Sonora already recoded. Should start at time of recoding" | decision | 2026-11-19 |

AR-O5 is merged into AR-O4 (the same message).

### Questions and options as put

The coordinator's chat of 2026-11-16 (13:28 to 13:42 UTC), quoted exactly; the option he chose, or his own words where he chose none. This pull request's first version (`e6d46f0`) printed shorter options that differ in places (its Q12 (a) read "paid at closure once conditions are met, even below the minimum", and its Q6 had no lettered options); the chat wording below is what he answered.

| ID | Question as put | Chosen option as put |
|---|---|---|
| AR-O2 | "Does every outside partner need manual approval" | "**b.** Self-service, reviewed afterwards. It scales and invites abuse." (then, after the coordinator's answer to "What abuse?": "So I agree with **b**: anyone can get a link, reviewed after the fact. The check moves to payout time") |
| AR-O4 | "How cash payouts work" | "**a.** The same mechanics as CommittedMe mentors: a 30-day hold, a manual monthly run, EUR only, with an identity check and an accepted agreement before any payout." |
| AR-O6 | "Tax and contract questions" ("Is a commission a payment for a service the referrer supplies, and so subject to VAT? Does AskStage have to report referrer income to the tax authority? Is VAT due on a show fee paid with credit? What must the partner agreement and the disclosures say?") | "**a.** Answer them before any commission is paid. Links and attribution can run before that." |
| AR-O7 | "One rate for everyone, or tiers" | "**a.** One rate for everyone: 6% for six months. Any exception is your decision, per agreement." |
| AR-O8 | "Overlapping incentives" (the founding-creator benefit) | "**b.** On the founding AMA, the commission is computed as if the standard 80% payout applied, about €39.02. The referrer gets the normal rate." |
| AR-O9 | "Show-fee commission: before or after VAT" | "**a.** After VAT. It matches the earnings rule, and AskStage never pays commission on tax." |
| AR-O10 | "How credit works before cash payouts exist" | Neither letter: "a. Commissions are recorded as earnings in Paymentus. Paymentus gains one new ability: paying a show fee from a released earnings balance." and "b. Commissions become wallet credit, and Paymentus lets a show fee be paid from it." (he saw no difference; one balance, AR-O10) |
| AR-O11 | "Commission on show fees paid with referral credit" | "**a.** Yes, paid like any commission." |
| AR-O12 | "Balances when an account closes, or when payout conditions are never met" | "**a.** Ask the lawyer first. Until then balances stay owed and visible, and nothing lapses." |
| AR-O13 | "Refunds and chargebacks after a commission" | "**a.** If the commission hasn't been paid out yet, it is cancelled. If it was already paid, AskStage absorbs it. A show refunded before it runs earns no commission." |
| AR-O14 | "When does the program start" | "**b.** Links and attribution work during the pilot; commissions are calculated and paid once Paymentus can pay them." |
| AR-O15 | "What "free premium access" means" | None of the three options (a set number of free shows; a free 30-day pass; drop the offer): his own words, AR-O15. |
| AR-O16 | "Can a viewer refer a creator" | "**b.** Yes, like any referrer. This fits your choice of self-service links in question 2." |

### Readings (not his words)

"Coordinator" is the session that put the questions to him and recorded the answers; "agent" is this document.

| ID | Of | Reading | Whose |
|---|---|---|---|
| R1 | AR-O1 | No activation bonus for now; it is removed from the program. | Coordinator |
| R2 | AR-O2 | Option (b): partner links are self-service and reviewed after the fact; identity check and accepted agreement come before the first payout. | Coordinator |
| R3 | AR-O3 | The last link, the one used at registration, wins and is fixed from then on. | Coordinator (as put in chat before "3 last it is": "the link the person actually registered through, fixed from then on") |
| R4 | AR-O4 | Option (a): cash payouts as for CommittedMe mentors, meaning a 30-day hold, a manual monthly run, EUR, and identity and accepted agreement before the first payout; minimum EUR 100. These four come from CommittedMe rulings MP-1, MP-3, MP-14 and MP-17 (MP-17 asks for identity before hosting, AskStage before the first payout). No other MP ruling is adopted; CommittedMe's own minimum is €200 (MP-2). | Coordinator; MP mapping by the agent |
| R5 | AR-O6 | Accountant and lawyer answer the tax and contract questions before any commission is paid; attribution may run before. | Coordinator (the option as put) |
| R6 | AR-O7 | One rate for everyone (asked with the brief's 6% for six months); any exception is the owner's, per agreement. | Coordinator |
| R7 | AR-O8 | On a founding creator's first AMA, the earnings commission is computed as if the standard 80% payout applied. | Coordinator |
| R8 | AR-O9 | The show-fee commission is taken after VAT. | Coordinator |
| R9 | AR-O10 | One balance: no "referral credit", no per-source balance; a commission lands in it and is spent or paid out by the existing rules. The one balance is the existing shared Sneat wallet (proposed in Paymentus PR 201, REQ one-balance; not approved). | Coordinator; last sentence the agent's |
| R10 | AR-O11 | A show fee paid from the balance is a normal payment and earns normal commission. | Coordinator |
| R11 | AR-O12 | Lawyer first; balances stay owed and visible; nothing lapses. | Coordinator (the option as put) |
| R12 | AR-O13 | A refund or chargeback before payout cancels the commission; after payout AskStage absorbs it; a show refunded before it runs earns none. | Coordinator (the option as put) |
| R13 | AR-O14 | Links and attribution run during the pilot; commissions are paid once Paymentus can. | Coordinator |
| R14 | AR-O15 | "Free premium access" is one existing non-recurring plan given free, a single show or a pack, chosen per deal. | Coordinator |
| R15 | AR-O16 | A viewer can refer a creator like any referrer. | Coordinator |
| R16 | AR-O17, AR-O22 | The referral link is an Invitus invite of a new type `referral` (item 1 as put to him); no separate referral-code record, generator or table. CommittedMe's `cm_referral` stays as it is. | Coordinator; last clause the agent's |
| R17 | AR-O18 | One shared referral mechanism for both products, with per-product terms as configuration; CommittedMe's code is generalised, not copied. | Coordinator |
| R18 | AR-O19 | The four parts put to him are confirmed: no hand review of prospects AskStage's own outreach found; attribution lapses if there is no paid show within 12 months of registration; an existing account (a viewer; the agent adds: or a user of another Sneat product) is attributable at its first creator registration if it never paid for an AskStage show; two people cannot each be the other's referrer. | Coordinator; the other-product case the agent's |
| R19 | AR-O20 | A commission is owed from the first eligible payment, even before payouts exist, and is paid when they do (and after AR-O6). | Coordinator |
| R20 | AR-O21 | A pilot host may get ONE free show through a promo voucher or code; the mechanism is not designed. | Coordinator |
| R21 | AR-O23 | The "who referred this person" record lives at `users/{userID}/ext/invitus/products/{productID}`; its fields are still to be shown to him. | Coordinator |
| R22 | AR-O24 | The visitor's browser keeps the list of referral links seen (cap about 10) and sends all of them at sign-up; the server decides which one is credited (last link, AR-O3) and stores all of them, for disputes. | Coordinator |
| R23 | AR-O25 | His view stands: referrals stay part of Invitus. He asked to be challenged (section 8). | Coordinator |
| R24 | AR-O26 | Direction, design pending in Paymentus: a mismatched card payment lands in the balance; a show can be paid from the balance, and ideally partly from the balance and partly by card in one purchase; a show can be upgraded at any time. | Coordinator |
| R24a | AR-O26 | Agent's reading of the design in review: a paid show is paid from the one wallet balance, with the card covering the missing amount (backstage PR 733, not approved); this is a design, not his rule. | Agent |
| R25 | AR-O27 | The four questions as put to him, each answered with the recommended default: (1) the referred creator is the **account**, not the Space; (2) creator registration is the account's first "New show"; (3) a multi-show plan counts **per show held**, not at payment; (4) a team or Space invite earns the inviter commission when the invited person is new to the product. | Coordinator |
| R26 | AR-O28 | Typos read as "just ref codes" and "always actioned on the page opened from the link". A referral invite has no security code; the browser's list (R22) holds referral codes only; an invite to join, which carries a security code, is never kept in browser storage and is actioned on the page opened from the link or by typing the code; a team invite that counts as a referral (R25 (4)) is added to the person's stored list by the server when it is claimed. | Coordinator |
| R27 | AR-O29 | The adviser questions (open question 1) are answered the week after 2026-11-16; until then R5 holds. | Coordinator |
| R28 | AR-O30 | The referral program is a must-have for launch, with the video room and streaming; text shows are a free marketing plan. *Launch* is not defined in his words; the agent reads it as the public launch after the pilot, with the MVP Scope below as what must be live then. | Coordinator; the reading of *launch* the agent's |
| R29 | AR-O32 | The ceiling is 20% of eligible hosting payments after VAT (section 7b): a referred creator paying €100 excluding VAT earns the referrer €20. It replaces AR-P1's 6% for that base once approved; it does not apply to the creator-earnings base, where 20% is not affordable (7b). | Agent |
| R30 | AR-O33 | Running cost per show is the video room (participant-minutes, capped at 12 people at once across stage, backstage and follow-up rooms), the stream, and recorded questions (at most about 10% of viewers record). The question page is treated as negligible; the storage sheet's own figure for it is kept as a caveat in 7b. | Agent |
| R31 | AR-O34, AR-O35 | Losses on the smallest channels are a marketing expense, bounded by a per-show allowance of in-room person-minutes (500 at the smallest tier, +500 per tier) and of recorded-question minutes per tier; no shorter show length. The recorded-minute values in 7b are the agent's proposal. | Agent |
| R32 | AR-O38, AR-O39 | Not a decision. The owner's preference is a quarter, 25%, of what the referred creator pays, VAT included, if affordable: €100 paid earns €25. At 23% VAT that is 30.75% of the amount excluding VAT. Section 7b finds it affordable per show with the allowances (question 12). | Agent |
| R33 | AR-O37 | Not a decision. The preferred creator-earnings commission stays 6% of the creator's eligible earnings after VAT and the split (about 29% of AskStage's net share of that revenue, so roughly "a quarter of our earnings"), for N months; N is open (question 13). | Agent |
| R34 | AR-O40 | **Decided.** (1) The hosting-payment commission is 25% of what the referred creator pays, VAT included ("gross"): €100 paid earns €25; it supersedes AR-P1's 6% and R8's after-VAT base for this stream. (2) The per-show person-minute allowance is 600 at the €19 bracket and 600 more at each higher bracket: 600 / 1,200 / 1,800 / 2,400 / 3,000 / 3,600; it supersedes R31's 500-minute steps. (3) Every commission window is 12 months; it supersedes AR-D1's six months for both bases. (4) The card-fingerprint refusal of self-referrals is specified now and built later; it is not a launch condition (question 16). | Agent (the owner's words are explicit) |
| R35 | AR-O40 | "On all" read as both bases: hosting payments for 12 months from the first completed paid show (AR-P3); creator earnings for 12 months, starting point open (question 13). The 6% creator-earnings rate remains AR-O37's preference, not restated in AR-O40. | Agent |
| R36 | AR-O41 | **Decided:** the creator-earnings commission is 10% of what the referred creator earns, i.e. their eligible payout after VAT and the 80/20 split; no VAT wording toward partners. €100 of audience spend at 23% VAT: creator €65.04, referrer €6.50, AskStage keeps €7.01 of its €13.51 net share (52%). Window 12 months (R34). Supersedes AR-P2's 6% and AR-O37's preference. The founding-AMA exclusion first recorded here is withdrawn by AR-O42 (R37). | Agent |
| R37 | AR-O42 | The founding creators' 0% platform share on their first AMA (B166, GTM Founding Creator Program) is dropped: every AMA uses the standard 80/20 split, and the referral commission needs no founding exception. R7, path 9 and question 2 lapse with it. Recorded on main as L29–L31 (DECISIONS.md, decisions.yaml; PR #768): L30 supersedes B166, and the GTM plan's Founding Creator Program now describes free show credits. | Agent |
| R38 | AR-O43 | Founding creators receive free show credits instead of the waiver: one show or a five-show pack (the exact grant per creator is the owner's). A free show is not a payment, so it earns its referrer nothing (as R14, R20); the creator's later paid shows and audience earnings earn under the standard terms. No commission rule, exception or temporary mechanism is added for founding creators. Cost: the running cost of the granted shows, at most €4.23 a show at the €19 bracket's allowance (€21.15 for five). | Agent |
| R39 | AR-O44 | Both 12-month windows (R34, R36) start when the referrer's code is recorded on the referred account ("Sonora" read as "as soon as"): for example at sign-up through the link, when the server stores it (R22, D13). The last valid link at the first New show still decides who the referrer is (R3, R25, D8); the year runs from the first server recording of that code on the referred creator’s account. Supersedes AR-P3's start at the first completed paid show and the open starting point of question 13; R18's 12-month lapse becomes redundant. L32 also preserves the first server timestamp for each code on that account when the same link is opened again. Historical browser timestamps alone cannot establish that date. | Agent |

### Superseded

| What | Superseded by | Scope |
|---|---|---|
| B177 (`DECISIONS.md:290`, verbatim above) | L28; AR-O14 | **In part.** "(no payment system)" no longer holds; nor does "After pilot" for links and attribution (R13; agent's reading of its effect). Outreach and content/SEO/case studies stand. The GTM row (`ASKSTAGE_GTM_PLAN.md:452`) carries a note for both parts. |
| AR-A8, the brief's €50 activation bonus (§6) and its review clause in §7 | AR-O1 | Whole, for now. When he decided, at the €9 floor a fake second identity gained €15.76 per bonus, and 50 bonuses (€2,500) were 3.6 times the €700 budget. |
| AR-A5's "Approved external influencers" and "Other approved creator-acquisition partners": approval before a partner gets a link | AR-O2 (option (b) as put: "Self-service, reviewed afterwards") | **In part.** Influencers, agencies and partners remain referrers; the approval before a link is replaced by review after the fact, and identity and agreement before the first payout (R2). |
| The brief's §8 interim ledger and "credit toward future show payments" | AR-O10 | Whole: one balance, no separate credit. |
| The brief's §8 "show fees paid using referral credits may generate referral commissions" | AR-O11 | Whole: a balance-paid fee is a normal payment. |

## Recommended Direction

Everything not quoted from the register is the agent's proposal or reading. Historical cost and abuse examples below retain their original assumptions. Use R34, R36–R39 and [decisions L29–L32](https://github.com/sneat-co/backstage/blob/main/docs/askstage/DECISIONS.md) for the agreed rates, bases and window.

### 1. What is paid, to whom

| Stream | Base | Rate | Status |
|---|---|---|---|
| Show payments | VAT-inclusive hosting payments by the referred creator. Count paid packs and plans per eligible delivered show. Extensions remain open (question 8). | 25% | R25, R34 |
| Creator earnings | The referred creator’s eligible earnings from boosts and tickets after applicable VAT and the platform split. Founding creators follow the same rule. | 10% | R36–R38, boosts at MVP launch under L33, tickets in P6 |

Paid by AskStage on top of what the creator receives (AR-A3), one rate for everyone (R6). A commission is owed from the first eligible payment and paid once payouts exist and the advisers have answered (R19, R5). No activation bonus (R1). A free show or plan (R14, R20) is not a payment and earns nothing.

### 2. The calculation base

**Terms.** *Paid*: what the buyer pays, VAT included. *After VAT*: paid less the VAT Paymentus records for that payment; the rate comes from the provider's tax calculation on the buyer's address and tax ID (`direct-service-charge/README.md`, VAT section). *Eligible*: settled, delivered and not refunded (R12).

**Illustrative assumptions:** VAT 23%; standard-EEA card fee 1.5% + €0.25 per payment; audiences top up €20 at a time; AskStage bears audience card fees; per-show fees continue next to the 20% share once audiences pay (C06 deferred that question, so this is an assumption); a question page serves 2,000 open pages (300 for the €9 show); **no video questions** (their cost is the sensitivity under 2a); €1 = $1.07. Every figure is computed unrounded and rounded once. These are scenario inputs, not a current provider quote. **Documented costs included for show checkouts:** Paymentus `23cb3af`, `direct-service-charge/README.md`, P16 prices automatic tax at 0.5% where registered and post-payment invoices at 0.4% (US$2 cap); its Receipt section requires that invoice. The card-funded show-checkout examples therefore deduct a further 0.9% of the gross payment, assuming tax registration applies and the invoice cap is not reached. Disputes add €20 on receipt and a separate €20 when countered (the counter fee is returned on a win); section 6 includes those conditional costs. Future audience top-ups are not the direct show-checkout flow: their baseline below includes the stated card fees only, with a separate 0.9% tax/invoice sensitivity if that same pricing applies. Provider charges for other card classes, currency conversion, payout charges, support and fraud operations are excluded; the tables are contribution-margin scenarios, not full profit forecasts.

#### 2a. Show payments

| Show price | After VAT | Margin before commission | Commission | Commission ÷ margin |
|---:|---:|---:|---:|---:|
| €9 | €7.32 | €2.57 | €0.44 | 17.1% |
| €19 | €15.45 | €9.58 | €0.93 | 9.7% |
| €39 | €31.71 | €25.36 | €1.90 | 7.5% |
| €59 | €47.97 | €41.14 | €2.88 | 7.0% |

Margin = after VAT − card fee − 0.9% tax/invoice fees on the gross payment − €3.99 room and stream (`show-length-limit/README.md:53`) − question page ($1.25 ≈ €1.17 at 2,000 pages, $0.31 ≈ €0.29 at 300; `PHASED_PLAN.md:294`). At 50,000 open pages ($19.76 ≈ €18.47) a €39 show's margin falls to €8.06 and commission ÷ margin rises to 23.6%.

**Sensitivity: video questions** (proposed, priced as $0.16 / $1.18 / $5.09 a show at 300 / 2,000 / 50,000 pages, `VIDEO_QUESTIONS_SHEET.md:358`, counted in `PHASED_PLAN.md:294`): €0.15 / €1.10 / €4.76. With them the margins above are €2.42 / €8.48 / €24.26 / €40.04 and commission ÷ margin 18.1% / 10.9% / 7.8% / 7.2%; at 50,000 pages the €39 show's margin falls to €3.31 and commission ÷ margin rises to 57.5%.

**Multi-show plans:** the owner decided **per show held** (R25), but did not choose the denominator. **Agent's recommended proposal, not approved: fixed capacity** (open question 9). At purchase, divide the eligible after-VAT plan amount by the plan's defined number of shows; each delivered show receives one fixed share. Examples before cent allocation: €0.41 a show for the €34 pack of 4, about €0.40 for the €81 pack of 10 or €33 four-show period, €0.37 for a €92 twelve-show year, and €0.2634146 for the €27 five-show pass. The underlying plan definitions remain subject to contradiction 6; this does not introduce or approve those plans.

For the €27 pass, the full unrounded commission is €27 / 1.23 × 6% = €1.3170732. Cumulative commission after 1/2/3/4/5 delivered slots, rounded to cents, is €0.26 / €0.53 / €0.79 / €1.05 / €1.32; each slot earns the difference from the previous cumulative total. Thus three delivered shows earn €0.79, even if the remaining two later expire unused; five earn €1.32. No already-delivered show's allocation changes when another show is used. This cent-allocation proposal also needs approval; Paymentus owns recording and idempotency, not an AskStage ledger.

**Expiry, window and refunds under that proposal:** unused slots expire under the purchased plan's own terms and earn nothing, with no redistribution or carry beyond the approved plan entitlement. Only slots delivered inside the referral window earn; later deliveries do not reopen that window. A plan bought near its end therefore cannot earn commission on future out-of-window shows. A refund of unused shows retains the pay-as-you-go price for held shows (`STORAGE_SHEETS.md:60`), but does not increase their original allocated commission: one held show from a €34 pack stays about €0.41, not €0.44, when €9 is retained. If a goodwill refund or chargeback reduces the net retained amount below the originally allocated delivered amount, section 2c's reduction/cancellation applies; it is not an unused-slot refund. Approved refund allocation must cap the retained commission base at both the original eligible allocation and the actual after-VAT retained amount. Alternative final-usage allocation and its required reconciliation are exposed in question 9; until chosen, plan commission mechanics must not be built or promised.

**Shows paid from the balance, partly by card, or upgraded** (R24): pending Paymentus design. An upgrade's extra payment counts as a show payment (agent's reading). The base for the part paid from the balance depends on how VAT applies to balance spending (D-120 (a) puts VAT at top-up; adviser question, open question 1).

**What AskStage needs from Paymentus** to compute the base: the after-VAT amount kept on each payment. Today's product feedback carries only gross amounts (section 7, NEEDED).

#### 2b. Creator earnings, and why "4.8% of gross" is not universal

The referred creator's audience spends €100.00 on boosts in a month: after 23% VAT €81.30; the creator's payout at 80% is **€65.04**, unchanged by the referral (AR-A3); AskStage's 20% is €16.26, less €2.75 card fees on five top-ups, €13.51; the **commission, 6% of €65.04, is €3.90**; AskStage keeps €9.61. If future audience top-ups also incur the 0.5% tax and 0.4% invoice fees, that falls by €0.90 to €8.71; the commission is unchanged. This conditional sensitivity is not a claim that the unbuilt audience checkout already uses those services.

| Case | Commission on €100 paid |
|---|---:|
| 23% VAT | €3.90 |
| 19% VAT | €4.03 |
| No VAT (reverse charge, or outside VAT) | €4.80 |
| 23% VAT, card fees taken before the split (one reading of C06) | €3.77 |
| Founding first AMA, as if 80% (R7) | €3.90 |

So 6% × 80% = 4.8% holds only when "gross" means revenue after VAT and before the split, with no fees taken out first.

#### 2c. Refunds and chargebacks

- Before payout a refund or chargeback cancels the commission on that payment; after payout AskStage absorbs it; a show refunded before it runs earns none (R12). Paymentus lets a product lower or cancel a named earning until its payout's dispatch has started (`payee-payouts/README.md`, REQ earning-changes).
- *The event* (open question 9; default): a show fee counts once the show is delivered (D12: 10 minutes live), as CommittedMe pays mentors at the call (MP-5).
- *Agent's proposal, partial refunds* (goodwill, `direct-service-charge/README.md:39`): the base is what was kept. A €39 show with €10.00 refunded keeps €29.00, €23.58 after VAT, commission €1.41 instead of €1.90.
- A commission that is cancelled after it was released and spent: section 6, path 3, and open question 6.

### 3. Attribution and the commission window

1. **The link** is an Invitus invite of type `referral` (R16), self-service for every signed-in person (R2, R15). Before sign-in, a link is checked through a public, rate-limited resolve that shows the referrer's first name only and answers every refusal with one uniform "not found", as CommittedMe's does (`growth.md:91-94`; agent's proposal).
2. **Before sign-up** the browser keeps the list of referral codes seen, up to about 10 (R22), and nothing else (R26).
3. **On the server** every link received is stored on the person's record, `users/{userID}/ext/invitus/products/askstage` (R21; fields to be shown, S22). At **creator registration**, the account's first "New show" (R25), the last valid link is credited and fixed (R3); the earlier ones stay stored for disputes (R22).
4. **The referred creator** is the account (R25): the payments that account makes for any show in any Space, and later the earnings paid to it. A co-organiser's payment for the referred creator's show earns nothing.
5. **Commission window (L32, R39).** Both bases run for 12 months from the moment the referrer’s code is recorded on the account, for example when the server stores it at sign-up through the link. Eligible paid shows earn when delivered within the window. No separate attribution lapse applies. D8 still fixes who the referrer is at the first New show (last valid link); that referrer’s year runs from when their own code was recorded.
6. **Team and Space invites** (R25, R26): when a person claims a team or Space invite, Invitus adds the inviter to that person's stored list at claim time, as it stores any link; whether the person was new to the product, and so whether the inviter can be credited, is AskStage's check at creator registration, with the same last-valid-link rule (agent's proposal: this keeps the product rule out of Invitus, section 8). What "new to the product" means, and whether an invited admin's "New show" in the inviter's Space is that account's creator registration: open question 5. The inviter's own Space: open question 4 (path 11). The invite's security code is never kept in the browser; the browser's list holds referral codes only, and a referral invite has no security code.

Example: on 3 January creator C opens influencer X's link, then creator R's; on 10 January C presses "New show": R is credited, X's link is kept on C's record. C runs two free text shows (nothing earned). Both windows started on 10 January. C’s first paid show on 20 February can earn hosting commission. A paid show delivered 13 months after 10 January falls outside the window.

**What section 3 needs from Invitus and the shared sign-up** (none exists today; section 8 describes what does):

| Need | Today | State |
|---|---|---|
| The browser's list of referral codes is sent at sign-up and reaches the server | The invite does not reach the shared sign-up; CommittedMe's own routes carry `{invite, pin, source}` after sign-in (`growth.md:91-96`) | **NEEDED** |
| A public, rate-limited resolve for a generic `referral` type (first name only, uniform "not found") | CommittedMe's resolve serves `cm_*` types only (`committedme_cm_invites.go:360`) | **NEEDED** |
| A self-service mint for every signed-in person | Product-owned types are minted only through the in-process reserved-ID call (`create_mass_invite.go:105`, `reserved_mass_invite.go:52`) | **NEEDED** |
| The per-person list of links at `users/{userID}/ext/invitus/products/{productID}` | Location approved (AR-O23); fields not yet shown (S22) | **NEEDED**, fields to the owner first |
| A claimed team or Space invite adds its inviter to that list, with no product rule in the claim path | No such step; the per-person list does not exist yet | **NEEDED** |

### 4. Who can refer, and payouts

Anyone signed in gets a link (R2): existing creators with or without paid shows (AR-A5, AR-A6), influencers, agencies, partners and viewers (R15). Viewers referring viewers earn nothing (AR-A7). Partners are reviewed after the fact: an administrator can void a referral or freeze a commission.

**Payout terms, the same for all** (R4): identity checked and agreement accepted before the first payout; 30-day hold per earning (its length: open question 3); manual monthly run; EUR; minimum EUR 100. A balance below the minimum stays owed and visible (R11) and can pay for shows (R9).

**What EUR 100 means** (activity levels of section 7a; illustrative): activity begins **1 January 2027**, daily earnings are an equal fraction of that calendar month's total, delivery and accrual occur that day, and the manual run is at the end of each calendar month's last day in UTC. An earning is payable only after its own 30-day hold and the other payout gates. Real runs use actual release timestamps, not these monthly approximations.

| Referrer brings | Earned a month | First month EUR 100 is earned | First eligible payout run in this dated example |
|---|---:|---|---|
| 1 high-activity creator | €54.24 | February (month 2) | 31 March 2027 (month 3; €110.24 released) |
| 14 medium-activity creators | €106.54 | January (month 1) | 31 March 2027 (month 3; €216.51 released) |
| 1 medium-activity creator | €7.61 | never (€45.66 in six months) | — |
| 1 low-activity creator | €0.44 | never (€2.63 in six months) | — |

At 28 February, only January's first 29 of 31 daily portions have cleared 30 days. For 14 medium creators that is €106.5365854 × 29/31 = **€99.66**, below the minimum; an asserted February payout would be wrong. A different start date or run calendar can change the first eligible month.

Before P2 exists (MVP, show payments only): one medium creator earns the referrer €3.71 a month (€22.24 in six months; 27 such creators reach EUR 100 in one month), one high creator €15.22 a month (€91.32 in six months, never EUR 100 alone).

### 5. Referrer view: proposed disclosures, gated pending approval

A referrer has no identity check before the first payout (R2). B176 requires authorization before disclosing creator earnings; CommittedMe's REQ referral-dashboard (`referrals.md:189–197`, integration branch) is evidence to inspect, not approval to disclose AskStage customer activity.

- **Candidate view, not authorized:** a named list of referred paying creators, registration or first-paid-show month, window-end month, conversion counts, lifecycle states, commission totals by month/status, commission-related balance changes and payout history. None of these may ship merely because it appears in this idea.
- **Never proposed for this view:** a creator's payment records, price level, plan, earnings, refunds or reasons; per-show or per-creator amounts. Even aggregation is not sufficient privacy protection: with one recipient of a link, a count or status reveals that person's conversion; monthly totals divided by 6% can reveal payments/earnings; an eligibility change can disclose a refund or dispute.
- **Interim gate, agent's recommendation awaiting owner decision (questions 1 and 10):** until disclosure/authorization is settled, the referrer sees only their own link, static program terms and a generic notice that reporting is awaiting approval. No referred customer's name, existence, count, registration/conversion date or month, window dates, activity, eligibility/status changes, commission amount or commission-derived balance/payout change is disclosed, through the UI, API, notifications, export or Paymentus statement. Hiding a column while returning it from an API does not satisfy the gate. No customer-identifying dashboard fields or visibility rules are implemented before their storage/disclosure approval.
- **What the referred creator is told:** a proposed notice before their first paid show, including team-invite attribution, explaining who receives credit and what that referrer may see. Exact disclosures and authorization must be decided with the advisers; this is not existing consent.
- **Money meanwhile:** the obligation remains owed from the first eligible payment (R19). Recording it in Paymentus needs the approved earnings capability and storage; no amount becomes spendable or payable until the adviser/payment gates permit it (R5). This does not create another balance or change existing unrelated wallet money. The visibility restriction itself remains a proposed interim term for explicit approval, including its interaction with R11's owed-and-visible balance direction. Until resolved, no referral reporting surface is enabled.

The eventual approved rule must apply to every surface above, including Paymentus statements, not just the AskStage dashboard.

### 6. Abuse and loss paths

The owner's question "What abuse?" (AR-O2) has this answer: faking a creator does not pay on show payments at any VAT rate when the payer bears the payment, nor on audience spend that carries VAT. Three paths pay: path 9 (a founding first AMA with untaxed audience spend), path 10 (a payment the payer gets back after the commission is released) and path 11 (a team invite as a standing rebate on the inviter's own shows). The other paths are leaks or losses; paths 2 and 4 are bounded per payment, not in total.

| # | Path | Size | Handling |
|---|---|---|---|
| 1 | Fake referred creator: pay for a show to earn its commission | €20.50 of show fees (or €25.63 of audience spend) per €1 of commission; €19 paid returns €0.93 | Does not pay while the payer bears the payment; a payment the payer gets back is path 10 |
| 2 | **Self-referral as a rebate:** a creator registers through a second account's or a friend's link, or a ring (A→B→C→A), and pays for shows they would pay for anyway. Spending from the balance needs no identity check and no minimum; cash can go out through a relative with their own identity | On show payments at most 6% after VAT, 4.88% of the price (€0.93 on €19); a loss only where the show already loses (section 7a) | Same account refused; mutual pair refused (R18); card-fingerprint match needs the card fingerprint from Paymentus (NEEDED; CommittedMe has the same gap, M4, `billing.go:39-42`); after-the-fact review. Whether to accept it for the pilot as a bounded discount: open question 7 (default yes) |
| 3 | **Spend, then cancel:** a commission is released after 30 days, spent on a show, then its payment is refunded or charged back before payout, so R12 cancels money already spent | Example: C's €59 show earns R €2.88; on day 31 R spends it toward a show; on day 40 C's card issuer charges the €59 back; cancelling leaves R's balance at −€2.88 | Under the fixed-capacity proposal (2a, question 9), unused-slot refunds do not increase already delivered earnings; the alternative final-usage option explicitly reconciles them. Chargebacks and goodwill refunds remain. What a cancel does to spent money is a product term first: open question 6 (default: a commission is cancelled only while held; once released, AskStage absorbs a later refund). The wallet cannot go negative today: a spend or withdrawal above the balance is refused (`wallet_move.go:172-181`). Open question 3 (a) reduces the exposure but does not eliminate later disputes |
| 4 | **Refund or chargeback after payout:** card disputes can come months after the 30-day hold | AskStage absorbs it (R12): €48.78 of paid commission per €1,000 of disputed show fees, €39.02 per €1,000 of boosts, plus original provider charges and €20 per received dispute (another €20 if countered); amounts and dispute counts must both be modelled | No rate data; reported monthly. Not bounded by the 30-day hold, which is shorter than the card dispute window: open question 3 |
| 5 | **End-of-window plan**, had plans counted at payment: a plan bought on the window's last day would earn in full for shows held after it | Yearly plan €4.49; five €81 packs €19.76 | Closed: plans count per show held (R25) |
| 6 | **First purchase dropped**, had plans counted at payment: a plan bought before the first paid show would fall outside the window | Up to the whole plan's commission | Closed: plans count per show held (R25) |
| 7 | **Last-link capture:** a later link replaces an earlier influencer's, also for creators AskStage's own outreach found | The owner's rule (R3, R18) | All links stored for disputes (R22) |
| 8 | **Window reset:** a creator opens a new account through a link to start another 12-month window | As path 2 | As path 2; existing paying creators refused. A team invite goes around that refusal: path 11 |
| 9 | **Founding first AMA with untaxed audience spend** (once P2 or P6 exists): a founding creator (0% platform share on the first completed AMA, B166), an audience payer and a referrer act together; the audience spends without VAT (reverse charge or outside VAT, section 2b), while the creator still pays the scenario's €9 VAT-inclusive show fee at 23%; the creator receives all audience spend back and the referrer earns 6% of a payout computed as if 80% (R7) | €3,000 of boosts plus a €9 show: the creator gets €3,000.00 back, the referrer €144.44 (€144.00 audience commission + €0.44 after-VAT show commission), the group gains **€135.44**; AskStage pays that commission plus €82.50 of audience card fees, before the show's running/card/tax/invoice costs; the conditional 0.9% audience fee sensitivity adds €27. Gain = 4.8% of the spend − (€9 − 6% × €9 / 1.23), approximately 4.8% of the spend − €8.56. Break-even is €178.353658…; spend priced in cents is profitable from €178.36; once per founding creator, unbounded in the spend. With audience spend also carrying 23% VAT, the same group loses €452.46: €3,000 / 1.23 + 6% × 80% × €3,000 / 1.23 + 6% × €9 / 1.23 − €3,000 − €9 = −€452.463414…, rounded once | Open question 2, to be decided before audience commissions are enabled |
| 10 | **Payment got back after the hold:** a stolen card, or a payer who disputes after the 30-day hold, so the payer pays nothing. Day 0: a fake creator's show is paid and delivered. Day 30: commission released and spendable, with no identity check or minimum. A later dispute may reverse the payment, including after the usual 120-day window (P11 is not an absolute deadline) | Per €1,000 of show fees the referrer gains €48.78 plus the shows. Assuming lost disputes, retained original card/tax/invoice charges, VAT reversal and a €20 received-dispute fee: loss is **€29.70 per €59 show** and **€25.18 per €9 show**; countering adds another €20 each unless returned after a win. At €9 and 3 video shows/account/day for 30 days: 90 shows, €810 fees, €39.51 commission gained, **€2,266.63 lost** before countering (€4,066.63 if all 90 are countered and lost). This is €459.34 original commission/running/card exposure + €1,800 received-dispute fees + €7.29 tax/invoice fees, summed unrounded. Fee retention other than the documented original processing fee is a conservative scenario assumption, to be checked against actual settlement. €59 requires an accepted 10M+ channel. Shows must run 10 minutes live (D12); cash needs identity, agreement and EUR 100 | Open question 3: proposed 120-day hold measured from delivery reduces exposure; it does not prove all dispute rights have expired. Keeping 30 days accepts greater timing exposure. Neither limits fake-account count or total loss |
| 11 | **Team invite as a standing rebate:** a Space owner whose window has ended, or who was never referred, invites a new teammate (real, or a second account) as admin, and that account pays for the Space's shows. Under R25 (1) and (4) the inviter earns on their own Space's fees. Nothing refuses it: not the same account, not a mutual pair, not an existing paying creator; with a real teammate it is within the rules as written | 6% after VAT, 4.88% of each fee, for six months, again with each new teammate account: 4 shows a month at €19 return €3.71 a month (€22.24 in six months); 8 at €39 return €15.22 a month (€91.32) | Open question 4 (default (a): no commission on payments for shows in a Space where the referrer is owner or admin) |

### 7. One balance and the Paymentus capabilities

A commission lands in the person's one balance, is spent on shows or paid out (R9, R10). Paymentus decides how. The owner has **not** answered the Paymentus payouts screen (the monthly earnings record, the payout terms record, the change to the withdrawal rule): those are proposals in PR 201, not decisions.

| Capability | Paymentus today | State |
|---|---|---|
| A commission is an earning, held, released, cancelled or frozen before payout | `payee-payouts` REQ commercial-facts, hold-and-release, earning-changes, earning-freeze; PR 201 REQ earning-kinds | Spec, not implemented; PR 201 proposal |
| The earning lands in the one balance, the shared Sneat wallet; only released money is spendable or payable | PR 201 REQ one-balance (supersedes REQ paid-outside-the-wallet) | One balance is decided (AR-O10); its earning/release implementation and storage remain proposals needing approval |
| Payout from the balance | Wallet withdrawal capped by cumulative top-ups (CashOut ≤ CashIn, `wallet_move.go:183-185`); the check does not know where the money came from, so earnings can be withdrawn only within unused top-up headroom, and a referrer who never topped up has none (a top-up of €100 spent, then €50 of earnings, can still be withdrawn). A deliberate earnings-withdrawal design is still needed | PR 201 OQ-12, not answered |
| Payout terms: hold, monthly run, EUR, €100, identity and agreement (R4); the hold's length per open question 3 | `payee-payouts` REQ product-terms, withholding, payout-details | Spec, not implemented |
| **After-VAT kept amount per payment, for the base** | PR 201 REQ commission-after-vat says the product takes it from the charge record, but a product cannot read that record; product feedback carries only "states, amounts paid, returned, owed" (`direct-service-charge/README.md:1353-1376`), and a reverse charge is confirmed days later (`reverse_charge_pending`, `:766`) | **NEEDED:** the feedback summary gives the after-VAT amount kept (net less refunds' net shares) and the final tax status |
| **Cancelling a commission already spent** (path 3) | Not defined; the wallet refuses a spend or withdrawal above the balance (`wallet_move.go:172-181`), so a balance cannot go negative today | **NEEDED** once open question 6 sets the term |
| **Show paid from the balance, or from balance and card in one purchase; a mismatched card payment into the balance; upgrades** (R24) | Direct charge is card-only, "never through a wallet" (`:15`, `:213`); a design note for paying from the one balance with the card covering the rest is in review (backstage PR 733, not approved) | **NEEDED**, design pending |
| **Card fingerprint per payment** (path 2) | Not exposed | **NEEDED** |
| **Statement lines for commissions show monthly totals, not per payment** (section 5) | PR 201: a statement line names each earning's kind and product | **NEEDED**; until disclosure approval, no commission-derived amount or customer-identifying field/state on any surface (section 5 gate) |
| Closure: balances stay owed and visible (R11) | REQ closure | Spec; terms after the lawyer |

### 7a. Financial sustainability

No margin cap (AR-A9). Activity levels are assumptions (boosts and tickets are not built): **low** 1 show a month at €9, no audience; **medium** 4 shows a month at €19 and €100 audience spend; **high** 8 shows a month at €39 and €1,000 audience spend. Refunds and chargebacks are not modelled as a rate (no data).

| Activity | AskStage revenue after VAT, a month | Margin before commission | Commission | AskStage keeps | Commission ÷ margin | Six months: commission / keeps |
|---|---:|---:|---:|---:|---:|---:|
| Low | €7.32 | €2.57 | €0.44 | €2.13 | 17.1% | €2.63 / €12.79 |
| Medium | €78.05 | €51.84 | €7.61 | €44.23 | 14.7% | €45.66 / €265.39 |
| High | €416.26 | €338.01 | €54.24 | €283.76 | 16.0% | €325.46 / €1,702.57 |

Totals scale with the number of referred creators. If audience top-ups additionally incur the 0.9% tax/invoice sensitivity, the monthly medium/high margins and amounts kept each fall by €0.90/€9.00; six-month amounts kept fall by €5.40/€54.00. With video questions on every show (2a sensitivity) the margins are €2.42 / €47.43 / €329.18 and commission ÷ margin 18.1% / 16.0% / 16.5%.

**Where a referred creator still costs AskStage money:**

| Case | Before commission | Commission | Result |
|---|---:|---:|---:|
| Founding first AMA, €1,000 audience spend, as if 80% (R7); audience-only, before any hosting fee | −€27.50 (card fees, 0% share) | €39.02 | −€66.52 |
| €9 show at the worst legitimate running cost (€9.64 video + €0.29 page, `show-length-limit/README.md:59`), including card/tax/invoice fees | −€3.08 | €0.44 | −€3.52 |
| €27 pass with all 5 shows used (€4.28 each), including card/tax/invoice fees once on the pass | −€0.35 | €1.32 | −€1.66 |
| €19 show paid wholly from the one balance, previously funded by commissions (AR-O11): cash-outflow sensitivity only, not full accounting profit; commission base after 23% VAT remains an adviser question | −€5.16 (running cost; no new card cash) | €0.93 | −€6.09 cash movement |

The founding audience-only loss is €75.52 if the conditional 0.9% audience tax/invoice charges also apply. The balance-payment row excludes any future balance-path provider fees and does not count the liability reduction when money in that same balance is spent; Paymentus has not designed that purchase path yet. It must not be read as a separately tracked referral balance or a full profit calculation.

A free show costs its running cost: €4.28 at €9, €5.16 at €19 (R20); a free pack of 10 at €9, fully used, €42.80 (R14). With video questions: €4.43, €6.26 and €44.29. Any fixed fee per deal comes from the approved budget with the owner's approval.

**Risks.** (1) The founding benefit and the earnings commission combine into a loss on the first AMA, and into a gain for a colluding group when the audience spend carries no VAT (path 9, open question 2). (2) The €27 pass and the worst-case €9 show lose money before commission. (3) The show-length source estimates €8.50 from the VAT-inclusive €9 using about €0.50 processing and no VAT deduction. Under this idea's exact scenario, €9 / 1.23 − €0.385 card − €0.081 tax/invoice = €6.85 before running costs, or €2.86 after the €3.99 room/stream cost and before the question page. (4) No funding line beyond "funded from AskStage's revenue" (CommittedMe has a growth pool, `mentor-referral-economics.md:214`). (5) Everything about money waits on Paymentus work (section 7). (6) Large audiences: at 50,000 open pages commission ÷ margin on a €39 show is 23.6%, and 57.5% with video questions.

**Optional safeguards, for future consideration, not adopted:** no commission on a show whose running cost is above the 50% limit; a monthly report of commission ÷ margin per referred creator (a report, not a cap).

### 7b. A 20% rate and per-tier allowances (19 November 2026)

Agent's analysis for AR-O32 to AR-O36; nothing here is approved until the owner confirms it (open questions 12 to 14).

**What 20% is of.** The referred creator's eligible payments to AskStage for hosting shows, excluding VAT (R8): single shows, packs and subscriptions per show held (R25), shows paid from the balance, extensions (question 8). **Example: the referred creator pays €100 excluding VAT; the referrer earns €20.** Not 20% of the VAT-inclusive price, not of audience spending, not of AskStage's margin.

**Inputs.** Current prices from `spec/features/askstage-show-payments/README.md` (single show €19–€69 by audience bracket; packs and plans per show: single price less €4, €8, €10, €11). 23% VAT inside the price; card 1.5% + €0.25 a payment and 0.9% tax and invoice fees (section 2); €1 = $1.07. Running cost per R30: participant-minutes at $0.004 and the stream at $0.015 a minute for 122 minutes (askstage `show-length-limit/README.md`); recorded questions about $0.03 a recorded minute (speech, AI text and server steps of `VIDEO_QUESTIONS_SHEET.md` at its 20-second average clip, about $0.02 a minute, rounded up for storage and plays). A typical show (5 people, 2 hours, about 7 recorded minutes) costs about €4.19.

**Allowance per show (R31; superseded in part by R34: 600 person-minutes plus 600 per bracket).** Person-minutes count everyone in any room, the host and pre-live included. Each paid 30-minute extension (€4) adds 250 person-minutes (agent's proposal). The video sheet's own limits (300 held clips, 5 recordings a person) stay.

| Single-show price (audience) | Person-minutes | Recorded minutes (proposal) | Most a show can cost | As % of the single-show price excl. VAT |
|---|---:|---:|---:|---:|
| €19 (up to 999) | 500 | 10 | €3.86 | 25% |
| €29 (1,000–9,999) | 1,000 | 20 | €6.01 | 25% |
| €39 (10,000–99,999) | 1,500 | 30 | €8.16 | 26% |
| €49 (100,000–999,999) | 2,000 | 40 | €10.31 | 26% |
| €59 (1M–9,999,999) | 2,500 | 50 | €12.46 | 26% |
| €69 (10M and more) | 3,000 | 60 | €14.61 | 26% |

With 12 people at once, 500 person-minutes is about 40 minutes of a full room, or a host plus three people for two hours.

**What AskStage keeps per show, allowance fully used** (after VAT, fees, running cost and commission):

| Price | Single show at 20% | Single show at 30% | Monthly plan at 20% | Monthly plan at 30% | Monthly plan: cost as % of its price excl. VAT |
|---|---:|---:|---:|---:|---:|
| €19 | €7.79 | €6.25 | €1.13 | €0.48 | 59% |
| €29 | €11.91 | €9.55 | €5.25 | €3.78 | 41% |
| €39 | €16.02 | €12.85 | €9.36 | €7.08 | 36% |
| €49 | €20.14 | €16.15 | €13.47 | €10.38 | 33% |
| €59 | €24.25 | €19.45 | €17.59 | €13.69 | 32% |
| €69 | €28.36 | €22.75 | €21.70 | €16.99 | 31% |

Per €100 excluding VAT, at a typical show cost: €19 single shows (6.5 shows) leave a margin of about €68.32, so €48.32 after a €20 commission (€38.32 at 30%); €39 single shows (3.2 shows) €83.05, so €63.05 (€53.05); the €19-bracket monthly plan (15.4 shows at €8) €32.27, so €12.27 (€2.27).

**Findings.**

1. With the allowances, no show at any price or plan loses money before or after a 20% or a 30% commission. The thinnest case is the €19-bracket monthly plan used to its full allowance: €1.13 kept at 20%, €0.48 at 30%; its running cost (59% of its price excluding VAT) is over the owner's 50% limit (`STORAGE_SHEETS.md` decision 5a) before any commission: the marketing expense of R31.
2. **30% is affordable but not recommended** (open question 12): (a) on the smallest bracket's plans it leaves almost nothing (€0.15 at a typical show on the monthly plan); (b) self-referral (path 2) becomes a discount of 24% of the VAT-inclusive price, against 16% at 20% and 4.9% at 6%, before Paymentus exposes a card fingerprint; (c) published 25–30% programmes of streaming tools are on subscriptions with higher gross margins than a show with a live room; (d) AR-O32 sets 20% as the ceiling.
3. **The creator-earnings base cannot carry 20%.** On €100 of audience spend: €81.30 after VAT, the creator's €65.04 (80%), AskStage's €16.26, €13.51 after card fees on €20 top-ups. 20% of the creator's earnings is €13.01 and leaves €0.50; 30% loses €6.00; break-even is 20.8%. Keep 6% of the creator's earnings (€3.90, 29% of AskStage's net share) or define it as a share of AskStage's net share (20% of it: €2.70) (open question 13).
4. Without allowances, the cost of the busiest legitimate show (12 people from a 90-minute pre-live, recording on, 300 clips: about €17.86) exceeds the €19 single show's revenue after VAT and fees; the allowances are what bound the €19 and €29 brackets.

**Caveat on the question page** (R30): `STORAGE_SHEETS.md` prices it at $0.31 / $1.25 / $19.76 a show at 300 / 2,000 / 50,000 open pages, about $0.0004 a page, mostly polling requests and a week of tabs open before the show. Negligible below a few thousand open pages; at the largest shows it is several euros and is not covered by the allowance.

**Decided (AR-O40, R34): 25% of the VAT-inclusive amount, 12 months, allowances of 600 person-minutes plus 600 per bracket.** Per show at 23% VAT with the allowance fully used (most a show can cost: €4.23 / €6.76 / €9.28 / €11.80 / €14.33 / €16.85; recorded minutes as proposed below), AskStage keeps:

| Price | Single | Five-pack | Ten-pack | Weekly plan | Monthly plan |
|---|---:|---:|---:|---:|---:|
| €19 (600 person-minutes) | €5.76 | €3.80 | €1.67 | €0.55 | €0.06 |
| €29 (1,200) | €8.62 | €6.67 | €4.54 | €3.42 | €2.92 |
| €39 (1,800) | €11.49 | €9.53 | €7.40 | €6.29 | €5.79 |
| €49 (2,400) | €14.36 | €12.40 | €10.27 | €9.16 | €8.66 |
| €59 (3,000) | €17.22 | €15.27 | €13.14 | €12.02 | €11.52 |
| €69 (3,600) | €20.09 | €18.14 | €16.00 | €14.89 | €14.39 |

At 27% VAT the €19 monthly plan at full allowance is −€0.15 a show and the weekly plan €0.32: the bounded marketing expense of R31. A typical small show (host and four people for two hours, about 610 person-minutes) sits at the edge of the €19 allowance; whether the host's own minutes count is open in question 14. The earlier analyses below are kept for the record.

**Earlier analysis, AR-O38: 20% of the VAT-inclusive amount.** Per show, AskStage keeps (allowance fully used / typical show):

| Price | Single show, 20% incl. VAT | Single, 25% incl. VAT | Ten-show pack, 20% | Monthly plan, 20% | Monthly plan, 25% |
|---|---:|---:|---:|---:|---:|
| €19 | €7.08 / €6.75 | €6.13 / €5.80 | €2.59 / €2.27 | €0.83 / €0.50 | €0.43 / €0.10 |
| €29 | €10.82 / €12.64 | €9.37 / €11.19 | €6.33 / €8.16 | €4.57 / €6.39 | €3.67 / €5.49 |
| €39 | €14.56 / €18.53 | €12.61 / €16.58 | €10.08 / €14.05 | €8.31 / €12.28 | €6.91 / €10.88 |
| €49 | €18.30 / €24.42 | €15.85 / €21.97 | €13.82 / €19.94 | €12.05 / €18.17 | €10.15 / €16.27 |
| €59 | €22.04 / €30.31 | €19.09 / €27.36 | €17.56 / €25.83 | €15.79 / €24.06 | €13.39 / €21.66 |
| €69 | €25.78 / €36.20 | €22.33 / €32.75 | €21.30 / €31.72 | €19.53 / €29.95 | €16.63 / €27.05 |

(At €19 the typical show, 5 people for two hours, is above the 500-minute allowance, so it costs more than the capped show; see question 14.)

On €123 paid including 23% VAT (€100 excluding VAT): €19 single shows leave €68.32 before commission, €43.72 after 20% (€24.60) and €37.57 after 25% (€30.75); €39 single shows €58.45 and €52.30; the €19-bracket monthly plan €7.75 and €1.60.

- 20% including VAT is effectively 24.6% excluding VAT at 23%, about the cost of 25% excluding VAT. **25% including VAT (AR-O39)** is 29.25% / 30.75% / 31.75% excluding VAT at 17% / 23% / 27% VAT. With the allowances it is affordable on every price and plan: on the €19 bracket AskStage keeps €6.13 a single show, €2.04 a ten-pack show, €0.93 a weekly-plan show and €0.43 a monthly-plan show at 23% VAT (allowance fully used). The one loss found is a €19 monthly-plan show at 27% VAT that goes past the 500-minute allowance in a typical show: −€0.10, which question 14's allowance fixes. The smallest bracket's plans are then close to zero margin, the marketing expense of R31.
- The effective rate excluding VAT follows each buyer's VAT: 23.4% at 17%, 25.4% at 27%, and exactly 20% where no VAT is charged (reverse charge). The referrer sees one simple rule; AskStage's cost varies a little by country (AR-A4 applies: say "20% of what the creator paid", not a percentage of revenue).
- A self-referral at 20% including VAT is a 20% discount on a creator's own shows (question 16).
- Whether a commission computed on a VAT-inclusive amount raises its own VAT or self-billing questions is for the advisers (question 1).

### 8. Shared with CommittedMe

One mechanism for both Videoroomius products (R17): the link and the "who referred this person" record in **Invitus** (R16, R21); which link wins, the window and the base in each **product**; every money step in **Paymentus**; notices through the shared notifications (sneat-go's notificator today, S18).

**What Invitus has today:** product-owned target types `cm_referral`, `cm_group`, `cm_voucher` (`sneat-core-modules` `invitus/dbo4invitus/invite_dbo.go:19-38`), writable only through the in-process reserved-ID mint (`create_mass_invite.go:105`, `reserved_mass_invite.go:52`); CommittedMe mints one multi-use `cm_referral` invite per referrer, its ID an HMAC of kind, generation and targets (`sneat-go` `pkg/modules/commitius/committedme_cm_invites.go:133`, `MintReferralLink` `:227`, `genuine` `:324`, `ResolveInvite` `:360`); the invite does not reach the shared sign-up, CommittedMe's own routes carry `{invite, pin, source}` after sign-in (`growth.md:91-96`).

**Ask the owner first: CommittedMe behaviour that generalising would change.** AskStage needs none of these changes; each is a reason to add AskStage beside CommittedMe rather than move CommittedMe. *Built* means code on `commitius` `main`; *spec* means the mentor specification on the integration branch (`654f398`), not built; *decided* means a CommittedMe GTM ruling. Where they disagree, CommittedMe settles it, not this idea.

1. **Live link IDs.** Every `cm_referral` ID is an HMAC over the kind name, generation and targets with a key marked "never rotate" (`committedme_cm_invites.go:65`, `:133`, `:324-345`). Renaming the type to a generic `referral`, or changing key or framing, orphans every CommittedMe link already shared.
2. **Own-link handling.** CommittedMe silently ignores a customer's own code and gives the intro offer, so checkout succeeds (`commitius` `billing.go:31`, `:216-220`). A shared self-referral check that refuses would fail those checkouts.
3. **Choosing among candidates.** At the first paid period CommittedMe ranks referral, member group-invite and voucher candidates, keeps the highest reward, and voids on a fingerprint match or an existing customer (`referrals.go:104-136`). A shared "one attribution, last link" rule would replace that ranking.
4. **Where attribution is recorded.** CommittedMe records it in its own subscription transaction (`billing.go:184-229`). Moving it to `users/{userID}/ext/invitus/products/{productID}` is a CommittedMe storage change. The path is per product, so a person referred in CommittedMe can still be referred in AskStage.
5. **Which link wins.** CommittedMe members: first valid, at the first subscription (built, `growth.md:9-11`); CommittedMe mentors: last link before the first purchase (decided 2026-11-13, `mentor-referral-economics.md:243`), while the mentor spec says the earliest-recorded valid candidate wins between the member and mentor programmes, a later link of the other programme changing nothing (spec, `committedme-achievements-referrals/referrals.md:94`, D-63 (a)); the two CommittedMe sources conflict. AskStage: last valid link at creator registration (R3).
6. **Group invites as referrals.** A seated member's group link attributes a referral; a mentor's group link attributes nothing (`growth.md:71`).
7. **Member rewards as credit.** CommittedMe member rewards are credit: not cash, not transferable, at most 20% of each renewal (`growth.md:20`). In one wallet balance they would become spendable on anything and payable.
8. **Mentor payout rulings.** MP-2 (€200 minimum, floor €100), MP-12 (closure pays below the minimum), MP-17 (identity before hosting), MP-18 (chargebacks never touch mentor earnings), and the integration branch's "commission is cash, never wallet credit". PR 201 proposes a €100 minimum "for both products", which would change MP-2.
9. **Legacy short referral codes.** Checkout still accepts a stored short referral code (`GetReferralCode`, built, `billing.go:197-207`), beside the HMAC invite links. Generalising must keep those codes accepted; keeping the HMAC IDs (item 1) does not cover them.
10. **Mentor commission lifecycle.** A commission on each of the referred customer's first three paid periods, pending at payment, confirmed at the period's end unless refunded or charged back; after confirmation a refund or chargeback is a negative line on the next statement, carried forward and never collected (spec, `referrals.md:116-134`, D-62, D-132 (a)). AskStage's differs: six months from the first paid show, a 30-day hold, cancelled before payout, absorbed after (R4, R12). A shared mechanism keeps each product's lifecycle as its own terms.
11. **PIN verification.** Existing CommittedMe `ResolveInvite` compares the supplied PIN in constant time and refuses a mismatch (`sneat-go` `c422041ed7bd`, `committedme_cm_invites.go:360–367`). AskStage's proposed PIN-free referral codes must not remove or bypass this check for `cm_*` links or expose their security codes through the browser referral list.
12. **Member reward release.** Existing member referrals become pending when period 1 is paid; they become available only when **period 2 of that same attributed subscription** is paid (`commitius` `72dc23f14948`, `backend/cmapp4commitius/billing_charge.go:701–710`, `ReferralSubscriptionID == sub.ID`). AskStage's delivery-relative 30-day hold must not replace that paid-period event, and paying period 2 of another subscription must not release the reward.

**The challenge he asked for (AR-O25).** *Against* referrals in Invitus: Invitus answers "may this person join this Space or record"; a referral answers "who is paid for this customer", which is about terms, windows and money, none of them Invitus's. Putting attribution rules there makes every product's rules meet in one place (items 3 and 5 above differ already). *For:* the link machinery exists (mass invites, PIN, rate-limited resolve, `&src`), and Space invites bring new customers too (his example), so one place sees both kinds of link. *Agent's conclusion:* keep in Invitus only the link and the stored list of links per person and product, which he approved; keep "which link is credited", the window and everything about money in the product and Paymentus. That keeps his view and keeps Invitus free of money rules. His later answers fit it: a team invite counts as a referral (R25) and Invitus already holds both kinds of invite, with the security-code split kept (R26).

### 9. Influencer acquisition

The brief's model (AR-P8): AskStage approaches an influencer (only with the owner's OK, and he sends everything himself, `ASKSTAGE_GTM_PLAN.md:322-334`); offer; the influencer hosts an AMA about themselves and their audience, not an advert, and mentions AskStage naturally; publishes the recording on YouTube and invites `@AskStageTV` as collaborator (how that YouTube feature works was not checked); AskStage may feature it and publish authorised highlights; the influencer recruits creators with their link; successful creators earn them commissions.

**Offers, commercial options, never entitlements (AR-A12):** a free non-recurring plan, a single show or a pack, per deal (R14); for a pilot host, one free show through a promo voucher or code (R20; agent's proposal: a single-use Invitus voucher invite, as CommittedMe's `cm_voucher`, so no promo-code engine; contradiction 3); standard commissions; an optional fixed fee per deal (the brief's §10 "Optional fixed appearance fees", AR-P8), from the approved budget with the owner's approval; help producing the first AMA.

**Disclosure and content rights (required, AR-A12).** Whenever an influencer gets anything of value, the AMA, the video and its description say so, and the platform's paid-promotion setting is used where it exists; referral links are labelled. Written permission comes before featuring the video: where, which highlights, how long, attribution, withdrawal. Callers and guests must have agreed too (recording consent C04 open; clip rules U13 unwritten). **Legal wording is not written here.**

## Contradictions with existing specifications

| # | Where | Says | This idea | Which side wins |
|---|---|---|---|---|
| 1 | B177 (`DECISIONS.md:290`, `:684`; `decisions.yaml`) | Referrals "(no payment system)", "After pilot" | Paid program; links and attribution in the pilot | L28 and AR-O14, in part |
| 2 | `ASKSTAGE_GTM_PLAN.md:452` | Referrals "without a payment system" | Same | L28, in part; the note there now names both parts ("without a payment system", and "After pilot" for links and attribution) |
| 3 | B098 (`DECISIONS.md:216`), R9.13; P4 (`competitor-pricing-2026-11.md:141`, `:160`) | No promo-code engine, volume discounts or ticket-linked credits; B098 lifted for the 30-day pass only | A free plan per deal (R14); a free show by promo voucher or code for a pilot host (R20) | His answers of 2026-11-16 on this idea; the voucher mechanism must not become a promo-code engine (agent's proposal above) |
| 4 | `ASKSTAGE_GTM_PLAN.md:126` | "No free pilot shows, pilots pay." | One free show for a pilot host (R20) | AR-O21, later the same day: "pilots pay" was committed to the GTM plan at 07:41 UTC (`a299251b`); AR-O21 answers an item this idea first listed, citing that line, in its 13:59 UTC version (`06fdf826`), and was recorded at 15:07 UTC (`a30c5480`). The GTM line needs updating when the voucher exists |
| 5 | `payee-payouts` REQ paid-outside-the-wallet; `direct-service-charge/README.md:15`, `:213`; wallet REQ withdrawal-ceiling | Payables never in a wallet; show fees by card only; withdrawal only up to top-ups | One balance (R9, R10, R24) | The owner's answers set the need; Paymentus designs it (PR 201 proposals and NEEDED rows, section 7) |
| 6 | `competitor-pricing-2026-11.md:155-164` against `drafts/SHOW_VIDEO_PUBLISH_DRAFT.md:77` and `STORAGE_SHEETS.md:60`, `:112` | A 30-day pass and no subscription, against packs of 4 and 10 plus two auto-renewing plans | Free "single show or pack" (R14); plans count per show held (R25) | Not this idea's to settle |
| 7 | B166 (`DECISIONS.md:279`) | 0% platform share on the first completed AMA | 6% of the creator's payout | No text conflict; computed as if 80% (R7) |
| 8 | C06 (`DECISIONS.md:63`), R9.14 | 20% basis unresolved | Earnings after VAT and the split | Partial input to C06 for this base |
| 9 | `show-length-limit/README.md:51` (askstage) | Net per €9 show ≈ €8.50 | — | Repository-internal: no VAT taken off (risk 3) |
| 10 | `mentor-referral-economics.md:208`, `:229` | Commission month pays only with ≥ 4 paid sessions | Not adopted (AR-A6) | The brief, for AskStage |
| 11 | `mentor-referral-economics.md:243` | Last link before the first purchase | Last link at creator registration (R3) | AR-O3, for AskStage |
| 12 | Integration branch `referrals.md`, REQ commission-cash-not-wallet | Mentor commission is cash, never credit | One balance (R9) | AR-O10 for AskStage; CommittedMe unchanged unless asked (section 8, item 8) |
| 13 | askstage `show-length-limit/README.md` ("There is no feature difference between price levels"); askstage.tv pricing ("Same features at every size") | One included length and the same limits at every price | Per-tier person-minute and recorded-minute allowances (R31) | Open question 14: the owner decides; the show-length feature and the marketing claim change with it |

## Implementation outline

Use [the G19 acceptance test](https://github.com/sneat-co/backstage/blob/main/docs/askstage/TEST_PLAN.md#g19-creator-referral-acceptance) to verify referral enrollment, attribution and earned commission. Each slice still requires its own implementation evidence.

1. **Decisions** (owner): adviser answers before any commission is paid (open question 1, R5); open question 2 before audience commissions are enabled; open questions 3 to 11 before commissions are recorded; approval of the attribution record's fields (S22); the Paymentus payouts screen (PR 201).
2. **Link** (Invitus in `sneat-core-modules`; sneat-go wiring only): the new type `referral`; minting and resolving generalised without touching `cm_referral`, CommittedMe's legacy short codes, PIN verification, member period-2 release or mentor lifecycle (section 8, items 1, 9–12); a self-service link for every signed-in person; the landing page keeps the list of referral codes seen in the browser, never a join invite's security code (R22, R26); a claimed team invite's inviter is added to the stored list by the server, with no product rule in Invitus (R26; section 3, item 6); the Invitus NEEDED rows of section 3.
3. **Attribution** (record in Invitus, rule in AskStage), during the pilot (R13): at creator registration, the first "New show" (R25), the server credits the last valid link and stores all on `users/{userID}/ext/invitus/products/askstage`; refuses self-referral, a mutual pair and an existing paying creator; administrator void after review.
4. **Referrer as payee** (Paymentus): AskStage's terms (R4) once PR 201 or its successor is approved; closure terms after the lawyer (R11).
5. **Hosting commissions.** AskStage supplies the attributed delivery. Paymentus owns the financial calculation and earning under the [money ownership rule](https://github.com/sneat-co/backstage/blob/main/spec/rules/money-belongs-to-paymentus/README.md). A partner earns 25% of the original VAT-inclusive hosting payment allocated to each eligible show delivered during the 12-month window defined in section 3 (R19, R25, R34, R39). A founding credit earns zero. Check the open allocation and cent-handling details in question 9 and reversal terms in R12.
6. **One balance** (Paymentus): PR 201 and the NEEDED rows of section 7, with storage sheets for the owner.
7. **Referrer view** (AskStage): section 5.
8. **Creator-earnings commissions** (AskStage and Paymentus, boosts at MVP launch under L33, tickets in P6). AskStage funds 10% of the referred creator’s eligible earnings after applicable VAT and the platform split. The creator keeps their full share. The same 12-month window applies even when audience payments launch later (R39).
9. **Influencer kit and the pilot-host free show** (marketing; voucher via Invitus, agent's proposal): offer template, disclosure and content-rights checklist; legal wording by counsel.

## Alternatives Considered

- **Keep B177 (introductions only, no payment).** Overruled (AR-A1).
- **Copy CommittedMe's programme as it stands.** Rejected for the activity threshold (AR-A6) and generally (AR-A13): AskStage's creators pay the platform, CommittedMe's mentors are paid by it.
- **An AskStage referral-code record or a copy of CommittedMe's code.** Rejected: the link is an Invitus invite (R16), the mechanism shared (R17).
- **Referral attribution outside Invitus.** Weighed in section 8; the owner keeps it in Invitus.
- **An activation bonus.** Removed for now (R1).
- **A separate referral credit or a balance per source.** Rejected by the owner (AR-O10).
- **An AskStage commission ledger or balance.** Forbidden by money-belongs-to-paymentus.
- **A margin cap.** Not adopted (AR-A9).
- **A flat bounty per referred creator.** Pays for accounts rather than successful shows (AR-A2).

## MVP Scope

A must-have for launch (AR-O30, R28). Agent's proposal for what that is: self-service referral links; links kept in the browser and stored on the person's record; attribution by the last valid link at creator registration, during the pilot; a commission of 25% of what the referred creator pays for shows, VAT included (R34), earned per eligible paid show delivered within the shared 12-month window (R39); per-tier allowances per show of 600 to 3,600 person-minutes and of recorded minutes (R34, section 7b); a referrer view without private creator data. Creator-earnings commissions on paid boosts are required at MVP launch under L33. Nothing is promised publicly until it is live.

**What is computed when.**

- *During the pilot, before Paymentus can record earnings:* AskStage stores the attribution at creator registration (R13). Each payment is already in Paymentus's charge records. No commission is computed or stored by AskStage, because AskStage keeps no money record (money-belongs-to-paymentus); every commission is nonetheless owed from the referred creator's first eligible payment (AR-O20, R19).
- *When Paymentus can record earnings:* AskStage computes every commission owed since each referred creator's first paid show, from the attribution record and Paymentus's payment records (inside the window, eligible, per show held for a plan), and records each as a Paymentus earning only after question 9's plan allocation is decided. No retrospective denominator change is inferred from the owner's per-show instruction. Its hold counts from the show's delivery (agent's proposal; the hold's length is open question 3).
- *From then on:* each commission is computed and recorded when its show is delivered, using the approved allocation from question 9. The recommended fixed-capacity option needs no future usage forecast; choosing final-usage allocation instead adds the expressly proposed provisional/final reconciliation gate.
- *Paid out or spendable:* only after the advisers answer (R5, open question 10) and once Paymentus payouts exist (R13).

## Not Doing (and Why)

- No ledger, balance, hold, payout or VAT logic in AskStage: money belongs to Paymentus.
- No activation bonus, for now (R1).
- No separate referral credit or per-source balance (AR-O10).
- No referral-code record, table or generator (R16).
- No margin cap (AR-A9).
- No forfeiture rule: lawyer first, nothing lapses (R11).
- No commission for audience members referring audience members (AR-A7).
- No multi-level commissions (open question 11; default): a referrer earns nothing on their referred creators' own referrals.
- No change to CommittedMe without asking the owner (section 8).
- No legal wording; no stored-record shapes; no new subsystem.

## Key Assumptions to Validate

| Tier | Assumption | How to validate |
|---|---|---|
| Must-be-true | Paymentus can record each commission as an earning in the one wallet balance and report the after-VAT amount kept per payment (section 7) | Map one show-payment commission through PR 201 and the NEEDED rows |
| Must-be-true | Referred creators pay for shows at rates near the medium case | Paid shows per referred creator in the first cohorts |
| Must-be-true | The accountant and lawyer accept the VAT, tax, disclosure and privacy treatment | Open question 1, before any commission is paid |
| Should-be-true | Creators, partners and viewers share their link when it pays 6% | Links shared and creators attributed per referrer in the first month |
| Should-be-true | Influencer AMAs bring creators, not only viewers | Creators attributed to each influencer within 60 days of their AMA |
| Might-be-true | Referred creators repeat more than others | Second-show rate within 60 days (B172), referred against others |

## Graveyard Stress Test

Checked against [docs/graveyard/README.md](https://github.com/sneat-co/backstage/blob/main/docs/graveyard/README.md) on 2026-11-16. A growth mechanic inside AskStage, not a new product.

1. **Default behaviour.** Creators mention tools they like for free, or not at all; influencers are paid per post by sponsors; AskStage finds creators by its own outreach.
2. **Immediate advantage.** For a referrer: a share of eligible hosting payments during the shared 12-month window. For an influencer: a show about their own audience and help producing it. For AskStage: creators who arrive with a recommendation. All hypotheses.
3. **Participation burden.** The referrer shares a link and, for cash, completes identity and the agreement. AskStage pays about 15% of its margin on referred creators (section 7a).
4. **Graveyard comparison.** "The participant doing the work needs immediate value": €0.44 a show at €9, and EUR 100 is out of reach for a referrer with one or two creators, so most balances are spent on shows. "A working MVP tests execution, not demand": the programme adds nothing if creators do not first pay for shows.
5. **Disproof.** During the pilot (R13): hand out links, record attribution, and count creators who register through a link and pay for a show; the commissions owed are computed as in MVP Scope (R19).
6. **What the result changes** (agent's proposal). The program is a must-have for launch (AR-O30), so the pilot result tunes the terms (rate, window, offers to influencers), not whether commissions are built. Measure, within 60 days of handing out links, the share of link holders who bring a creator with a paid show.

## SpecScore Integration

- **New Features this would create:** an AskStage creator-referrals feature in `sneat-co/askstage` (terms, base, referrer view); an Invitus change (type `referral`, generalised minting and resolving, the per-person record of links); Paymentus changes (PR 201 and the NEEDED rows of section 7).
- **Existing Features affected:** `paymentus` payee-payouts and direct-service-charge; AskStage P2 boosts and P6 tickets; CommittedMe only if the owner agrees to an item of section 8.
- **Dependencies:** [askstage-tv](https://github.com/sneat-co/backstage/blob/main/spec/ideas/askstage-tv.md), [videoroomius](https://github.com/sneat-co/backstage/blob/main/spec/ideas/videoroomius.md), [shared-notifications](https://github.com/sneat-co/backstage/blob/main/spec/ideas/shared-notifications.md), [DECISIONS.md](https://github.com/sneat-co/backstage/blob/main/docs/askstage/DECISIONS.md) L28 and B177, the Paymentus specs above.

## Open Questions

The owner's earlier items are answered: AR-O19 to AR-O21, and the four questions of round 3 by AR-O27 (R25). Each item below has a recommended default; none is adopted until he answers. All keep the one balance (AR-O10): no option creates a per-source balance.

1. **Adviser questions** (R5; his words: "4 will be answered next week", AR-O29).
   - Is a commission consideration for an introduction service (VAT, self-billing, reverse charge)? DAC7 reporting? How does VAT apply to a show fee paid from the balance, especially when the balance holds commissions (D-120 (a) cited, not reopened)? Is a one-level scheme with no joining fee clear of pyramid-scheme rules? What must disclosures, the partner agreement and content-rights permission say? What happens to a balance at closure, given nothing lapses (R11)? May a referrer see commission amounts that, with one referred creator, reveal about 6% of that creator's payments and earnings, or the price level of a single show (section 5)? Does the same apply to Paymentus statements? Without amounts, may the view show that a named person became a paying customer, the month of their first paid show, and a "not eligible" status that reveals a refund or dispute? What must the referred creator, and a teammate who accepts a Space invite, be told about who is credited and what that person sees?
   - *Recommended default:* attribution runs only within approved storage; nothing is paid, and no customer-identifying reporting or commission-derived financial information is exposed before the disclosure/authorization answers (section 5 gate).
2. **A founding first AMA with untaxed audience spend** (opened by review; path 9).
   - *Context:* with 0% platform share on the first completed AMA (B166) and the commission computed as if 80% (R7), a colluding founding creator, audience payer and referrer gain 4.8% of untaxed audience spend less (€9 − 6% × €9 / 1.23), a deduction of approximately €8.56, giving €135.44 gained on €3,000. The creator's €9 show fee still includes the scenario's 23% VAT; break-even is €178.353658…, so cent-priced audience spend becomes profitable at €178.36. It needs P2 or P6, so nothing is at risk before audience payments exist.
   - *Options:* (a) keep R7 and freeze each founding-first-AMA earnings commission for an administrator's review before release (Paymentus REQ earning-freeze, after-the-fact review as R2); (b) on a founding first AMA, compute the earnings commission only on audience spend that carried VAT; (c) accept the risk as it stands.
   - *Trade-offs:* (a) changes no approved term but costs an administrator's review for each founding AMA and relies on judgment; (b) closes the path mechanically but pays nothing on legitimate untaxed audiences, and needs the final tax status per payment (section 7, NEEDED); (c) costs nothing to build, and the loss grows with the spend.
   - *Recommended default:* (a), decided before audience commissions are enabled.
   - *Moot by AR-O42 (R37):* the founding 0% platform share is dropped, so no founding first AMA exists to except. (Before that, paying 10% of what the creator earns on one would have cost AskStage about €9.25 per €100 of audience spend.)
3. **How long a commission is held** (path 10).
   - *Evidence:* Paymentus `23cb3af`, direct-service-charge P11 says disputes can **usually** open within 120 days and that future services count from service date. It does not establish a universal maximum. The currently selected term remains 30 days (AR-O4) unless the owner changes it.
   - *Options:* (a) hold each commission for **120 days from the associated show's delivery**, for both show-payment and creator-earnings commissions; (b) retain 30 days from delivery. Neither asserts that the underlying payment's legal/network dispute window has expired. Refund and dispute effects still follow R12 until question 6 changes them.
   - *Both computed:* under section 4's exact January 2027 scenario, (a) first pays one high-activity creator's referrer on **30 June** (month 6; €111.99 released), versus **31 March** for 30 days; 14 medium creators first qualify on **31 May** (month 5; €106.54), versus **31 March**, not February. At 30 April no January earning has yet cleared 120 days. Spendability also moves 90 days later. The longer hold reduces the interval in which released commissions precede disputes; it does not remove stolen-card, late-dispute or spent-balance exposure. (b) retains the earlier releases; path 10's 90-show lost-dispute example costs €2,266.63 before counter fees (€4,066.63 if all are countered and lost), while the referrer gains €39.51 plus shows. Those costs remain possible after a 120-day hold too when a later dispute succeeds. Cash payout conditions do not stop use of released balance for shows.
   - *Recommended default:* (a), as a risk-reduction proposal requiring an explicit change to AR-O4, not a claim of guaranteed dispute finality.
4. **A team invite on the inviter's own Space** (path 11).
   - *Context:* the referred creator is the account and its payments for any show in any Space earn (R25 (1)); a team invite earns the inviter commission for a person new to the product (R25 (4)). A Space owner can invite a new admin who pays for the Space's shows, and earn 4.88% of their own fees for six months, again with each new teammate (€15.22 a month at 8 €39 shows).
   - *Options:* (a) no commission on payments for shows in a Space where the referrer is owner or admin; (b) accept it as a bounded team discount; (c) a team invite attributes only when the invited person later opens their own Space.
   - *Trade-offs:* (a) closes the path and keeps R25 for teammates who go on to run their own shows; (b) costs nothing to build and leaves a standing 4.88% rebate; (c) also closes it but drops the case of his own example in AR-O25 (a host invited into a Space who becomes a customer too).
   - *Recommended default:* (a).
5. **Three definitions.**
   - *"New to the product"* (R25 (4)): R18 makes an existing viewer account attributable through a link, while R25 (4) appears to exclude the same account when it arrives by team invite. *Default:* new to the product = the account has made no creator registration and never paid for an AskStage show, however it arrives (a viewer account counts as new).
   - *An invited admin's "New show" in the inviter's Space:* is that the account's creator registration (R25 (2))? The first "New show" creates the creator's own Space (What exists today). *Default:* no; creator registration is the account's first "New show" that creates its own Space. Pressing "New show" in someone else's Space does not register the account as a creator.
   - *Purchase before New show:* A purchase leaves attribution open until the account’s first New show. R39 dates both commission windows from the first server recording of the eventual winning code on the account.
6. **A commission cancelled after it was released and spent** (path 3).
   - *Example:* C's €59 show earns R €2.88; on day 30 it is released; on day 31 R spends it toward a show; on day 40 C's card issuer charges the €59 back.
   - *Options:* (a) a commission is cancelled only while held; once released it is never taken back and AskStage absorbs the €2.88 (the coordinator's reading, put to him on the Paymentus payouts screen of 2026-11-16 and not yet answered); (b) the €2.88 is deducted from R's later commissions before they land, never collected otherwise (as CommittedMe's mentor lifecycle, section 8 item 10); (c) R's balance goes to −€2.88 (the wallet refuses this today).
   - *Trade-offs:* (a) simplest, but question 3 only reduces timing exposure and supplies no absolute loss bound; (b) recovers money but needs a carried-forward deduction in Paymentus, which must not become a second balance; (c) needs negative balances and collection.
   - *Recommended default:* (a).
7. **Self-referral as a rebate during the pilot** (path 2). The coordinator described it to him as "a 6% discount, not a loss" before his "2 ok", but did not ask it as a question.
   - *Options:* (a) accept it for the pilot as a bounded discount (same account and mutual pair refused, after-the-fact review); (b) refuse a card-fingerprint match before commissions are recorded, which waits for Paymentus.
   - *Recommended default:* (a); (b) once Paymentus exposes the fingerprint.
8. **The €4 extensions.** *Options:* (a) they are payments for hosting a show and earn 6% after VAT (€0.20 each); (b) only the show fee earns. *Recommended default:* (a), as AR-P1 says "eligible payments made by the referred creator for hosting shows".
9. **When a show payment counts, and how a plan is allocated.** The owner already decided per show held (R25); this question does not reopen that decision.
   - *Delivery event:* recommend counting once D12's 10 minutes live is reached, not at plan purchase. A paid show never delivered earns none (R12).
   - *Plan denominator options:* (a) **fixed capacity**, section 2a: each purchased entitlement has its fixed share, using cumulative cent allocation; the €27 five-show pass earns €0.79 after three shows and €1.32 after five, with no later increase on expiry. Unused and out-of-window slots never earn; unused-slot refunds do not reprice already held shows upward. Goodwill refunds/chargebacks can reduce the eligible retained base under section 2c. (b) **final actual usage**: record provisional held allocations at delivery using the capacity denominator, then finalize only when the plan expires, is closed by refund, or is fully used; divide the final after-VAT retained amount among all delivered shows and reconcile each provisional earning in Paymentus before any is released. A €27 plan ending with three shows then totals €1.32 (roughly €0.44 each); ending with five also totals €1.32. For a plan crossing the referral window, only the final shares belonging to in-window deliveries earn; later finalization does not make out-of-window deliveries eligible. This option extends the wait and needs an approved finalization/reconciliation capability and stored facts, which this idea does not approve.
   - *Recommended default:* (a), with the stated cent, expiry, window and refund rules approved together. It makes the amount knowable at each delivery and preserves per-show accrual without forecasting future usage.
10. **Until the advisers answer, what may be exposed?** *Options:* (a) the full section 5 gate: no referred-customer identity, count, conversion/window date, activity, eligibility/status change or commission-derived financial information on any reporting surface; obligations remain owed, and no commission is credited to spendable balance until allowed; (b) authorize a specifically enumerated subset only after the advisers settle disclosure, authorization and required notices. *Recommended default:* (a). No stored field shape or visibility policy is approved by this recommendation. It temporarily delays referral visibility/spendability, so approval must explicitly reconcile R11's visibility direction and AR-O10/11's use of the one balance.
11. **Multi-level commissions.** *Options:* (a) one level: a referrer earns nothing on their referred creators' own referrals; (b) a second level at a lower rate. *Recommended default:* (a); it also keeps the pyramid-scheme adviser question simple.

12. **Answered by AR-O40 (R34): 25% of the VAT-inclusive amount, 12 months.** The analysis is kept for the record. **The rate on hosting payments** (AR-O32, AR-O36; section 7b).
    - *Options:* (a) 20% of eligible hosting payments after VAT; (b) 30%; (c) keep 6%; (d) 25% of the VAT-inclusive amount (AR-O39); (e) 20% of the VAT-inclusive amount.
    - *Trade-offs:* (a) affordable at every price and plan with the allowances, AR-O32's ceiling; (b) affordable per show but leaves almost nothing on the smallest bracket's plans and makes self-referral a discount of 24% of the VAT-inclusive price; (c) the least exposure and the least attractive next to published 25–30% programmes.
    - *Recommended default:* (d), the owner's preference, on three conditions: the allowances of question 14, the card-fingerprint refusal of question 16 (a self-referral at 25% including VAT is a 25% discount on a creator's own shows), and accepting the smallest bracket's plans at close to zero margin. The window stays six months (AR-D1); twelve months is the agent's alternative, doubling the cost per referred creator.
13. **Answered: rate by AR-O41 (R36), 10% of what the creator earns; window by AR-O40 and AR-O44 (R39), 12 months from the moment the referrer's code is recorded on the account.** **The rate and window on creator earnings** (section 7b, finding 3; AR-O37). The rate is 6% of the creator's earnings (R33); a percentage above 20.8% loses money. *Open:* N, the number of months. The six-month window from the first paid show (AR-D1) may have ended before audience payments launch, so an early referral would earn nothing on this base. *Options for N:* (a) 6 months from the referred creator's first eligible audience earning; (b) 12 months from it; (c) the same window as hosting payments. *Recommended default:* (b), its own window starting at the first audience earning.
14. **Person-minutes answered by AR-O40 (R34): 600, then 600 more per bracket. Still open: recorded-minute values (proposed 10 to 60), extension top-ups, what counts (host, pre-live) and behaviour at the limit.** **Allowances per show** (R31, contradiction 13). *Options:* (a) the 7b table: 500 to 3,000 person-minutes and 10 to 60 recorded minutes by bracket, +250 person-minutes per paid extension; (b) the same person-minutes, recorded minutes counted in clips instead; (c) no allowances, small channels as an unbounded marketing expense. Also decide what happens at the limit; *agent's proposal:* warn the host at 80%; at 100% nobody already on air is cut off, new entries to backstage and follow-up rooms are refused and an extension is offered; recording switches to typed questions. *Recommended default:* (a), with the marketing claim reworded to "the same tools at every size".
15. **Paid audience questions in the MVP** (AR-O31). Answered by L33 on 19 November. Paid boosts are a launch requirement and eligible boost earnings count under L29 and L32. Tickets remain a later phase.
16. **Answered by AR-O40 (R34): specify the card-fingerprint refusal now, build it later; not a launch condition.** At 25% including VAT a self-referral remains a 25% discount on a creator's own shows until it is built. **Self-referral at 20%** (path 2, question 7). At 20% excluding VAT a self-referral is a discount of 16% of the VAT-inclusive price; at 25% including VAT it is 25%. *Recommended default:* keep question 7 (a) for the pilot, and require (b), a card-fingerprint refusal, before a rate above 6% applies.

---
*This document follows the https://specscore.md/idea-specification*
