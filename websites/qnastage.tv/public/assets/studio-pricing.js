(() => {
  const root = document.querySelector('#main.studio-showcase');
  const catalogue = JSON.parse(document.getElementById('qna-studio-offer-data').textContent);
  const foundingEl = document.getElementById('qna-founding-offer-data');
  const foundingOffer = foundingEl ? JSON.parse(foundingEl.textContent) : null;
  const all = (selector) => [...root.querySelectorAll(selector)];
  const el = (id) => root.querySelector('#qna-' + id);
  const t = (key) => window.QNASTAGE_T?.[key] || key;
  const locale = document.documentElement.lang;
  const money = new Intl.NumberFormat(locale, {style: 'currency', currency: 'EUR', trailingZeroDisplay: 'stripIfInteger'});
  const percentage = new Intl.NumberFormat(locale, {maximumFractionDigits: 1, style: 'percent'});
  const euros = (cents) => money.format(Math.round(cents) / 100);

  const subInterval = (planKey) => ({
    weekly: t('every 4 weeks'),
    monthly: t('per month'),
  })[planKey];

  function applyBasisPointsDiscount(baseCents, bp) {
    const discount = Math.floor((baseCents * bp + 5000) / 10000);
    return discount >= baseCents ? 0 : baseCents - discount;
  }

  function resolveFoundingCents(singleCents, planKey, planObj, discountBp) {
    if (!discountBp) return planObj.totalCents;
    const isPack = planKey === 'pack1' || planKey === 'pack5' || planKey === 'pack10';
    const base = isPack && singleCents > 0 ? singleCents * planObj.units : planObj.totalCents;
    return Math.min(planObj.totalCents, applyBasisPointsDiscount(base, discountBp));
  }

  function hydratePlanTables() {
    for (const card of all('[data-offer]')) {
      const version = card.dataset.offer;
      const offer = catalogue[version];
      if (!offer) continue;
      for (const row of card.querySelectorAll('[data-offer-row]')) {
        const planKey = row.dataset.offerRow;
        const planObj = offer.plans[planKey];
        if (!planObj) continue;
        const unitCell = row.querySelector('[data-cell="per-show"]');
        const saveCell = row.querySelector('[data-cell="save"]');
        const totalCell = row.querySelector('[data-cell="total"]');
        if (unitCell) unitCell.textContent = euros(planObj.totalCents / planObj.units);
        if (saveCell) {
          const baseCents = offer.singleCents * planObj.units;
          saveCell.textContent = baseCents > planObj.totalCents
            ? percentage.format(1 - planObj.totalCents / baseCents)
            : '';
        }
        if (totalCell) {
          const intervalLabel = subInterval(planKey);
          if (intervalLabel) {
            totalCell.innerHTML = euros(planObj.totalCents) + ' <small>' + intervalLabel + '</small>';
          } else {
            totalCell.textContent = euros(planObj.totalCents);
          }
        }
        const checkout = row.querySelector('[data-checkout]');
        if (checkout && locale && locale !== 'en') {
          checkout.setAttribute(
            'href',
            '/checkout?offer=' + encodeURIComponent(version) + '&plan=' + encodeURIComponent(planKey) + '&lang=' + encodeURIComponent(locale),
          );
        }
      }
    }
  }

  const current = (id) => el(id).querySelector('[aria-pressed="true"]').dataset.choice;
  function updateComparison() {
    const {singleCents, plans} = catalogue[current('plan')];
    const count = Number(current('use'));
    const rows = [
      ['single', singleCents * count, singleCents],
      ['five', plans.pack5.totalCents, plans.pack5.totalCents / 5],
      ['ten', plans.pack10.totalCents, plans.pack10.totalCents / 10],
      ['weekly', plans.weekly.totalCents, plans.weekly.totalCents / count],
    ];
    for (const [name, total, unit] of rows) {
      el(name + '-total').textContent = euros(total);
      el(name + '-rate').textContent = euros(unit) + (name === 'five' || name === 'ten' ? '*' : '');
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
    const tiersById = Object.fromEntries(foundingOffer.tiers.map((tier) => [tier.id, tier]));
    for (const row of all('[data-founding-row]')) {
      const planKey = row.dataset.foundingRow;
      const planObj = offer.plans[planKey];
      if (!planObj) continue;
      for (const col of ['regular', 'backer', 'believer', 'champion']) {
        const cell = row.querySelector('[data-col="' + col + '"]');
        if (!cell) continue;
        const bp = col === 'regular' ? 0 : (tiersById[col]?.discountBp || 0);
        const finalCents = resolveFoundingCents(offer.singleCents, planKey, planObj, bp);
        if (planObj.units > 1) {
          const perShow = t('{price} per show').replace('{price}', euros(finalCents / planObj.units));
          cell.innerHTML = euros(finalCents) + ' <small>' + perShow + '</small>';
        } else {
          cell.textContent = euros(finalCents);
        }
      }
    }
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
