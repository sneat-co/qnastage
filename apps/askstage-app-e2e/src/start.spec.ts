import { expect, type Page, test } from '@playwright/test';

// askstage.tv/start ("Host your AMA") on a phone. The first test needs only
// the app. The second signs up in place and drafts a show, so it needs the
// local Sneat stack on the emulators (sneat-apps docs/RUN-LOCAL.md: Firebase
// auth + Firestore emulators for demo-sneat-app, sneat-go on
// https://sneat-api.dev.localhost:4300); set ASKSTAGE_E2E_EMULATOR=1.
test.use({ viewport: { width: 375, height: 812 }, hasTouch: true });

const noSideScroll = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);

test('/start asks for the channel first and signs in in place', async ({
  page,
}) => {
  await page.goto('/start?code=ASK7QX2P');
  const card = page.locator('[data-test=channel-card]');
  await expect(card).toContainText('Your channel');
  await expect(page.locator('[data-test=continue]')).toHaveAttribute(
    'disabled',
    /.*/,
  );
  await page.locator('[data-test=channel] input').fill('youtube.com/@creator');
  await expect(page.locator('[data-test=preview]')).toContainText('@creator');
  await page.locator('[data-test=channel] input').fill('twitch.tv/thecreator');
  await expect(page.locator('[data-test=preview]')).toContainText('Twitch');
  await expect(page.locator('[data-test=discount-note]')).toBeVisible();
  expect(await noSideScroll(page)).toBe(true);

  await page.locator('[data-test=continue]').click();
  await expect(page.locator('[data-test=signin]')).toBeVisible();
  await expect(page.locator('sneat-auth-panel')).toBeVisible();
  // In place: no detour to /login.
  await expect(page).toHaveURL((url) => url.pathname === '/start');
  await expect(page.locator('[data-test=channel-summary]')).toContainText(
    'thecreator',
  );
  expect(await noSideScroll(page)).toBe(true);
});

test('a new host signs up on /start and lands in Studio on the drafted show', async ({
  page,
}) => {
  test.skip(
    !process.env['ASKSTAGE_E2E_EMULATOR'],
    'needs the local Sneat stack on the emulators (ASKSTAGE_E2E_EMULATOR=1)',
  );
  test.setTimeout(120_000);
  await page.goto('/start?code=ASK7QX2P');
  await page.locator('[data-test=channel] input').fill('youtube.com/@creator');
  await page.locator('[data-test=topic] input').fill('Home studio Q&A');
  await page.locator('[data-test=continue]').click();

  // Sign up with email, in place (auth emulator: any address works).
  const panel = page.locator('sneat-auth-panel');
  await panel.getByText('Sign up', { exact: true }).first().click();
  const email = `host-${Date.now()}@example.com`;
  await panel.locator('ion-input[aria-label="Email"] input').fill(email);
  await panel.locator('ion-input[aria-label="First name"] input').fill('Ada');
  await panel.locator('ion-input[aria-label="Last name"] input').fill('Host');
  await panel
    .locator('ion-input[aria-label="Password"] input')
    .fill(`e2e-${crypto.randomUUID()}`);
  await panel.locator('ion-button', { hasText: 'Sign up' }).last().click();

  // Setting up, then either the proof step (YouTube answered) or Studio.
  await expect(page.locator('[data-test=setup]')).toBeVisible({
    timeout: 30_000,
  });
  await expect(
    page.locator('[data-test=verify]').or(page.locator('ion-content h1')),
  ).toBeVisible({ timeout: 60_000 });
  if (await page.locator('[data-test=verify]').isVisible()) {
    await expect(page.locator('[data-test=claim-code]')).not.toBeEmpty();
    expect(await noSideScroll(page)).toBe(true);
    await page.locator('[data-test=later]').click();
  }
  await expect(page).toHaveURL(
    (url) =>
      /^\/studio\/show\/[a-z0-9]{6}$/i.test(url.pathname) &&
      url.searchParams.get('code') === 'ASK7QX2P',
    { timeout: 30_000 },
  );
  await expect(page.getByText('Home studio Q&A').first()).toBeVisible({
    timeout: 30_000,
  });
  expect(await noSideScroll(page)).toBe(true);
});
