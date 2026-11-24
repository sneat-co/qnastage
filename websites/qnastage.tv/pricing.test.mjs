// Exercise the same generated rows a signed-out visitor receives.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const root = new URL('./', import.meta.url);
const read = (path) => readFileSync(new URL(path, root), 'utf8');

test('each localized price row shows the allowance for its own checkout bracket', () => {
  execFileSync(process.execPath, ['build.mjs'], { cwd: root });
  const allowances = [300, 600, 900, 1200, 1500, 1800];
  for (const lang of ['en', 'de', 'es', 'fr', 'pt-br', 'ru']) {
    const prefix = lang === 'en' ? '' : lang + '/';
    const units = lang === 'en' ? '{minutes} person-minutes' : JSON.parse(read('i18n/' + lang + '/common.json'))['{minutes} person-minutes'];
    const number = new Intl.NumberFormat(lang, { useGrouping: 'always' });
    // Home page: compact 3-column table linking each audience tier to /checkout?tier=N
    const homeHtml = read('dist/' + prefix + 'index.html');
    const compactTable = homeHtml.match(/<table class="price-comparison price-compact"[^>]*>([\s\S]*?)<\/table>/)?.[1];
    assert.ok(compactTable, lang + ' home compact table');
    const compactRows = [...compactTable.matchAll(/<tr><th scope="row">([\s\S]*?)<\/tr>/g)];
    assert.equal(compactRows.length, allowances.length);
    compactRows.forEach((row, i) => {
      assert.ok(row[1].includes('<small class="price-allowance">' + units.replace('{minutes}', number.format(allowances[i])) + '</small>'));
      assert.match(row[1], new RegExp('href="/checkout\\?tier=' + i + '(?:&amp;lang=|")'));
    });
    // Pricing page: full comparison table linking each tier to /checkout?tier=N&plan=pack5
    const pricingHtml = read('dist/' + prefix + 'pricing/index.html');
    const fullTable = pricingHtml.match(/<table class="price-comparison"[^>]*>([\s\S]*?)<\/table>/)?.[1];
    assert.ok(fullTable, lang + ' pricing/ full table');
    const fullRows = [...fullTable.matchAll(/<tr><th scope="row">([\s\S]*?)<\/tr>/g)];
    assert.equal(fullRows.length, allowances.length);
    fullRows.forEach((row, i) => {
      assert.ok(row[1].includes('<small class="price-allowance">' + units.replace('{minutes}', number.format(allowances[i])) + '</small>'));
      assert.match(row[1], new RegExp('href="/checkout\\?tier=' + i + '&amp;plan=pack5'));
    });
  }
});

// prices.json must agree with the app's audience brackets (the server-verified
// tier decides the charge; this keeps the public table honest). The weekly and
// yearly totals use the app's per-show plan prices from
// apps/qnastage-app/src/app/checkout/checkout-selection.ts: weekly = single - 10
// for 4 shows, monthly = explicit per-tier amount for 12 shows.
test('prices.json matches the app audience brackets and plan prices', async () => {
  const { paidShowAudienceBrackets } = await import(
    '../../libs/extensions/qnastage/runtime/src/lib/planning/paid-show-audience-brackets.ts'
  );
  const bands = JSON.parse(read('prices.json'));
  assert.deepEqual(
    bands,
    paidShowAudienceBrackets.map(
      ({ label, single, monthly, roomPersonMinutes }) => ({
        label,
        roomPersonMinutes,
        single,
        weeklyTotal: (single - 10) * 4,
        yearlyTotal: monthly * 12,
      }),
    ),
  );
});
