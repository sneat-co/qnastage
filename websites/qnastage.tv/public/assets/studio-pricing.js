import {
  FOUNDING_TIERS_ORDER,
  computeFoundingTableRows,
  computePlanTableRows,
  computeWeeklyComparisonRows,
  createPriceFormatters,
  renderFoundingCellHtml,
} from './pricing-formulas.js';

(() => {
  const root = document.querySelector('#main.studio-showcase');
  const catalogue = JSON.parse(document.getElementById('qna-studio-offer-data').textContent);
  const foundingEl = document.getElementById('qna-founding-offer-data');
  const foundingOffer = foundingEl ? JSON.parse(foundingEl.textContent) : null;
  const all = (selector) => [...root.querySelectorAll(selector)];
  const el = (id) => root.querySelector('#qna-' + id);
  const t = (key) => window.QNASTAGE_T?.[key] || key;
  const locale = document.documentElement.lang || 'en';
  const { euros, percent } = createPriceFormatters(locale);

  const subInterval = (planKey) => ({
    weekly: t('every 4 weeks'),
    monthly: t('per year'),
  })[planKey];

  function hydratePlanTables() {
    for (const card of all('[data-offer]')) {
      const version = card.dataset.offer;
      const offer = catalogue[version];
      if (!offer) continue;
      const rowEls = [...card.querySelectorAll('[data-offer-row]')];
      const computed = computePlanTableRows(
        offer,
        rowEls.map((r) => r.dataset.offerRow),
      );
      rowEls.forEach((rowEl, idx) => {
        const row = computed[idx];
        const unitCell = rowEl.querySelector('[data-cell="per-show"]');
        const saveCell = rowEl.querySelector('[data-cell="save"]');
        const totalCell = rowEl.querySelector('[data-cell="total"]');
        if (unitCell) unitCell.textContent = euros(row.perShowCents);
        if (saveCell) saveCell.textContent = percent(row.saveFraction);
        if (totalCell) {
          const intervalLabel = subInterval(row.planKey);
          if (intervalLabel) {
            totalCell.innerHTML = euros(row.totalCents) + ' <small>' + intervalLabel + '</small>';
          } else {
            totalCell.textContent = euros(row.totalCents);
          }
        }
        const checkout = rowEl.querySelector('[data-checkout]');
        if (checkout && locale && locale !== 'en') {
          checkout.setAttribute(
            'href',
            '/checkout?offer=' + encodeURIComponent(version) + '&plan=' + encodeURIComponent(row.planKey) + '&lang=' + encodeURIComponent(locale),
          );
        }
      });
    }
  }

  const current = (id) => el(id).querySelector('[aria-pressed="true"]').dataset.choice;
  function updateComparison() {
    const offer = catalogue[current('plan')];
    const count = Number(current('use'));
    for (const { name, totalCents, perShowCents } of computeWeeklyComparisonRows(offer, count)) {
      el(name + '-total').textContent = euros(totalCents);
      el(name + '-rate').textContent = euros(perShowCents) + (name === 'five' || name === 'ten' ? '*' : '');
    }
  }

  for (const id of ['plan', 'use']) {
    const buttons = [...el(id).querySelectorAll('[data-choice]')];
    for (const button of buttons) {
      button.addEventListener('click', () => {
        buttons.forEach((peer) => peer.setAttribute('aria-pressed', String(peer === button)));
        updateComparison();
      });
    }
  }

  function updateFoundingCompare(version) {
    if (!foundingOffer) return;
    const offer = catalogue[version];
    if (!offer) return;
    const rowEls = all('[data-founding-row]');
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

  const foundingSwitcher = el('founding-plan');
  if (foundingSwitcher) {
    const buttons = [...foundingSwitcher.querySelectorAll('[data-founding-choice]')];
    for (const button of buttons) {
      button.addEventListener('click', () => {
        buttons.forEach((peer) => peer.setAttribute('aria-pressed', String(peer === button)));
        updateFoundingCompare(button.dataset.foundingChoice);
      });
    }
    const active = foundingSwitcher.querySelector('[aria-pressed="true"]');
    updateFoundingCompare(active ? active.dataset.foundingChoice : 'solo-v1');
  }

  hydratePlanTables();
  updateComparison();
})();
