// Verify generated multi-locale marketing pages match canonical Show & Founding commercial configs.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const root = new URL('./', import.meta.url);
const read = (path) => readFileSync(new URL(path, root), 'utf8');

const locales = ['en', 'de', 'es', 'fr', 'pt-br', 'ru'];
const stalePattern = /Six sizes|person-minutes|checkout\?tier=|price-comparison|12 shows a year|billed once a year/i;

test('canonical JSON offers match expected Studio and Founding Membership launch parameters', () => {
  const studio = JSON.parse(read('../../backend/showpurchase/studio-pricing-v1.json'));
  assert.equal(studio['solo-v1'].singleCents, 1200);
  assert.equal(studio['solo-v1'].plans.pack5.totalCents, 5700);
  assert.equal(studio['solo-v1'].plans.pack10.totalCents, 10800);
  assert.equal(studio['solo-v1'].plans.monthly.totalCents, 1100);
  assert.equal(studio['solo-v1'].plans.weekly.totalCents, 4200);

  assert.equal(studio['studio-v1'].singleCents, 1900);
  assert.equal(studio['studio-v1'].plans.pack5.totalCents, 9025);
  assert.equal(studio['studio-v1'].plans.pack10.totalCents, 17100);
  assert.equal(studio['studio-v1'].plans.monthly.totalCents, 1750);
  assert.equal(studio['studio-v1'].plans.weekly.totalCents, 6600);

  const founding = JSON.parse(read('../../backend/showpurchase/founding-membership-v1.json'));
  assert.equal(founding.offerVersion, 'founding-v1');
  assert.equal(founding.currency, 'EUR');
  assert.equal(founding.milestoneEurCents, 10000000);
  assert.deepEqual(
    founding.tiers.map((t) => [t.id, t.contributionCents, t.creditsCents, t.discountBp, t.initialAllocation]),
    [
      ['backer', 25000, 25000, 2000, 200],
      ['believer', 50000, 50000, 3000, 100],
      ['champion', 100000, 100000, 5000, 50],
    ],
  );
});

test('all 6 locales render clean Solo/Studio pricing, Founding comparison, and /founding-membership/', () => {
  execFileSync(process.execPath, ['build.mjs'], { cwd: root });

  const llms = read('dist/llms.txt');
  assert.doesNotMatch(llms, stalePattern);
  assert.match(llms, /https:\/\/askstage\.tv\/founding-membership\//);

  for (const lang of locales) {
    const prefix = lang === 'en' ? '' : lang + '/';

    // Homepage preview
    const homeHtml = read('dist/' + prefix + 'index.html');
    const homePricing = homeHtml.match(/<section class="pricing pricing-home[^>]*>([\s\S]*?)<\/section>/)?.[1];
    assert.ok(homePricing, lang + ' homepage pricing');
    assert.match(homePricing, /<li>Solo Creator <span>/);
    assert.match(homePricing, /<li>Studio <span>/);
    assert.ok(homePricing.includes('href="/' + prefix + 'pricing/#qna-pay-title"'), lang + ' home pricing link');
    assert.ok(homePricing.includes('href="/' + prefix + 'founding-membership/"'), lang + ' home founding link');
    assert.doesNotMatch(homePricing, stalePattern);

    // Pricing page: Solo Creator, Studio, 2 titled tables per card (no tabs), Founding comparison inside Founding card, .wrap width alignment
    const pricingHtml = read('dist/' + prefix + 'pricing/index.html');
    assert.doesNotMatch(pricingHtml, stalePattern, lang + ' pricing stale content');
    assert.doesNotMatch(pricingHtml, /equity dilution/i, lang + ' pricing equity dilution');
    assert.ok(!pricingHtml.includes('data-buy='), lang + ' pricing plan cards must not use tabs');
    assert.ok(!pricingHtml.includes('class="page-pad'), lang + ' pricing page uses .wrap matching header/footer');
    assert.match(pricingHtml, /<script id="qna-studio-offer-data" type="application\/json">/);
    assert.match(pricingHtml, /<script id="qna-founding-offer-data" type="application\/json">/);
    for (const offerId of ['solo-v1', 'studio-v1']) {
      for (const planKey of ['pack1', 'pack5', 'pack10', 'monthly', 'weekly']) {
        assert.ok(
          pricingHtml.includes(`data-checkout="${offerId}" data-plan="${planKey}"`),
          `${lang} missing ${offerId} ${planKey} action`,
        );
      }
    }
    const foundingCard = pricingHtml.match(/<div class="founding-card">[\s\S]*?<table class="founding-compare-table"[\s\S]*?<\/table>[\s\S]*?<\/div><\/div><div class="includes-block">/)?.[0];
    assert.ok(foundingCard, lang + ' founding comparison table must be inside founding-card');
    for (const rowKey of ['pack1', 'pack5', 'pack10', 'monthly', 'weekly']) {
      assert.match(foundingCard, new RegExp(`data-founding-row="${rowKey}"`), lang + ' row ' + rowKey);
    }

    // Dedicated Founding Membership page
    const foundingHtml = read('dist/' + prefix + 'founding-membership/index.html');
    assert.doesNotMatch(foundingHtml, stalePattern, lang + ' founding stale content');
    assert.doesNotMatch(
      foundingHtml,
      /equity dilution|Anteilsverwässerung|dilución de capital|dilution du capital|diluição societária|размытия доли/i,
      lang + ' founding equity dilution removed',
    );
    assert.ok(!foundingHtml.includes('class="page-pad'), lang + ' founding page uses .wrap matching header/footer');
    assert.match(foundingHtml, /id="qna-founding-page"/);
    assert.match(foundingHtml, /id="qna-milestone-fill"/);
    assert.match(foundingHtml, /id="qna-calc-months"/);
    assert.match(foundingHtml, /id="qna-directory-empty"/);
    assert.match(foundingHtml, /id="guarantee"/);
    for (const tier of ['backer', 'believer', 'champion']) {
      assert.match(foundingHtml, new RegExp(`data-founding-card="${tier}"`));
      assert.match(foundingHtml, new RegExp(`/checkout\\?founding=${tier}`));
    }
    const faqSection = foundingHtml.match(/id="faq"[\s\S]*?<div class="faq">([\s\S]*?)<\/div>/)?.[1] || '';
    const faqCount = (faqSection.match(/<details>/g) || []).length;
    assert.equal(faqCount, 24, lang + ' founding FAQ count');
    assert.doesNotMatch(
      foundingHtml,
      /direct roadmap input|hosting power|FIFO|not transferable or assignable|upgrade path or higher-tier allocation opens later/i,
      lang + ' founding prohibited/outdated claims',
    );
    assert.match(foundingHtml, /aria-valuemax="100"/, lang + ' progressbar aria-valuemax');

    // Other cleaned marketing & policy pages
    for (const rel of [
      'how-it-works/index.html',
      'compare/live-qa-question-tools/index.html',
      'guides/ama-for-large-audience/index.html',
      'guides/how-to-run-live-qa/index.html',
      'payment-and-refund-policy/index.html',
    ]) {
      const pageHtml = read('dist/' + prefix + rel);
      assert.doesNotMatch(pageHtml, stalePattern, `${lang}/${rel} stale content`);
    }
  }

  const foundingJs = read('dist/assets/founding-membership.js');
  assert.match(foundingJs, /setAttribute\(['"]aria-valuenow['"]/);
  assert.match(foundingJs, /removeAttribute\(['"]href['"]\)/);
});
