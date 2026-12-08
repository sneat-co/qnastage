import { expect, test } from '@playwright/test';

test.use({ viewport: { width: 375, height: 812 } });

test('closed single-show checkout preserves selection before sign-in', async ({
  page,
}) => {
  await page.goto(
    '/checkout?tier=2&plan=single&space=demo-studio&show=sh_demo0000000000000001',
  );
  await expect(
    page.getByText('Paid checkout has not opened for this plan.'),
  ).toBeVisible();
  await expect(
    page.getByRole('link', { name: 'Continue with this show' }),
  ).toHaveCount(0);
  const next = page.getByRole('link', { name: 'Manage existing purchases' });
  await expect(next).toHaveAttribute('href', '/purchases');
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await next.click();
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === '/login' &&
      decodeURIComponent(url.hash) === '#/purchases',
  );
});

test('organizer can edit the selected demo draft and return to its single-show handoff', async ({
  page,
}) => {
  await page.goto(
    '/studio/p/alex/rc8zf4?demo-plan&singleTier=2&space=demo-studio&show=sh_demo0000000000000001',
  );
  const handoff = page.locator('[data-test=single-show-handoff]');
  await expect(handoff).toContainText('AMA: home studios');
  await expect(page.locator('[data-test=publish]')).toHaveCount(0);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.locator('[data-test=edit]').click();
  await page.locator('[data-test=cancel]').click();
  await expect(handoff).toContainText('Your draft is saved.');
});
