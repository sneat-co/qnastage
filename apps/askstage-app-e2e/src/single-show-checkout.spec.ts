import { expect, test } from '@playwright/test';

test.use({ viewport: { width: 375, height: 812 } });

test('single-show checkout retains the selected show through sign-in', async ({
  page,
}) => {
  await page.goto(
    '/checkout?tier=2&plan=single&space=demo-studio&show=sh_demo0000000000000001',
  );
  const next = page.getByRole('link', { name: 'Continue with this show' });
  await expect(next).toHaveAttribute(
    'href',
    '/purchases?tier=2&plan=single&space=demo-studio&show=sh_demo0000000000000001',
  );
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await next.click();
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === '/login' &&
      decodeURIComponent(url.hash) ===
        '#/purchases?tier=2&plan=single&space=demo-studio&show=sh_demo0000000000000001',
  );
});

test('organizer can edit the selected demo draft and return to its single-show handoff', async ({
  page,
}) => {
  await page.goto(
    '/rc8zf4?demo-plan&singleTier=2&space=demo-studio&show=sh_demo0000000000000001',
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
