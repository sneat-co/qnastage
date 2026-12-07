# Canonical Branding Decision — AskStage.TV

- **Date:** 2026-12-07
- **Status:** Final founder decision (supersedes prior `QnAStage.TV` product branding)
- **Internal reference:** `sneat-co/backstage` ADR 0033 (`docs/decisions/0033-askstage-tv-canonical-branding-final-decision.md`)

## Canonical Branding

- **Product name:** `AskStage`
- **Public-facing brand:** `AskStage.TV`
- **Primary domain:** `askstage.tv` (`https://askstage.tv`)
- **Retired active brand:** `QnAStage.TV` is no longer an active product brand.
- **Defensive / contingency domains:** `qnastage.tv`, `qnastage.com`, and `qnastage.app` are retained as defensive and contingency domains redirecting traffic (`301`) to `https://askstage.tv/` without redirect loops.

## Summary of Reasoning

- **Brand conviction:** `AskStage` is natural to pronounce, memorable, inviting, and suited to spoken promotion during live broadcasts, podcasts, and creator partnerships.
- **Cross-promotion:** `AskStage.TV` pairs naturally with the founder's personal YouTube channel, **Alex Got Questions** (e.g., *"Have a question for our next guest? Head over to AskStage.TV."*).
- **Focus on launch:** The naming discussion is closed. Engineering and go-to-market effort is focused on public launch, live sessions, and onboarding first creators and paying customers.

## Stable Internal Identifiers

To avoid destructive migrations or breaking changes across Firestore, Go packages, Stripe price registries, and deployment pipelines, stable internal identifiers (`qnastage` extension ID, Go module `github.com/sneat-co/qnastage/backend`, Firestore paths under `ext/qnastage/...`, Stripe lookup keys `qnastage_*`, and repository directory paths) are intentionally preserved.
