import { test, expect } from '@playwright/test';

// Smoke scope: the app boots and its public routes render without crashing.

test('home page offers to join a show by code', async ({ page }) => {
  const pageErrors: string[] = [];
  page.on('pageerror', (e) => pageErrors.push(String(e)));
  await page.goto('/');
  await expect(page.locator('qnastage-root')).toBeAttached();
  await expect(page.getByText('Join a show')).toBeVisible();
  expect(pageErrors, `uncaught page errors:\n${pageErrors.join('\n')}`).toEqual([]);
});

test('the audience page renders the demo show on localhost', async ({ page }) => {
  const pageErrors: string[] = [];
  page.on('pageerror', (e) => pageErrors.push(String(e)));
  await page.goto('/ask/alex/2026-12-20?demo');
  await expect(page.getByText('Up next · by votes')).toBeVisible();
  await expect(page.getByText('Can you freeze cooked rice safely?')).toBeVisible();
  expect(pageErrors, `uncaught page errors:\n${pageErrors.join('\n')}`).toEqual([]);
});
