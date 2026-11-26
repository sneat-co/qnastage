import { expect, type Page, test } from '@playwright/test';

test.use({ viewport: { width: 375, height: 812 }, ignoreHTTPSErrors: true });

test('visitors draft on the team Ask page before sign-in', async ({ page }) => {
  const posts: string[] = [];
  await page.route('**/v0/qnastage/ask/qnastage', (route) =>
    route.fulfill({
      json: {
        consentVersion: 'ask-publication-v1',
        questions: [{ id: 'published', text: 'What is QnAStage?' }],
      },
    }),
  );
  await page.route('**/v0/qnastage/submit_ask_question', (route) => {
    posts.push(route.request().postData() ?? '');
    return route.abort();
  });

  await page.goto('/ask/qnastage');
  await expect(
    page.getByRole('heading', { name: 'Ask the QnAStage team' }),
  ).toBeVisible();
  await expect(
    page.getByRole('img', {
      name: 'A woman wearing headphones speaks into a microphone.',
    }),
  ).toHaveJSProperty('naturalWidth', 900);
  await expect(page.getByText('What is QnAStage?')).toBeVisible();
  const question = page.getByRole('textbox', { name: 'Your question' });
  const signIn = page.getByRole('button', {
    name: 'Sign in to send',
    exact: true,
  });
  await expect(page.locator('sneat-auth-panel')).toHaveCount(0);
  await question.fill('When is the next show?');
  await expect(signIn).toBeDisabled();
  await page.getByRole('checkbox', { name: /I agree/ }).check();
  await signIn.click();
  await expect(page.locator('sneat-auth-panel')).toBeVisible();
  await expect(page).toHaveURL(/\/ask\/qnastage$/);
  await expect(question).toHaveValue('When is the next show?');
  expect(posts).toEqual([]);

  await page.reload();
  await expect(question).toHaveValue('When is the next show?');
  await expect(page.locator('sneat-auth-panel')).toBeVisible();
  await page.getByRole('button', { name: 'Cancel sign-in' }).click();
  await expect(question).toBeEditable();
  await expect(
    page.getByRole('checkbox', { name: /I agree/ }),
  ).not.toBeChecked();
});

test('an author sends once, a manager publishes, and the author withdraws', async ({
  browser,
  page,
  baseURL,
}) => {
  const managerEmail = process.env['QNASTAGE_E2E_ASK_MANAGER_EMAIL'];
  const managerPassword = process.env['QNASTAGE_E2E_ASK_MANAGER_PASSWORD'];
  // The local host must be running with the team page and a test manager seeded.
  // eslint-disable-next-line playwright/no-skipped-test
  test.skip(
    !managerEmail || !managerPassword,
    'needs an emulator team Ask fixture',
  );
  test.setTimeout(120_000);

  const firestorePort = process.env['QNASTAGE_E2E_FIRESTORE_PORT'];
  const moveFirestore = async (tab: Page) => {
    if (!firestorePort) return;
    await tab.route('http://127.0.0.1:8080/**', (route) =>
      route.continue({
        url: route
          .request()
          .url()
          .replace(':8080/', ':' + firestorePort + '/'),
      }),
    );
  };
  const signIn = async (tab: Page, email: string, password: string) => {
    const panel = tab.locator('sneat-auth-panel');
    await panel.getByRole('textbox', { name: 'Email' }).fill(email);
    await panel.getByRole('textbox', { name: 'Password' }).fill(password);
    await panel.getByRole('button', { name: 'Sign in', exact: true }).click();
  };
  const submit = async (tab: Page, text: string, button: string) => {
    await tab.getByRole('textbox', { name: 'Your question' }).fill(text);
    await tab.getByRole('checkbox', { name: /I agree/ }).check();
    await tab.getByRole('button', { name: button, exact: true }).click();
  };

  const email = `ask-author-${crypto.randomUUID()}@example.com`;
  const password = crypto.randomUUID();
  const author = await fetch(
    'http://127.0.0.1:9099/identitytoolkit.googleapis.com/v1/accounts:signUp?key=emulator',
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password, returnSecureToken: true }),
    },
  );
  expect(author.ok).toBe(true);

  const manager = await browser.newPage({ baseURL, ignoreHTTPSErrors: true });
  const receipt = 'Your question was sent for review.';
  const question = `Can I replay a show? ${crypto.randomUUID()}`;
  let sent = 0;
  page.on('request', (request) => {
    if (
      request.url().endsWith('/submit_ask_question') &&
      request.method() === 'POST'
    )
      sent++;
  });
  try {
    await moveFirestore(page);
    await moveFirestore(manager);
    await page.goto('/ask/qnastage');
    await submit(page, question, 'Sign in to send');
    await signIn(page, email, password);
    await expect(page.getByText(receipt)).toBeVisible({ timeout: 30_000 });
    expect(sent).toBe(1);
    await page.reload();
    await expect(page.getByText(receipt)).toBeVisible();
    await expect(page.getByText(question)).toHaveCount(0);
    expect(sent).toBe(1);

    await manager.goto('/ask/qnastage');
    await manager.getByRole('link', { name: 'Sign in to moderate' }).click();
    await signIn(manager, managerEmail!, managerPassword!);
    await expect(manager).toHaveURL(/\/ask\/qnastage$/, { timeout: 30_000 });
    const pending = manager.locator('article').filter({ hasText: question });
    await pending.getByRole('button', { name: 'Approve', exact: true }).click();
    await page.reload();
    await expect(page.getByText(question, { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Withdraw question' }).click();
    await expect(page).toHaveURL(/\/ask\/qnastage$/);
    await expect(page.getByText(question)).toHaveCount(0);
  } finally {
    await manager.close();
  }
});

test('claimed Ask handles have separate questions and drafts', async ({
  page,
}) => {
  await page.route('**/v0/qnastage/ask/*', (route) => {
    const handle = decodeURIComponent(
      new URL(route.request().url()).pathname.split('/').at(-1) ?? '',
    );
    return route.fulfill({
      json: {
        handle,
        consentVersion: 'ask-publication-v1',
        questions: [{ id: 'published', text: 'Question for ' + handle }],
      },
    });
  });
  await page.goto('/ask/caf%C3%A9-studio');
  await expect(
    page.getByRole('heading', { name: 'Ask café-studio' }),
  ).toBeVisible();
  await expect(page.getByText('Question for café-studio')).toBeVisible();
  await expect(
    page.getByRole('img', {
      name: 'A woman wearing headphones speaks into a microphone.',
    }),
  ).toHaveCount(0);
  const text = page.getByRole('textbox', { name: 'Your question' });
  await text.fill('A private draft for the café');
  await page.getByRole('checkbox', { name: /I agree/ }).check();
  await page.getByRole('button', { name: 'Sign in to send' }).click();
  await expect(page.locator('sneat-auth-panel')).toBeVisible();
  await page.goto('/ask/qnastage');
  await expect(page.getByText('Question for qnastage')).toBeVisible();
  await expect(text).toHaveValue('');
  await page.goto('/ask/caf%C3%A9-studio');
  await expect(text).toHaveValue('A private draft for the café');
  await expect(page.locator('sneat-auth-panel')).toBeVisible();
});
