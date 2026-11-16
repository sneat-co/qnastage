# AskStage.tv competitor pricing analysis, November 2026

- **Asked by:** Alexander, 15 Nov 2026 (relayed by Grobot): "Make someone to do competitors pricing analysis. Should we have monthly plans to stay competitive or per show is fine?"
- **Prepared by:** Marketer. Prices read on **2026-11-15** (Europe/Dublin, UTC+0) from the public pages linked below. Scout's baseline (`marketing/competitors/`, `marketing/scouting/2026-11-15.md`, PR #7) was the starting list.
- **Status:** analysis, with P1–P8 decided 16 Nov 2026, relayed via Grobot (section 7). Nothing here changes a live price or the site. The decided per-show list (backstage `docs/askstage/DECISIONS.md` L14–L16) is unchanged. The 30-day pass is decided policy, not yet on the site: it waits until checkout launches and pilots show repeat use, and needs a legal check on unused shows.
- **Currency:** USD converted at the ECB euro reference rate of **13 Nov 2026: €1 = $1.1052** (the latest published rate on 15 Nov; [ECB daily XML](https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml)). EUR figures for USD plans are conversions, rounded to the cent.

## 1. Headline

Per show is right for occasional hosts, and for small channels it is the cheapest call-in option we found. It is not competitive for the regular weekly host that our own guides and Alexander's show format promote. A weekly host at 1,000–9,999 subscribers pays €76 a month on AskStage. Live Lobby Solo, the most direct call-in rival, costs about €17 a month ($19), Q&A With Me's 4-event plan about €53 ($59), and the free YouTube Q&A plus a free upvote tool cost nothing. **Recommendation: a hybrid.** Keep per show as the headline and the only price at checkout launch. Then add a prepaid **30-day pass that does not renew** ("pay for 3 shows, run up to 5"). **Decided 16 Nov 2026, relayed via Grobot.** It gives weekly hosts a predictable monthly cost without a subscription and without recurring billing, which Paymentus does not have yet. The pass is an exception to B098 for the pass only, and is not yet on the site.

## 2. AskStage's current model (verified)

