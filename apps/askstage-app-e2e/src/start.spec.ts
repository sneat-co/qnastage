import { expect, type Page, test } from '@playwright/test';

// askstage.tv/start ("Host your AMA") on a phone. The first test needs only
// the app. The second signs in in place and drafts a show, so it needs the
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

test('a new host signs in on /start and lands in Studio on the drafted show', async ({
  page,
}) => {
  // Without the local stack there is nothing to sign in to: skip, by design.
  // eslint-disable-next-line playwright/no-skipped-test
  test.skip(
    !process.env['ASKSTAGE_E2E_EMULATOR'],
    'needs the local Sneat stack on the emulators (ASKSTAGE_E2E_EMULATOR=1)',
  );
  test.setTimeout(120_000);
  await page.goto('/start?code=ASK7QX2P');
  // Twitch: no YouTube ownership claim, so the path is the same with or
  // without a YouTube API key on the local server.
  await page.locator('[data-test=channel] input').fill('twitch.tv/thecreator');
  await page.locator('[data-test=topic] input').fill('Home studio Q&A');
  await page.locator('[data-test=continue]').click();

  // Sign in with email and password, in place. The account is made in the
  // auth emulator first (localhost:9099, project demo-sneat-app); a new user
  // record is prepared by the panel as for any first sign-in.
  const email = `host-${Date.now()}@example.com`;
  const password = `e2e-${crypto.randomUUID()}`;
  const made = await fetch(
    'http://localhost:9099/identitytoolkit.googleapis.com/v1/accounts:signUp?key=emulator',
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password, returnSecureToken: true }),
    },
  );
  expect(made.ok).toBe(true);
  const panel = page.locator('sneat-auth-panel');
  // Ionic moves aria-label from ion-input to its inner input: find by role.
  const box = (name: string) => panel.getByRole('textbox', { name });
  await box('Email').fill(email);
  await box('Password').fill(password);
  await panel.getByRole('button', { name: 'Sign in', exact: true }).click();

  // Studio on the drafted show (the setting-up card can be too brief to
  // see on a fast local stack). The code is held on the device for this
  // account's checkout, never in Studio's URL.
  await expect(page).toHaveURL(
    (url) =>
      /^\/studio\/show\/[a-z0-9]{6}$/i.test(url.pathname) &&
      !url.searchParams.has('code'),
    { timeout: 30_000 },
  );
  const held = await page.evaluate(() =>
    JSON.parse(localStorage.getItem('askstage.discountLinks') ?? '{}'),
  );
  expect(held.code).toBe('ASK7QX2P');
  expect(typeof held.owner).toBe('string');
  await expect(page.getByText('Home studio Q&A').first()).toBeVisible({
    timeout: 30_000,
  });
  expect(await noSideScroll(page)).toBe(true);
});
