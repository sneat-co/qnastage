import {
  FOUNDING_TIERS_ORDER,
  computeFoundingSavings,
  computeFoundingTableRows,
  createPriceFormatters,
  renderFoundingCellHtml,
} from './pricing-formulas.js';

(() => {
  const root = document.getElementById('qna-founding-page');
  if (!root) return;

  const studioEl = document.getElementById('qna-studio-offer-data');
  const foundingEl = document.getElementById('qna-founding-offer-data');
  if (!studioEl || !foundingEl) return;

  const studioOffers = JSON.parse(studioEl.textContent);
  const foundingOffer = JSON.parse(foundingEl.textContent);
  const tiersById = Object.fromEntries(foundingOffer.tiers.map((t) => [t.id, t]));
  const locale = document.documentElement.lang || 'en';
  const { euros } = createPriceFormatters(locale);
  const t = (key) => window.QNASTAGE_T?.[key] || key;

  function emitGaEvent(name, params) {
    if (typeof window.gtag !== 'function') return;
    window.gtag('event', name, params);
  }

  // Honest milestone progress & tier scarcity hydration from backend API when available.
  const milestoneFill = document.getElementById('qna-milestone-fill');
  const milestoneProgress = milestoneFill
    ? milestoneFill.closest('[role="progressbar"]')
    : root.querySelector('[role="progressbar"]');
  const milestoneRaised = document.getElementById('qna-milestone-raised');
  const milestonePlaces = document.getElementById('qna-milestone-places');
  const milestonePct = document.getElementById('qna-milestone-pct');

  function renderMilestone(raisedCents, milestoneCents, subscribedTotal, totalCapacity, tierCounts, liveTiers) {
    const target = milestoneCents > 0 ? milestoneCents : foundingOffer.milestoneEurCents;
    const pct = target > 0 ? Math.min(100, Math.round((raisedCents / target) * 100)) : 0;
    if (milestoneFill) milestoneFill.style.width = pct + '%';
    if (milestoneProgress) milestoneProgress.setAttribute('aria-valuenow', String(pct));
    if (milestoneRaised) milestoneRaised.textContent = euros(raisedCents);
    if (milestonePct) milestonePct.textContent = pct + '%';
    if (milestonePlaces) {
      milestonePlaces.textContent = String(subscribedTotal) + ' / ' + String(totalCapacity);
    }
    const liveByTier = {};
    if (Array.isArray(liveTiers)) {
      for (const item of liveTiers) {
        if (item && typeof item.id === 'string') liveByTier[item.id] = item;
      }
    }
    for (const tier of foundingOffer.tiers) {
      const card = root.querySelector('[data-founding-card="' + tier.id + '"]');
      if (!card) continue;
      const badgeEl = card.querySelector('[data-remaining]');
      const liveTier = liveByTier[tier.id];
      const allocated =
        liveTier && typeof liveTier.allocated === 'number' && liveTier.allocated > 0
          ? liveTier.allocated
          : tier.initialAllocation;
      const sold = tierCounts && typeof tierCounts[tier.id] === 'number' ? tierCounts[tier.id] : 0;
      const remaining =
        liveTier && typeof liveTier.remaining === 'number'
          ? Math.max(0, liveTier.remaining)
          : Math.max(0, allocated - sold);
      const soldOut = liveTier && typeof liveTier.soldOut === 'boolean' ? liveTier.soldOut : remaining === 0;
      if (badgeEl) {
        const tpl = badgeEl.dataset.template || '{remaining} / {total}';
        badgeEl.textContent = tpl
          .replace('{remaining}', String(remaining))
          .replace('{total}', String(allocated));
      }
      const cta = card.querySelector('[data-founding-cta]');
      if (cta && soldOut) {
        cta.setAttribute('aria-disabled', 'true');
        cta.removeAttribute('href');
        cta.classList.add('is-disabled');
        cta.textContent = card.dataset.soldOutLabel || cta.textContent;
      }
    }
  }

  const totalInitialPlaces = foundingOffer.tiers.reduce((sum, item) => sum + item.initialAllocation, 0);
  renderMilestone(0, foundingOffer.milestoneEurCents, 0, totalInitialPlaces, {}, []);

  if (typeof fetch === 'function') {
    fetch('/v0/qnastage/founding/status', { headers: { Accept: 'application/json' } })
      .then((res) => (res.ok ? res.json() : null))
      .then((data) => {
        if (!data || typeof data.raisedEurCents !== 'number') return;
        renderMilestone(
          data.raisedEurCents,
          data.milestoneEurCents || foundingOffer.milestoneEurCents,
          data.subscribedPlaces || 0,
          data.totalCapacity || totalInitialPlaces,
          data.tierSubscribed || {},
          data.tiers || [],
        );
      })
      .catch(() => {});
  }

  // Canonical Hosting Plan Comparison Table inside /founding-membership/
  const compareSwitcher = document.getElementById('qna-founding-compare-switch');
  function updateFoundingCompare(version) {
    const offer = studioOffers[version];
    if (!offer) return;
    const rowEls = [...root.querySelectorAll('[data-founding-row]')];
    const computed = computeFoundingTableRows(
      offer,
      foundingOffer,
      rowEls.map((r) => r.dataset.foundingRow),
    );
    rowEls.forEach((rowEl, idx) => {
      const row = computed[idx];
      for (const col of FOUNDING_TIERS_ORDER) {
        const cellEl = rowEl.querySelector('[data-col="' + col + '"]');
        if (!cellEl) continue;
        cellEl.innerHTML = renderFoundingCellHtml(row.cells[col], row.units, { euros, t });
      }
    });
  }
  if (compareSwitcher) {
    const btns = [...compareSwitcher.querySelectorAll('[data-compare-plan]')];
    for (const btn of btns) {
      btn.addEventListener('click', () => {
        btns.forEach((p) => p.setAttribute('aria-pressed', String(p === btn)));
        updateFoundingCompare(btn.dataset.comparePlan);
      });
    }
    updateFoundingCompare('solo-v1');
  }

  // Personalised Savings Calculator
  const calcState = {
    offer: 'studio-v1',
    cadence: 'monthly',
    tier: 'champion',
    months: 24,
  };
  const horizonInput = document.getElementById('qna-calc-months');
  const horizonOut = document.getElementById('qna-calc-months-out');

  function updateCalculator() {
    const offer = studioOffers[calcState.offer];
    const tier = tiersById[calcState.tier];
    if (!offer || !tier || !offer.plans[calcState.cadence]) return;
    const savings = computeFoundingSavings(offer, calcState.cadence, tier, calcState.months);

    const set = (id, value) => {
      const node = document.getElementById(id);
      if (node) node.textContent = value;
    };

    set('qna-calc-regular', euros(savings.regularCents));
    set('qna-calc-discounted', euros(savings.discountedCents));
    set('qna-calc-period-save', euros(savings.savedPerPeriodCents));
    set('qna-calc-annual-save', euros(savings.annualSavingsCents));
    set('qna-calc-credits', euros(savings.creditsCents));
    set('qna-calc-power', euros(savings.effectivePowerCents));
    set('qna-calc-covered', String(savings.coveredPeriods));
    set('qna-calc-horizon-save', euros(savings.horizonSavingsCents));
    if (horizonOut) horizonOut.textContent = String(calcState.months);
  }

  for (const field of ['offer', 'cadence', 'tier']) {
    const btns = [...root.querySelectorAll('[data-calc-' + field + ']')];
    const attr = 'calc' + field.charAt(0).toUpperCase() + field.slice(1);
    for (const btn of btns) {
      btn.addEventListener('click', () => {
        calcState[field] = btn.dataset[attr];
        btns.forEach((p) => p.setAttribute('aria-pressed', String(p === btn)));
        updateCalculator();
        emitGaEvent('founding_calculator_interact', {
          founding_tier: calcState.tier,
          hosting_plan: calcState.offer,
          billing_cadence: calcState.cadence,
        });
      });
    }
  }

  if (horizonInput) {
    horizonInput.addEventListener('input', () => {
      calcState.months = Number(horizonInput.value) || 24;
      updateCalculator();
    });
    horizonInput.addEventListener('change', () => {
      emitGaEvent('founding_calculator_interact', {
        founding_tier: calcState.tier,
        hosting_plan: calcState.offer,
        horizon_months: calcState.months,
      });
    });
  }
  updateCalculator();

  // CTA click tracking (strictly non-PII tier slug only)
  for (const cta of root.querySelectorAll('[data-founding-cta]')) {
    cta.addEventListener('click', () => {
      emitGaEvent('founding_tier_cta_click', { founding_tier: cta.dataset.foundingCta });
    });
  }

  // Opt-in Public Founding Directory Preview
  const dirList = document.getElementById('qna-directory-list');
  const dirEmpty = document.getElementById('qna-directory-empty');
  let directoryItems = [];

  function renderDirectory(filterTier) {
    if (!dirList || !dirEmpty) return;
    const filtered = filterTier === 'all'
      ? directoryItems
      : directoryItems.filter((item) => item.tier === filterTier);
    dirList.innerHTML = '';
    if (!filtered.length) {
      dirList.hidden = true;
      dirEmpty.hidden = false;
      return;
    }
    dirEmpty.hidden = true;
    dirList.hidden = false;
    for (const entry of filtered) {
      const card = document.createElement('article');
      card.className = 'directory-card';
      const badge = document.createElement('span');
      badge.className = 'founding-tier-badge';
      badge.textContent = tiersById[entry.tier]?.name || entry.tier;
      const name = document.createElement('strong');
      name.textContent = entry.displayName || entry.handle || 'Founding Member';
      card.append(badge, name);
      if (entry.handle && entry.displayName) {
        const sub = document.createElement('small');
        sub.textContent = entry.handle;
        card.append(sub);
      }
      dirList.append(card);
    }
  }

  for (const btn of root.querySelectorAll('[data-dir-filter]')) {
    btn.addEventListener('click', () => {
      const siblings = [...root.querySelectorAll('[data-dir-filter]')];
      siblings.forEach((p) => p.setAttribute('aria-pressed', String(p === btn)));
      renderDirectory(btn.dataset.dirFilter);
    });
  }

  if (typeof fetch === 'function') {
    fetch('/v0/qnastage/founding/directory', { headers: { Accept: 'application/json' } })
      .then((res) => (res.ok ? res.json() : null))
      .then((data) => {
        if (!data || !Array.isArray(data.members)) return;
        directoryItems = data.members;
        renderDirectory('all');
      })
      .catch(() => {});
  }
})();
