// Comprehensive unit and HTML-generator tests for pricing-formulas.js.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { LOCALES } from './i18n.mjs';
import {
  FOUNDING_TIERS_ORDER,
  applyBasisPointsDiscount,
  computeFoundingSavings,
  computeFoundingTableRows,
  computePlanTableRows,
  computeWeeklyComparisonRows,
  createPriceFormatters,
  renderFoundingTableRowsHtml,
  renderPlanTableRowsHtml,
  resolveFoundingCents,
} from './public/assets/pricing-formulas.js';

const root = new URL('./', import.meta.url);
const read = (path) => readFileSync(new URL(path, root), 'utf8');
const studioOffers = JSON.parse(read('../../backend/showpurchase/studio-pricing-v1.json'));
const foundingOffer = JSON.parse(read('../../backend/showpurchase/founding-membership-v1.json'));

test('applyBasisPointsDiscount matches Go round-half-up basis-point arithmetic', () => {
  assert.equal(applyBasisPointsDiscount(5700, 0), 5700);
  assert.equal(applyBasisPointsDiscount(5700, 2000), 4560);
  assert.equal(applyBasisPointsDiscount(9025, 2000), 7220);
  // 9025 * 3000 + 5000 = 27,080,000 -> floor/10000 = 2708 -> 9025 - 2708 = 6317
  assert.equal(applyBasisPointsDiscount(9025, 3000), 6317);
  // 9025 * 5000 + 5000 = 45,130,000 -> floor/10000 = 4513 -> 9025 - 4513 = 4512
  assert.equal(applyBasisPointsDiscount(9025, 5000), 4512);
  assert.equal(applyBasisPointsDiscount(100, 10000), 0);
  assert.equal(resolveFoundingCents({ totalCents: 10800 }, 5000), 5400);
});

test('computePlanTableRows computes canonical 5% / 10% pack discounts and yearly Monthly host', () => {
  for (const [version, expected] of [
    [
      'solo-v1',
      {
        single: 1200,
        pack5: 5700,
        pack10: 10800,
        monthly: 13200,
        monthlyPerShow: 1100,
        weekly: 4200,
        weeklyPerShow: 1050,
      },
    ],
    [
      'studio-v1',
      {
        single: 1900,
        pack5: 9025,
        pack10: 17100,
        monthly: 21000,
        monthlyPerShow: 1750,
        weekly: 6600,
        weeklyPerShow: 1650,
      },
    ],
  ]) {
    const offer = studioOffers[version];
    const packs = computePlanTableRows(offer, ['pack1', 'pack5', 'pack10']);
    assert.equal(packs[0].totalCents, expected.single);
    assert.equal(packs[0].saveFraction, 0);
    assert.equal(packs[1].totalCents, expected.pack5);
    assert.ok(Math.abs(packs[1].saveFraction - 0.05) < 1e-9);
    assert.equal(packs[2].totalCents, expected.pack10);
    assert.ok(Math.abs(packs[2].saveFraction - 0.1) < 1e-9);

    const subs = computePlanTableRows(offer, ['monthly', 'weekly']);
    assert.equal(subs[0].planKey, 'monthly');
    assert.equal(subs[0].units, 12);
    assert.equal(subs[0].interval, 'year');
    assert.equal(subs[0].intervalCount, 1);
    assert.equal(subs[0].totalCents, expected.monthly);
    assert.equal(subs[0].perShowCents, expected.monthlyPerShow);
    assert.equal(subs[0].totalCents, subs[0].perShowCents * 12);

    assert.equal(subs[1].planKey, 'weekly');
    assert.equal(subs[1].units, 4);
    assert.equal(subs[1].interval, 'week');
    assert.equal(subs[1].intervalCount, 4);
    assert.equal(subs[1].totalCents, expected.weekly);
    assert.equal(subs[1].perShowCents, expected.weeklyPerShow);
  }
});

