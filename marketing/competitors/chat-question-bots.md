---
id: chat-question-bots
name: Chat question bots and overlays (Senchabot, AskLive, Bloopbot, QuestBoard)
url: https://extensions.senchabot.com/setup/featured-message
category: Twitch/Kick !q queues
pricing: Varies; mostly free or low cost (unverified per tool)
overlap: medium
stronger_than_qnastage:
- Lives inside chat, no extra page
- Mods can queue/skip
weaker_than_qnastage:
- Twitch/Kick-centric
- No upvotes, video questions or call-ins in most
- QuestBoard was a closed beta (Reddit, ~Mar 2026)
verdict: Shows the pain is real enough that streamers build their own. QnAStage is the cross-platform, call-in-capable version.
sources:
- https://extensions.senchabot.com/setup/featured-message
- https://asklive.co/en/
- https://bloopbot.com/features/viewer-questions
- https://www.reddit.com/r/Twitch_DE/comments/1rulj8i/ich_baue_gerade_ein_tool_damit_chatfragen_im/
- https://www.questboard.icu/
- https://aghenor.tv/en/widgets
- https://github.com/Jean-ardona/kindle
- https://bloopbot.com/docs/catch-viewer-questions
first_seen: '2026-11-15'
last_checked: '2026-11-21'
---

# Chat question bots and overlays (Senchabot, AskLive, Bloopbot, QuestBoard)

**What it does:** Viewers type !q in chat; questions collected for mods and shown via an OBS overlay.

**Pricing (as published, checked 2026-11-15):** Varies; mostly free or low cost (unverified per tool)

**Overlap with QnAStage:** medium

## Where it is stronger
- Lives inside chat, no extra page
- Mods can queue/skip

## Where it is weaker
- Twitch/Kick-centric
- No upvotes, video questions or call-ins in most
- QuestBoard was a closed beta (Reddit, ~Mar 2026)

## Verdict
Shows the pain is real enough that streamers build their own. QnAStage is the cross-platform, call-in-capable version.

## Sources
- https://extensions.senchabot.com/setup/featured-message
- https://asklive.co/en/
- https://bloopbot.com/features/viewer-questions
- https://www.reddit.com/r/Twitch_DE/comments/1rulj8i/ich_baue_gerade_ein_tool_damit_chatfragen_im/

## Updates
- 2026-11-20: QuestBoard now has a public site (questboard.icu): collects questions from Twitch chat and a public form, moderates and prioritises them in a dashboard, and shows them in stream via an OBS widget ('Valuable questions get lost in fast-moving chats'). Aghenor.TV offers free OBS widgets including a Question Wall (viewers submit with !q). Both are Twitch-centric, with no upvotes from a web page, video questions or call-ins.
- 2026-11-21: new entrant Kindle (open source, repo created 2026-10-26 for the Codex x TwitchCon hackathon): Twitch question queue that detects questions in chat with no command, merges duplicates even across languages (each repeat adds a vote), translates into the streamer's language, and puts one question on stream with a key press via an OBS browser source. Bloopbot's 'Catch viewer questions' docs (updated 2026-10-19) now use AI to keep only genuine questions, up to 200 waiting, 3 per viewer, moderators can run the page. Both still chat-only: no question page outside chat, no video questions, no call-ins.
- 2026-12-01: not re-checked this month (varied bots, mostly free or low cost; unverified per tool).