Read on [askstage.tv/pricing](https://askstage.tv/pricing/) and the [home page](https://askstage.tv/) on 2026-11-15. The site lists six levels, one more than the four in the brief for this analysis (the brief stopped at 999,999):

| Level | YouTube subscribers (or followers on the creator's own platform) | Price per show |
|---|---|---:|
| 01 | Up to 999 | €9 |
| 02 | 1,000–9,999 | €19 |
| 03 | 10,000–99,999 | €29 |
| 04 | 100,000–999,999 | €39 |
| 05 | 1,000,000–9,999,999 | €49 |
| 06 | 10,000,000+ | €59 |

What the pricing page says is included at every level: "Your AskStage.tv page for questions and upvotes", "Host approval for every question that shows", "Call-ins one caller on air at a time", "Backstage guests and callers wait off air", and the on-stream mark "🎙️ AskStage.tv @yourchannel". Its FAQ also says: "No. You pay one fixed price per show." (to "Is there a subscription?"), "Every size gets the same features", "A boundary belongs to the higher level: 1,000 subscribers is €19", and that the audience watches "On your own YouTube or Twitch stream". The pricing page lists no viewer cap.

**Repo check:** the site matches the decided price list in backstage `docs/askstage/PHASED_PLAN.md` (session price table) and `DECISIONS.md` L14–L16 (six levels, €9/19/29/39/49/59, identical features), with the band edges from D5 (L24). **No conflict, so nothing needs to win.** If the two ever differ, DECISIONS.md is the source of truth and the site is the thing to fix.

**VAT:** the site does not say whether prices include VAT. The plan treats €9–€59 as **VAT-inclusive** by applying CommittedMe decision D-120 (a), a reading still waiting for Paymentus to confirm it (DECISIONS.md L11; PHASED_PLAN.md "How the creator is charged"). No creator pays until Paymentus handles VAT posting, receipts and tax details for a one-off charge (gate G5, L26).

**Other rules that constrain pricing:** fixed, prepaid price per session in the MVP with no usage charges (L09). A real charge is the viability test, so the MVP is not free (L10). No discounts, volume discounts or promo codes in the MVP (B098 / R9.13). The founding 0% commission applies only to ticket and boost revenue (C03, GTM plan R3).

## 3. Competitor prices (fetched 2026-11-15)

"Verified" means read today on the vendor's own pricing page. "UNVERIFIED" gives the reason. Prices are as published, in the currency shown to us. VAT handling is noted where the page states it.

| Product | Plan: monthly / annual (per month) | EUR per month (monthly billing) | Relevant to live AMAs | Free tier | Status |
|---|---|---:|---|---|---|
| [Live Lobby](https://livelobby.io) | Solo $19/mo or $205/yr; Studio $49/mo or $529/yr | Solo €17.19; Studio €44.34 | Viewers join from Twitch/YouTube chat (!debate), link or QR into a green room. Host puts them on stage. Solo: 1 desk, 2 guests on stage. Studio: 3 desks, up to 10, plus Live Lobby media servers. Needs OBS or Meld. No question submission or upvote queue | None found | Verified. VAT not stated |
| [Q&A With Me](https://qawith.me/pricing) ([docs](https://qawith.me/docs/pricing)) | Free $0; Creator $9 (answers only, no free events); Starter $29 (2 free-to-watch events/mo, 25 attendees each); Workshop $59 (4 events, 50 attendees); Studio $99 (8 events, 100 attendees, simulcast). Ticketed events on any plan: 10% fee + $0.50 buyer fee, no attendee cap | Starter €26.24; Workshop €53.38; Studio €89.58 | Text and video questions, sorted by relevance; bring viewers on stage; replays; clips. Q&A happens on its own stage. Simulcast only on Studio | Free ask page (5 answers/mo); free hosting of ticketed events | Verified (Scout had it as unverified). No annual price shown. VAT not stated |
| [StreamYard](https://streamyard.com/pricing) | Essential $18.99 / $14.99; Core $44.99 / $35.99; Advanced $88.99 / $68.99 (yearly "22% Off") | Essential €17.18; Core €40.71; Advanced €80.52 | Studio: guests by link, Greenroom; Advanced has 15 backstage participants and On-Air webinars (100 viewers). Multistream 2/3/8 destinations. No question collection or upvotes | Free: StreamYard logo, 6 on-screen | Verified. Pays in "USD or Indian Rupees only". Page notes prices may vary with promotions. VAT not stated |
| [Riverside](https://riverside.com/pricing) | Pro $29 / $24; Grow $39 / $34; Webinar $99 / $79; Business custom | Grow €35.29; Webinar €89.58 | Grow: live streaming, multistream, backstage speaker management. **"Q&A, live call-ins, polls & reactions" are listed under Webinar**, which has 100 registrants. Call-ins work only for viewers watching on Riverside ([help](https://support.riverside.com/hc/en-us/articles/5287448939549-Live-call-in-Overview)) | Free: 720p, watermark | Monthly and annual per-month prices verified. **Partly UNVERIFIED:** the page showed a "staging environment" notice, and the Webinar card says "Billed $408 annually", the same as Grow, which does not match $79 × 12. Which paid plan includes call-ins is also unclear: the Webinar card lists them under "Everything in Grow, plus", but the page's feature matrix marks "Live call-ins" as included on Grow, and Riverside's help article says "Plan: All plans" |
| [Restream](https://restream.io/pricing) | Standard $19 / $16 ($190/yr); Professional $49 / $39 ($470/yr); Business $239 / $199 ($2,390/yr). Webinars add-on +$99/mo (100 attendees) | Standard €17.19; Professional €44.34; Standard + Webinars €106.77 | Multistream 3/5/8 channels; Studio with up to 10 on screen; guests by invite link; audience call-in only through the Webinars add-on. No upvoted question queue | Free: 2 channels, Restream branding | Verified (annual figures read after switching the page toggle). Scout's $16/$39/$199 are the annual per-month prices. VAT not stated |
| [Slido](https://www.slido.com/pricing) | One-time (7-day event): Engage €60, Professional €240, Premium €499. Annual: Engage €15/mo (€180/yr), Professional €60/mo (€720/yr), Enterprise €150/mo | Annual only: Engage €15; Professional €60 | Upvoted audience Q&A and polls. Engage: 200 participants. "Moderation of questions" from Professional (1,000 participants). Not built for stream overlays; no video questions or call-ins | Basic: 100 participants, 3 polls | Verified with a rendered browser (the plain page says "Our pricing requires JavaScript"). "All prices excl. VAT". Shown in EUR; Scout saw GBP, so the currency depends on location |
| [ShuffleTurn AMA Tool](https://shuffleturn.com/ama-tool) | Free | €0 | Written questions, upvotes, host moderation, anonymity, display view for overlays. No video questions or call-ins | Free | Verified ("Free to use") |
| [Reverse Poll](https://reversepoll.com/en/) | Free; 12% of optional contributions | €0 | Ranked questions next to an embedded YouTube/Twitch/Kick stream; viewers can attach money. No video questions or call-ins | Free; "no monthly subscriptions" | Verified |
| [YouTube Live Q&A](https://support.google.com/youtube/answer/2524549) | Free (built into live chat) | €0 | Questions list in chat. Host pins one. "All unanswered questions in the list will be deleted" when the Q&A ends. No upvotes, no call-ins | Free | Verified (help page read today) |
| [Twitch Stream Together](https://help.twitch.tv/s/article/stream-together?language=en_US) | Free ("available to anyone with a Twitch account, regardless of monetization status") | €0 | Bring guests or community members live. Still "in Beta". Guests who are not Affiliates or Partners need a verified phone number. Twitch only | Free | Verified (help page read with a rendered browser) |
| [ReactLive](https://www.reactlive.com/creators) | Free (up to 100 fans per event); Creator €15/mo (500 fans); Creator Pro €41/mo (2,000 fans). The same page also says "Creator Pro €49 / mo". Annual = "2 months free" | Creator €15; Creator Pro €41–€49 | AI-drafted text answers in the creator's voice; repeat questions grouped; no call-ins | Free | **Partly UNVERIFIED:** the displayed plan prices did not change when the Monthly/Annual toggle was clicked, so whether €15/€41 are monthly or annual-equivalent prices is unclear. "Prices exclude VAT / sales tax" |
| [Ecamm Live](https://www.ecamm.com/mac/ecammlive/pricing.html) | Standard $20/mo or $16/mo billed $192/yr; Pro $40/mo or $32/mo billed $384/yr (Interview mode is Pro) | Monthly: Standard €18.10; Pro €36.19. Annual: Standard €14.48; Pro €28.95 | Mac streaming app; remote guests via Ecamm Interview on Pro; no audience question flow | 14-day trial | Verified. The page defaults to annual billing; monthly figures are from the same page's billing-toggle script |
| [Pigeonhole Live](https://pigeonholelive.com/pricing/) | Starter $0 (100 participants); Presenter $13/mo billed yearly ($156/yr); Standard $150/mo billed yearly ($1,800/yr) | Presenter about €11.76 on annual billing | Event Q&A with upvotes; no stream integration or call-ins | Free Starter | Annual verified; the monthly-billing price is UNVERIFIED (the page text is ambiguous). Low overlap |
| [Mentimeter](https://www.mentimeter.com/plans) | Free; Basic €14; Pro €28 per presenter per month, "Billed yearly, excl. tax". "Can I pay for one month? No." | Annual only | Presentation Q&A and polls | Free: 50 participants/mo | Verified with a rendered browser (low overlap) |
| Chat question bots (Senchabot, AskLive, Bloopbot, QuestBoard) | — | — | Twitch/Kick !q queues and overlays | Mostly free | **UNVERIFIED:** not re-read per tool today; Scout's note "mostly free or low cost" stands |
| X Spaces, Clubhouse, TikTok LIVE multi-guest, Reddit AMA, VDO.Ninja | Free | €0 | Native or DIY call-in and AMA formats | Free | Not re-read today; free by nature (Scout's files) |
| Callin / Rumble Studio | — | — | Exited | — | n/a |

**Corrections to earlier notes:** StreamYard's Essential and Advanced plans are $18.99 and $88.99 a month, not the "$18" and "$88" in the GTM plan (backstage `ASKSTAGE_GTM_PLAN.md` §7). Slido's pricing is readable with a browser that runs JavaScript, so the GTM plan's "not readable" applies to the plain page only. Scout's Restream figures are the annual per-month prices. Q&A With Me's pricing is now verified.

## 4. Effective cost per month

Shows per month: 1, 2, 4 and 8. A weekly host runs 4–5 shows a month (52 ÷ 12 = 4.33 on average). Alexander's own Format A show is weekly (GTM plan §3), and the site's [regular AMA guide](https://askstage.tv/guides/regular-ama-grow-channel-faster/) recommends a fixed regular slot.

### 4.1 AskStage per show (VAT-inclusive reading)

| Level | 1 show | 2 shows | 4 shows | 8 shows |
|---|---:|---:|---:|---:|
| 01 · up to 999 (€9) | €9 | €18 | €36 | €72 |
| 02 · 1,000–9,999 (€19) | €19 | €38 | €76 | €152 |
| 03 · 10,000–99,999 (€29) | €29 | €58 | €116 | €232 |
| 04 · 100,000–999,999 (€39) | €39 | €78 | €156 | €312 |

### 4.2 Comparable plans, in EUR per month (list price, monthly billing unless marked)

Competitors charge a flat monthly fee whatever the channel size, so one row covers every level. Q&A With Me sells a number of events per plan, so its row uses the cheapest plan that covers the shows: 1–2 Starter, 3–4 Workshop, 5–8 Studio.

| Plan | 1 show | 2 shows | 4 shows | 8 shows | Closest AskStage feature overlap |
|---|---:|---:|---:|---:|---|
| Live Lobby Solo | €17.19 | €17.19 | €17.19 | €17.19 | Call-ins (2 on stage), no questions |
| Live Lobby Studio | €44.34 | €44.34 | €44.34 | €44.34 | Call-ins (10 on stage), no questions |
| Q&A With Me (cheapest plan covering n events) | €26.24 | €26.24 | €53.38 | €89.58 | Questions (text and video) and on-stage viewers, on its own stage, 25–100 attendee caps |
| StreamYard Core | €40.71 | €40.71 | €40.71 | €40.71 | Studio; call-in by a raw guest link |
| Riverside Webinar | €89.58 | €89.58 | €89.58 | €89.58 | Q&A, polls, call-ins for viewers on Riverside |
| Restream Standard + Webinars add-on | €106.77 | €106.77 | €106.77 | €106.77 | Call-in through webinar attendees |
| Slido Professional (annual only, ex VAT) | €60.00 | €60.00 | €60.00 | €60.00 | Moderated, upvoted Q&A; no call-ins |
| ShuffleTurn + YouTube/Twitch native | €0 | €0 | €0 | €0 | Upvoted written questions, native Q&A / Twitch guests |
| DIY: ShuffleTurn (free) + Live Lobby Solo | €17.19 | €17.19 | €17.19 | €17.19 | Upvoted questions and call-ins, two tools |

**Cheaper option at each point** (AskStage vs Live Lobby Solo / Q&A With Me):

| Level | 1 show | 2 shows | 4 shows | 8 shows |
|---|---|---|---|---|
| 01 (€9) | AskStage (€9 vs €17.19 / €26.24) | Live Lobby (€18 vs €17.19); AskStage beats Q&A With Me | Live Lobby; AskStage beats Q&A With Me (€36 vs €53.38) | Live Lobby; AskStage beats Q&A With Me (€72 vs €89.58) |
| 02 (€19) | Live Lobby; AskStage beats Q&A With Me (€19 vs €26.24) | Both cheaper | Both cheaper (€76 vs €17.19 / €53.38) | Both cheaper (€152 vs €17.19 / €89.58) |
| 03 (€29) | Both cheaper | Both cheaper | Both cheaper | Both cheaper |
| 04 (€39) | Both cheaper | Both cheaper | Both cheaper | Both cheaper |

**VAT note:** AskStage's prices are read as VAT-inclusive. Slido, Mentimeter and ReactLive say their prices exclude VAT. Live Lobby, Q&A With Me, StreamYard, Riverside, Restream and Ecamm do not state VAT handling on the pages read (**UNVERIFIED**). For an Irish consumer, adding Ireland's 23% standard VAT to an ex-VAT price makes Live Lobby Solo about €21.15 and Q&A With Me Workshop about €65.66. That moves the Live Lobby Solo break-even from 2 to 3 shows at level 01, and from 1 to 2 shows at level 02. Levels 03–04 stay at 1 show. Business buyers with a VAT number usually reverse-charge, so the list price is their real cost.

**What the comparison leaves out:** AskStage is not a studio. A host who runs AskStage still streams with OBS, StreamYard or similar, so for many hosts AskStage is an extra cost on top of a studio subscription, not a replacement for it. For example, a weekly level 02 host on StreamYard Core pays €40.71 + €76 = about €117 a month in total.

## 5. Break-even points

Here, break-even is the number of shows a month from which a competitor's monthly plan costs less than AskStage per show (competitor monthly € ÷ AskStage show price, rounded up to the next whole show). These are list prices with monthly billing unless marked. Q&A With Me is limited to the events its plan includes.

| Competitor plan (EUR/month) | Level 01 €9 | Level 02 €19 | Level 03 €29 | Level 04 €39 |
|---|---:|---:|---:|---:|
| Live Lobby Solo €17.19 (yearly €15.46) | 2 (2) | 1 (1) | 1 (1) | 1 (1) |
| Live Lobby Studio €44.34 (yearly €39.89) | 5 (5) | 3 (3) | 2 (2) | 2 (2) |
| Q&A With Me Starter €26.24 (max 2 events) | never within 2 | 2 | 1 | 1 |
| Q&A With Me Workshop €53.38 (max 4 events) | never within 4 | 3 | 2 | 2 |
| Q&A With Me Studio €89.58 (max 8 events) | never within 8 | 5 | 4 | 3 |
| StreamYard Core €40.71 (yearly €32.56) | 5 (4) | 3 (2) | 2 (2) | 2 (1) |
| StreamYard Advanced €80.52 (yearly €62.42) | 9 (7) | 5 (4) | 3 (3) | 3 (2) |
| Riverside Webinar €89.58 (yearly €71.48) | 10 (8) | 5 (4) | 4 (3) | 3 (2) |
| Restream Standard + Webinars €106.77 | 12 | 6 | 4 | 3 |
| Slido Professional €60 (annual only) | 7 | 4 | 3 | 2 |
| Slido one-time Professional €240 per event | AskStage always cheaper per event | same | same | same |

Reading: at level 01, four shows on AskStage (€36) cost less than every paid plan in the table except Live Lobby Solo and StreamYard Core billed yearly. At level 02, a weekly host (€76) pays more than on Live Lobby, Q&A With Me Workshop, StreamYard Core or Slido Professional, and less than on StreamYard Advanced billed monthly (€80.52; the yearly rate is €62.42), Riverside Webinar or the Restream combination. From level 03 up, four shows on AskStage cost more than any monthly plan in the table (the Slido one-time Professional event at €240 is still more expensive per event).

## 6. Recommendation: hybrid, per show first (decided 16 Nov 2026, relayed via Grobot)

**Keep per show as the default and the headline.** Reasons:
- It is the decided MVP model (L09) and the viability test (L10). The first paid shows test willingness to pay per show, and a second model would blur that signal.
- It fits the payment rail that exists. Paymentus can take a one-off charge with a full refund. Recurring billing is listed as "to write" (DECISIONS.md C07). A monthly subscription would need recurring billing, a dunning and cancellation flow, and VAT on renewals before it could launch. That is all new Paymentus work behind G5.
- "No subscription" is a real difference. Every direct rival except the free tools and Q&A With Me's ticketed model charges a subscription. Creators who run an AMA occasionally, such as around a launch, a season or a milestone, pay only when they host. At level 01 per show is the cheapest paid call-in option we found, which supports the €9 floor's aim of exposure through indie creators (L15).

**Do not add classic monthly subscription plans.** They would remove the "no subscription" message, need recurring billing, and still lose on price to Live Lobby Solo ($19). AskStage cannot win a flat-fee race against a $19 tool. Its case is questions, upvotes and call-ins on the creator's own channel, in one place.

**Add a prepaid 30-day show pass for regular hosts, after checkout takes payments (G5) and once the pilot shows repeat use** (decided 16 Nov 2026, relayed via Grobot):
- **Rule:** "Pay for 3 shows, run up to 5 within 30 days." The price is three times the level's show price, charged once, with no auto-renewal.
- **Prices (decided 16 Nov 2026, relayed via Grobot; not live):** level 01 €27; 02 €57; 03 €87; 04 €117; 05 €147; 06 €177.
- **Effective price per show** at 4 shows: €6.75 / €14.25 / €21.75 / €29.25; at 5 shows: €5.40 / €11.40 / €17.40 / €23.40.
- **Break-even against per show:** the pass pays off from the 4th show in 30 days at every level, which is exactly the weekly host.
- **Against rivals:** level 01 at €27 sits next to Q&A With Me Starter (€26.24). Level 02 at €57 sits next to Q&A With Me Workshop (€53.38 for 4 events; the pass covers 5) and Live Lobby Studio (€44.34). Levels 03–04 stay above flat-fee rivals, consistent with pricing by audience size (L16).

Why a pass rather than a subscription:
- **Positioning:** "No subscription" stays true. The copy becomes "One price per show, or a 30-day pass for weekly hosts. Nothing renews."
- **Creator psychology:** Per show suits the first AMA because it is a low commitment with no subscription to cancel. But a meter that runs on every show makes the fourth weekly show feel like a cost, which works against the pilot's primary KPI of a second AMA within 60 days (B172) and the GTM plan's habit loop. A pass turns the next shows into ones the host has already paid for. A pass that does not renew avoids subscription fatigue and surprise renewals.
- **Payments:** a pass is one more one-off charge, which the rail can do. It needs: a "pass" entitlement that counts shows used; refund rules per show inside a pass (how D12 "not delivered" and the D19 cap of 2 automatic refunds a month apply); and a decision on unused shows at day 30. Expiry needs a legal check, like the credit rules (DECISIONS.md LEGAL). Paymentus owns the money (S15).
- **B098:** a pass that costs less per show than single shows is a volume discount, which B098 / R9.13 rules out for the MVP. **Decided 16 Nov 2026, relayed via Grobot:** lift B098 for the pass only, once checkout has launched and pilots show repeat use. No other volume discounts.

**Alternative that was not chosen** (a full-price pack if B098 had stayed on the pass): a 4-show pack at full price (€36 / €76 / €116 / €156). It is convenient, with one payment and a predictable cost, but it has no price advantage, so it does nothing for competitiveness.

**Alexander's own show (Format A):** he does not pay himself, so the price does not apply to him. The name, slot, length, language and channel are still open. A weekly cadence, if he adopts one, is the use case this pass is for. His episodes are the place to tell the "one price per show" story, and later "or a pass for weekly hosts".

**Pilot:** **Decided 16 Nov 2026, relayed via Grobot, in his words: “No free pilot shows, pilots pay.”** Pilot hosts pay at an approved price level (€9–€59). The opening offer is pending his choice among the paid options in backstage `ASKSTAGE_GTM_PLAN.md` section 5.1. Measure how many pilot hosts book a third and fourth show within 30 days; that evidence, once checkout has launched, is when the 30-day pass may be offered. The pass is not part of the opening offer.

**Site copy, once VAT is confirmed:** add "incl. VAT" next to the prices, because rivals show ex-VAT prices and an EU creator comparing them should see that AskStage's price is final. Only after Paymentus confirms the VAT reading (G5).

## 7. Decisions (decided 16 Nov 2026, relayed via Grobot)

Alexander answered on 16 Nov 2026, relayed via Grobot. Each item below is decided as recommended. None of these changes a live price or the site in this PR.

| # | Decision | Decided |
|---|---|---|
| P1 | Monthly subscription plans? | **No.** Keep per show, with no subscription |
| P2 | Add a prepaid 30-day show pass ("pay for 3, run up to 5", no auto-renew) after checkout launches and once the pilot shows repeat use? | **Yes.** Not on the site until then |
| P3 | Pass prices: 3× the show price (€27 / €57 / €87 / €117 / €147 / €177), or another multiple (for example 2.5×) | **3×** (€27 / €57 / €87 / €117 / €147 / €177), when the pass launches |
| P4 | Lift B098 (no volume discounts in the MVP) for the pass only, or wait until after the MVP | **Lift for the pass only**, once checkout has launched and pilots show repeat use. No other volume discounts |
| P5 | Unused pass shows at day 30: lapse, or carry over (needs a legal check either way) | **Lapse at day 30**, stated clearly at checkout, **pending a legal check** |
| P6 | Show "incl. VAT" on the pricing page once Paymentus confirms the VAT reading | **Yes**, once Paymentus confirms |
| P7 | Keep the level 01 €9 floor (cheapest paid call-in option found, supports L15) | **Keep** |
| P8 | Ask Scout to recheck these prices monthly (Live Lobby and Q&A With Me first) and flag any change | **Yes.** Scout rechecks competitor prices monthly |

## 8. Sources and method

- AskStage: [askstage.tv/pricing](https://askstage.tv/pricing/), [askstage.tv](https://askstage.tv/) (read 2026-11-15); backstage `docs/askstage/DECISIONS.md` (L09–L16, L24–L26, B098, C07, S15), `PHASED_PLAN.md` (session price, "How the creator is charged", D12–D19), `ASKSTAGE_GTM_PLAN.md` (#697, merged 15 Nov).
- Competitors: the vendor pages linked in section 3, read on 2026-11-15 with plain HTTP. Slido, Mentimeter, Restream (annual toggle), Ecamm and Twitch were also read with a rendered headless browser because their prices or text load with JavaScript. No page was blocked. Where a page left something unclear, the cell says UNVERIFIED with the reason.
- Exchange rate: ECB reference rate, 13 Nov 2026, €1 = $1.1052.
- Not done: no prices were changed, no one was contacted, nothing was bought, and no account or trial was created.