test('computeFoundingTableRows produces exact golden matrix and preserves strict monotonicity across tiers', () => {
  const golden = {
    'solo-v1': {
      pack1: { regular: 1200, backer: 960, believer: 840, champion: 600 },
      pack5: { regular: 5700, backer: 4560, believer: 3990, champion: 2850 },
      pack10: { regular: 10800, backer: 8640, believer: 7560, champion: 5400 },
      monthly: { regular: 13200, backer: 10560, believer: 9240, champion: 6600 },
      weekly: { regular: 4200, backer: 3360, believer: 2940, champion: 2100 },
    },
    'studio-v1': {
      pack1: { regular: 1900, backer: 1520, believer: 1330, champion: 950 },
      pack5: { regular: 9025, backer: 7220, believer: 6317, champion: 4512 },
      pack10: { regular: 17100, backer: 13680, believer: 11970, champion: 8550 },
      monthly: { regular: 21000, backer: 16800, believer: 14700, champion: 10500 },
      weekly: { regular: 6600, backer: 5280, believer: 4620, champion: 3300 },
    },
  };

  for (const [version, expectedRows] of Object.entries(golden)) {
    const rows = computeFoundingTableRows(studioOffers[version], foundingOffer);
    const byKey = Object.fromEntries(rows.map((r) => [r.planKey, r]));

    for (const [planKey, expectedCols] of Object.entries(expectedRows)) {
      const row = byKey[planKey];
      for (const col of FOUNDING_TIERS_ORDER) {
        assert.equal(
          row.cells[col].totalCents,
          expectedCols[col],
          `${version} ${planKey} ${col} totalCents`,
        );
      }
    }

    // Strict per-show monotonicity inside every column:
    // 10-pack is ALWAYS cheaper per show than 5-pack, which is cheaper than single show.
    // Yearly Monthly host total is always 12x per-show cents.
    for (const col of FOUNDING_TIERS_ORDER) {
      const pack1 = byKey.pack1.cells[col].perShowCents;
      const pack5 = byKey.pack5.cells[col].perShowCents;
      const pack10 = byKey.pack10.cells[col].perShowCents;
      const monthly = byKey.monthly.cells[col].perShowCents;
      const weekly = byKey.weekly.cells[col].perShowCents;

      assert.ok(pack1 > pack5, `${version} ${col}: pack1 (${pack1}) > pack5 (${pack5})`);
      assert.ok(pack5 > pack10, `${version} ${col}: pack5 (${pack5}) > pack10 (${pack10})`);
      assert.ok(pack1 > monthly && monthly > weekly, `${version} ${col}: pack1 > monthly > weekly`);
      assert.equal(
        byKey.monthly.cells[col].totalCents,
        byKey.monthly.cells[col].perShowCents * 12,
        `${version} ${col}: monthly total equals 12x per show`,
      );
    }
  }
});

test('computeWeeklyComparisonRows and computeFoundingSavings compute accurate totals', () => {
  const soloCompare = computeWeeklyComparisonRows(studioOffers['solo-v1'], 4);
  assert.deepEqual(
    soloCompare.map((r) => [r.name, r.totalCents, r.perShowCents]),
    [
      ['single', 4800, 1200],
      ['five', 5700, 1140],
      ['ten', 10800, 1080],
      ['weekly', 4200, 1050],
    ],
  );

  const champion = foundingOffer.tiers.find((t) => t.id === 'champion');
  const studioMonthlySavings = computeFoundingSavings(studioOffers['studio-v1'], 'monthly', champion, 24);
  assert.deepEqual(studioMonthlySavings, {
    regularCents: 21000,
    discountedCents: 10500,
    savedPerPeriodCents: 10500,
    periodsPerYear: 1,
    annualSavingsCents: 10500,
    creditsCents: 100000,
    effectivePowerCents: 200000,
    coveredPeriods: 9,
    horizonSavingsCents: 21000,
  });

  const studioWeeklySavings = computeFoundingSavings(studioOffers['studio-v1'], 'weekly', champion, 12);
  assert.equal(studioWeeklySavings.periodsPerYear, 13);
  assert.equal(studioWeeklySavings.annualSavingsCents, 3300 * 13);
  assert.equal(studioWeeklySavings.horizonSavingsCents, 3300 * 13);
  assert.equal(studioWeeklySavings.coveredPeriods, Math.floor(100000 / 3300));
});

test('renderPlanTableRowsHtml & renderFoundingTableRowsHtml produce localized rows for all 6 locales', () => {
  for (const loc of LOCALES) {
    const common = loc.path ? JSON.parse(read(`i18n/${loc.path}/common.json`)) : {};
    const t = (key) => common[key] || key;

    for (const version of ['solo-v1', 'studio-v1']) {
      const packsHtml = renderPlanTableRowsHtml(studioOffers[version], version, 'packs', {
        locale: loc.lang,
        t,
        langQuery: loc.lang,
      });
      const subsHtml = renderPlanTableRowsHtml(studioOffers[version], version, 'subs', {
        locale: loc.lang,
        t,
        langQuery: loc.lang,
      });
      assert.match(packsHtml, new RegExp(`data-checkout="${version}" data-plan="pack1"`));
      assert.match(packsHtml, new RegExp(`data-checkout="${version}" data-plan="pack5"`));
      assert.match(packsHtml, new RegExp(`data-checkout="${version}" data-plan="pack10"`));
      assert.match(subsHtml, new RegExp(`data-checkout="${version}" data-plan="monthly"`));
      assert.match(subsHtml, new RegExp(`data-checkout="${version}" data-plan="weekly"`));
      assert.ok(subsHtml.includes(`&amp;lang=${encodeURIComponent(loc.lang)}`), `${loc.lang} lang query escaped`);
    }

    const foundingHtml = renderFoundingTableRowsHtml(studioOffers['solo-v1'], foundingOffer, {
      locale: loc.lang,
      t,
    });
    for (const rowKey of ['pack1', 'pack5', 'pack10', 'monthly', 'weekly']) {
      assert.match(foundingHtml, new RegExp(`data-founding-row="${rowKey}"`));
    }
    const { euros } = createPriceFormatters(loc.lang);
    assert.ok(euros(13200).includes('132'));
  }
});
