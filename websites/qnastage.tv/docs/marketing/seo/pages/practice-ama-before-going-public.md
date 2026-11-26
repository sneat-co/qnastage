# Idea brief: practice a not-listed Q&A before going public on YouTube

Status: IDEA BRIEF ONLY, not article copy. Proposed `/guides/practice-ama-before-going-public/`. Do not write or publish the article from this brief alone. [SEO index](../README.md) · Issue [#211](https://github.com/sneat-co/qnastage/issues/211).

Source: Alexander, 26 November 2026, verbatim: “Idea for QnAStage article. Fight the fear of starting YouTube channel and going public with protected q&a sessions with friends and colleagues. This is what I am going to do myself.”

## Working title and alternatives

- Proposed: Practice your first live Q&A with friends before you go public on YouTube
- Alternatives: Start your YouTube AMA with a not-listed Q&A for friends first; Get over the fear of going on camera by practising a live Q&A privately; How to practise a live AMA before you start a public YouTube channel

## Target keywords (candidate vocabulary, not one page per phrase)

fear of starting a YouTube channel; scared to go on camera; camera shy YouTube; first YouTube video fear; practise a live Q&A / AMA before going public; not-listed live Q&A

Checked 26 November 2026 against public articles (TubeBuddy on introverts and camera discomfort; “record without publishing” / unlist early videos; faceless-channel setups). No search-volume figures are claimed.

## Angle

Alexander’s own journey: practise with friends and colleagues on a not-listed QnAStage show, then go public on [@DontAskAlexT](https://www.youtube.com/@DontAskAlexT). Main example and CTA: [https://qnastage.tv/ask/alex](https://qnastage.tv/ask/alex).

Public copy should not name his employer. If an employer is mentioned at all, use only “a Fortune 100 company”.

## Outline

1. The fear of starting a YouTube channel is usually about going public, not about talking.
2. Practise first with a small, trusted room: friends and colleagues, not the open internet.
3. On QnAStage, create a show, leave Visibility on Not listed (the default), and share only the show link.
4. What that actually protects, and what it does not (see claims below).
5. Alexander is doing this himself before going public on @DontAskAlexT; link to https://qnastage.tv/ask/alex.
6. When you are ready, switch the show to Public and set up the YouTube live.
7. A short practice checklist: who to invite, what to tell them, one topic, a few seed questions.

## Product claims to use, with evidence

Use only these for the “protected session” story. Do not call the feature private, protected, or invite-only. Use the in-app label **Not listed**.

Today, in app code:

- Visibility has two options (founder, 20 November 2026): **Not listed** (`unlisted`, default) — “Anyone with the link”; noindex; never listed on the channel page. **Public** — may appear in search and on your channel page. Evidence: `libs/extensions/qnastage/runtime/src/lib/planning/plan-labels.ts` (`VISIBILITY_OPTIONS`); `backend/dbo4qnastage/visibility.go` (AP-6d, founder-approved 19 November 2026).
- A YouTube-style **Private** option is not built: it “waits for an audience-side gate.” Same `plan-labels.ts` comment.
- No invite-only list, access code, or audience allowlist was found in the product code.
- Until Publish, the show is a staff-only preview: “Only the host, organisers and moderators see this page until the show is published.” Evidence: `audience-page.component.html`.
- After Publish, the audience page is `/show/{code}`; submissions and voting open; a question is public only after approval; the host chooses who goes on air; submissions can be paused or closed. Evidence: `SHOW_PUBLISH_SHEET.md` (H6, T-6); approve / present / `SetSubmissions` behaviour already reviewed against the app.
- “Small” / “Large” is a performance choice for how fast approved questions appear, not an access cap. The owner confirmed no audience limit on free shows (H9 / H11).

Existing guides may already describe planned MVP features (call-in, streaming to YouTube or Twitch, boosts, and so on). This brief does not remove or weaken those claims. This article should not repeat them unless they are needed, and should not present unbuilt access control as shipping.

## Internal links

Once the article exists, add-only links from `/guides/live-ama-tips/` and `/guides/ama-question-ideas/`. Also link to `/guides/host-ama-youtube-live/` and `/guides/set-a-measurable-ama-goal/`. Distinct from the unpublished first-small-audience brief (`first-live-qa-small-audience.md`): that job is a first session with few viewers; this job is the fear of going public and a not-listed practice room.

Entry: `/guides/`, search, this brief. Exit: the YouTube live guide, AMA tips, question ideas, https://qnastage.tv/ask/alex, @DontAskAlexT.

## Open questions for Alexander

1. Wording: use the in-app label Not listed, and say anyone with the link can join? Default: yes. Do not say private, protected, or invite-only.
2. Write the article now as a plan, or after at least one practice session so the first-person claim is true? Default: keep this as a brief now; write the article after one practice session.
3. Mention pairing with an unlisted YouTube stream for the video side? Default: optional, clearly as a YouTube feature, not a QnAStage setting.
4. Mention his employer in the article? Default: no. If needed, only “a Fortune 100 company”.
5. Add-only links from live-ama-tips and ama-question-ideas once the article ships? Default: yes.
6. Keep the proposed title, or prefer an alternative? Default: keep the proposed title.
