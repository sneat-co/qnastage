# Brief and draft copy: creator referral and affiliate program

Status: DRAFT for owner review, 19 November 2026. English copy for signed-out readers and search engines. No public route, navigation, sitemap or translation exists yet. [Index](../README.md) · [Scope and release gates](../research.md#referral-and-affiliate-program--19-november-update) · [Keyword notes](../keyword-research.md#referral-and-affiliate-vocabulary--19-november) · [Content plan](../content-opportunities.md#7-creator-referral-and-affiliate-program).

The program is part of the MVP and a must-have for launch (owner, 2026-11-16, referral idea AR-O30). Some of its parts are verified later than others, so the copy below is written in planned language. Each sentence that depends on an unverified part is listed under [Publication gates](#publication-gates). Switch it to present tense only when its gate is met.

## Sources

| Source | Used for |
| --- | --- |
| Owner brief for this page, 19 November 2026 (session upload) | Partner types, the two commission bases, 6% proposed rate (since raised to 20% on hosting payments, see below), six-month default window, €100 examples, €100 minimum payout, payment gates, CTA rule |
| [Referral idea at `72c4104`](https://github.com/sneat-co/backstage/blob/72c4104f585e23275098da06380c66a2e02deb39/spec/ideas/askstage-referrals.md) | Owner decisions AR-A1…A15, AR-O1…O30 and their readings R1…R28: who can refer, last-link-wins attribution, 12-month lapse, refunds, one wallet balance, no bonus, referrer-view gate |
| [Shared attribution draft at `e77965b`](https://github.com/sneat-co/backstage/blob/e77965beff6542936ba02ee04dc11040edc5c2d5/spec/features/videoroomius-referrals/README.md) | D5 commission credited to the one wallet balance; D6 links and attribution run during the pilot, commissions paid once Paymentus can; D8 creator registration is the first "New show"; D9 packs count per show held |
| [Show payments and refunds, backstage main `3405577`](https://github.com/sneat-co/backstage/blob/3405577ec2e801912a27dbc4bfa5fc5a690ae77c/spec/features/askstage-show-payments/README.md) | Current prices: €19–€69 single show by audience size; five- and ten-show packs; weekly and monthly plans. Matches the site's `prices.json` |
| [GTM plan: Creator referrals, affiliates and revenue share](https://github.com/sneat-co/backstage/blob/c4380120d86c0c25911aa23310ba5cc1b6c637df/docs/askstage/ASKSTAGE_GTM_PLAN.md#creator-referrals-affiliates-and-revenue-share), [MVP plan](https://github.com/sneat-co/backstage/blob/c4380120d86c0c25911aa23310ba5cc1b6c637df/docs/askstage/PHASED_PLAN.md), [decision L28](https://github.com/sneat-co/backstage/blob/c4380120d86c0c25911aa23310ba5cc1b6c637df/docs/askstage/DECISIONS.md) at backstage `c438012` | Program summary as owner-approved scope: MVP requirement, both bases, 6%, six months, €100, 30-day hold with a longer hold proposed, payout prerequisites, "describe these terms as planned". MVP gate G19: partner link → first-show attribution → commission owed, with cash payout readiness recorded separately. L28 supersedes B177 (unpaid introductions only). On branch `askstage-referral-seo-source`, not yet on main at `3405577`; repoint links to main after merge |

Where the owner brief and the idea differ, the brief wins. **Rate update, 19 November:** the owner set 20% as the ceiling ("I am thinking 20% max"); the costing in the [referral idea, section 7b](https://github.com/sneat-co/backstage/blob/askstage-referrals/spec/ideas/askstage-referrals.md#7b-a-20-rate-and-per-tier-allowances-19-november-2026) proposes **20% on hosting payments** and **6% kept on creator earnings**, where 20% is not affordable. The owner's current preference, not a decision, is a quarter of the VAT-inclusive amount if affordable ("I'd prefer quarter with vat included if affordable"), and 6% for N months on creator earnings (idea R32, R33). The costing finds 25% including VAT affordable with per-show allowances. This draft uses 25%; rate, N and final confirmation are open (idea questions 12 and 13). The six-month window for hosting payments is unchanged. The idea's older €9–€59 price examples are superseded by the current show-payments spec.

## Reader, intent and route

- **Readers:** creators who already host on AskStage.tv; viewers who know a creator who should; influencers with a creator audience; agencies that manage creators. A referrer does not have to host shows themselves (AR-A5).
- **Search intent:** mostly brand-qualified ("askstage.tv affiliate program", "askstage referral"), plus generic evaluation ("referral program for creators", "affiliate program for live streaming tools"). Readers compare rate, base, duration, payout minimum and payout timing. See [keyword notes](../keyword-research.md#referral-and-affiliate-vocabulary--19-november).
- **Positioning:** sampled streaming-tool programs advertise 18–30% recurring commission. AskStage's proposed 25% on hosting payments, for six months, matches common headline rates, so the page leads with who can join, what the commission is calculated on, and the creator's payout staying whole. Never compare rates with named competitors.
- **Proposed route:** `/partners/`. Title (52 characters): `Creator referral and affiliate program — AskStage.tv`. Meta description (≈150): `Refer creators to AskStage.tv and earn a quarter of what they pay to host shows for six months, plus a planned share of their audience earnings.` ("what they pay" is VAT-inclusive, so it stays accurate.) Rewrite the description if the rate or window changes before launch.
- **Schema:** `WebPage` plus a Home > Partners `BreadcrumbList`, matching the core pages' build check. Optional `FAQPage` markup helps readers and tools only; FAQ rich results stopped appearing in May 2026 (see [README](../README.md#opus-ordered-preparation-and-decisions)), so do not justify it as a ranking gain.

## Draft page copy

Bracketed notes are for the implementer and are not page text.

### Hero

**Eyebrow:** PARTNERS

**H1:** Bring creators to AskStage.tv. *Share in their shows.*

**Lead:** Creators, viewers, influencers and agencies can refer creators to AskStage.tv. When a creator you referred pays to host shows, you earn a share, paid by AskStage, never taken from the creator. You don't have to host a show yourself.

[CTA: see [CTA states](#cta-states). Before verification, the primary action is "How the program works" (anchor to the next section), and the secondary is "See show prices" → `/pricing/`.]

### How it works

1. **Get your link.** Every signed-in AskStage.tv account will have a personal referral link. [Gate G1]
2. **Share it with a creator.** Send it directly, add it to a video description, or mention it on your own show.
3. **They plan their first show.** The link a creator used last before creating their first show is the one that counts, and it stays fixed from then on.
4. **They host paid shows.** Your six-month commission window opens when their first paid show is completed.
5. **You earn.** Commission builds up on their eligible payments during the window. It is paid out under the payout rules below. [Gates G2–G4]

### What you earn: two separate bases

The program pays a proposed rate on each of two different amounts: 25% on hosting payments and 6% on creator earnings. They are calculated separately, and neither is a percentage of what an audience spends in total.

**1. Hosting payments: available with the MVP** [Gate G2]

You earn 25%, a quarter, of what the referred creator pays AskStage.tv to host shows, VAT included. That includes single shows, packs and subscriptions, and shows paid from the creator's AskStage wallet balance. A pack or subscription counts per paid show actually held, not at purchase, so only shows held inside your window count. This commission does not depend on the audience: a creator whose viewers spend nothing still generates it.

*Example:* if a creator you referred pays €100 for hosting shows within your window, you earn €25.

[Price context, optional: show prices start at €19 per show for channels with up to 999 subscribers or followers and rise with audience size. Link `/pricing/`; never repeat the price table here.]

**2. Creator earnings: planned for when paid boosts and tickets launch** [Gate G5]

When audiences can pay to boost questions or buy tickets, the planned split is 80% to the creator who organizes the show and 20% to AskStage.tv. You will also earn 6% of the referred creator's eligible earnings, after applicable VAT and after that split, for a period still to be set. [Gate G10: N months, idea question 13.] AskStage.tv pays this commission from its own share. The creator's 80% stays exactly the same.

*Example:* if a creator you referred earns €100 from their audience, after VAT and the split, you earn €6. That is 6% of the creator's €100 earnings, not 6% of what their audience paid.

### The commission window

- Six months from the referred creator's first completed paid show. Six months is the current default, not a lifetime promise. [Gate G6: how a change applies to referrals already made is undecided; say nothing about it until the owner and advisers decide.]
- Free shows, free promotional shows and refunded shows earn nothing.
- A referral lapses if the creator never completes a paid show within 12 months. [Gate G9: the GTM plan says the starting point of the 12 months is still under review; add "of …" only once decided.]

### Who can join

- Creators who host on AskStage.tv, whether or not they have paid for shows.
- Viewers who know a creator who should run shows. Referring other viewers earns nothing.
- Influencers, agencies and other creator partners.

One rate for everyone. You cannot refer yourself or a second account of your own, and two people cannot refer each other. AskStage.tv reviews referrals and may void suspicious ones.

### Getting paid

[Keep these four states separate on the page. Do not merge them into "earn now".]

- **Attribution:** links record who referred whom from the pilot onwards. [Gate G1]
- **Commission owed:** a commission is owed from the first eligible payment, even before payouts open. [Gate G2]
- **Your balance:** commission is credited to your AskStage.tv wallet balance once the payment system supports it, and can pay for your own shows. [Gate G3]
- **Cash payout:** paid in euros once your balance reaches €100, after a holding period, in a monthly payout run. Before your first payout you verify your identity and accept the partner agreement. Payouts also wait on the payment provider being ready and on tax and legal review. Until then, commission is owed but cannot be withdrawn. [Gate G4]

A refund or chargeback before payout cancels the commission on that payment. A show refunded before it runs earns nothing.

### What referred creators are told

[Hold this section until G7 is decided: what a referred creator is told, and what a referrer may see about them, are proposals only (idea §5). Safe sentence meanwhile, supported by AR-A3: "AskStage.tv pays every referral commission. Being referred never reduces a creator's payout."]

### FAQ

**Do I need to host shows to earn?**
No. Viewers, influencers and agencies can refer creators without hosting a show.

**How much will I earn?**
A quarter of what the referred creator pays to host shows, VAT included, for six months from their first completed paid show. €100 paid earns you €25. When paid boosts and tickets launch, you will also earn 6% of the creator's eligible earnings after VAT and the 80/20 split.

**Is the commission a percentage of what the audience pays?**
No. Neither commission is calculated on total audience spending. One is 25% of what the creator pays to host shows. The other is 6% of the creator's own earnings after VAT and the split.

**Does the creator I refer earn less?**
No. AskStage.tv pays every referral commission from its own revenue. A referral never reduces the creator's payout.

**Does a creator generate commission if their audience spends nothing?**
Yes. Commission on hosting payments depends only on what the creator pays to host shows.

**How do packs and subscriptions count?**
Per paid show held. Each show in a pack or subscription earns on its share of the purchase price when it is held, and only shows held inside your six-month window count.

**When does the six months start?**
When the referred creator completes their first paid show. Free shows before that do not start it.

**What if a creator opens several referral links?**
The last link they used before creating their first show counts. It is then fixed.

**When can I withdraw money?**
Once your balance reaches €100 and the payout requirements are met: identity verification, the accepted partner agreement, a holding period and a monthly payout run. Until payouts open, commission is owed and recorded but cannot be withdrawn.

**Can I use my commission to pay for my own shows?**
That is planned: commission is credited to your AskStage.tv wallet balance, which can pay for shows. [Gate G3]

**Is there a sign-up bonus?**
No. The program pays commission on real paid shows, not on sign-ups.

**Can I refer myself?**
No. Self-referrals, second accounts and mutual referrals are not eligible.

**What happens if a show is refunded?**
If it is refunded before payout, its commission is cancelled. A show refunded before it runs earns nothing.

**Are the terms final?**
The rate, the six-month window and the payout rules are the current proposals. The partner agreement you accept before your first payout sets the binding terms.

[Optional, influencer audience: "Influencer collaborations" paragraph. AR-P8 describes AskStage-initiated AMAs with influencers, offers that may combine a free show or pack, standard commission and optional fees, with sponsorship disclosure. Keep it to "We also work with influencers on joint AMAs; email us" only after the owner approves the offer types. Never promise a fee or free access.]

### Closing

**H2:** Know a creator who should be live with their audience?

[CTA per state. Final line: `Questions? Email support@askstage.tv.` Use a dedicated partners address only once it exists.]

## CTA states

| State | Condition | Primary CTA | Secondary |
| --- | --- | --- | --- |
| A — explain | Default until G1 and G8 are verified | "How the program works" (in-page) | "See show prices" → `/pricing/` |
| B — get your link | G1 verified in production (a signed-in account can create and copy a referral link; a signed-out click returns to it after sign-in) and partner terms published (G8) | "Get your referral link" → the verified link route | "Read the partner terms" |
| C — earn now | B, plus G2–G4 verified, including a real payout run | "Join the program" (still no income promise) | — |

Never use "earn now", "start earning" or "join" wording in state A. The existing `data-host` early-access dialog is not a partner signup.

## Publication gates

| Gate | What must be verified | Copy affected |
| --- | --- | --- |
| G1 Links and attribution | Self-service referral link for signed-in accounts; a signed-out link visit survives sign-up; last link fixed at the first "New show" (Invitus `referral` invite, shared draft D1–D13) | How it works 1–3; "Attribution" state; CTA B |
| G2 Commission owed | MVP plan gate G19 passed: partner link → first-show attribution → qualifying paid show → commission owed, retries preserve the amount, returned shows handled, creator payout preserved. Includes eligible after-VAT amounts from Paymentus (idea §2a) and the per-show share for packs and subscriptions | Base 1; "Commission owed"; €6 example |
| G3 Balance credit | Commission credited to the one wallet balance and spendable on shows (D5) | "Your balance"; FAQ on paying for own shows |
| G4 Cash payout | Identity verification, accepted partner agreement, Paymentus payout readiness, adviser (tax/legal) review (R5, R27), first real payout run; holding-period length (open question 3) | "Cash payout"; FAQ on withdrawal; CTA C |
| G5 Creator earnings | Paid boosts and tickets live, 80/20 split confirmed | Base 2 stays planned until then |
| G6 Window changes | Owner/adviser decision on how a change to the default window applies to existing referrals | Window bullet 1 (say nothing about it until decided) |
| G7 Disclosures | What the referred creator is told and what the referrer may see (§5 of the idea; questions 1 and 10). Until decided, promise no referrer dashboard or per-creator reporting | "What referred creators are told"; no dashboard claims anywhere |
| G8 Partner terms | Published partner agreement / program terms page; advisers' tax, agreement and disclosure confirmation (GTM plan) | CTA B; "Are the terms final?" |
| G10 Rates and allowances | Owner decides the hosting rate (preference: 25% of the VAT-inclusive payment) and 6% on creator earnings for N months, with N set (idea open questions 12–13). If per-tier room-minute allowances are adopted (open question 14), reword "Same features at every size" on home and pricing to "the same tools at every size" before this page launches | Every rate, example and the meta description |
| G9 Lapse start | Owner decision on when the 12-month lapse period starts (GTM plan: under review) | Window bullet 3 |

## Internal links (suggested)

Inbound, once the page exists:

| From | Placement | Anchor text suggestion |
| --- | --- | --- |
| `partials/footer.html` | Next to Pricing | "Partners" |
| `/pricing/` | New FAQ "Can I earn by referring other creators?" | "creator referral program" |
| `/how-it-works/` | Closing section, secondary text link | "Refer a creator" |
| `/for-your-audience/` | After the "Who is who" list: viewers can refer creators | "refer a creator you watch" |
| `/guides/` | Not a guide; no card. Optional mention in the index intro only if a creator-growth guide is added later | — |
| `llms.txt` | One line describing the program in planned language | — |

Outbound from the page: `/pricing/` (show prices and plans), `/how-it-works/` (what the referred creator gets), `/payment-and-refund-policy/` (refund cases), partner terms (G8). Do not link the gated paid-question or ticket briefs.

## Acceptance before publishing

- Every percentage applies to one of the two named bases, never to gross audience spending.
- Both examples are present and labelled separately: €25 on €100 paid for hosting (VAT included), €6 on €100 of creator earnings.
- Attribution, owed commission, balance credit and cash payout are four visibly separate statements.
- No sentence implies immediate or guaranteed income, a bonus, a referrer dashboard, or that the creator pays for the commission.
- The title is ≤ 60 characters and the description ≤ 160 in English; the translation build limits are 70 and 170.
- Translations to `es`, `fr`, `de`, `pt-br`, `ru` only after the English copy is approved.
