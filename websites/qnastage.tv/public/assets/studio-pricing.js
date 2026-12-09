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
  const selection = {buy: 'pack', qty: '1', cadence: 'weekly'};
  let reviewed;

  const period = (plan) => ({
    pack1: t('one-time'),
    pack5: t('one-time'),
    pack10: t('one-time'),
    weekly: t('every 4 weeks'),
    monthly: t('per month'),
  })[plan];
  const showCount = (units) => units === 1 ? t('1 show') : t('{count} shows').replace('{count}', units);
  const label = (version) => version === 'solo-v1' ? t('Solo Creator') : t('Studio');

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

  function updatePlans() {
    const subscription = selection.buy === 'subscription';
    const plan = subscription ? selection.cadence : 'pack' + selection.qty;
    all('[data-packs]').forEach((group) => { group.hidden = subscription; });
    all('[data-cadences]').forEach((group) => { group.hidden = !subscription; });
    const summaries = all('[data-offer]').map((card) => {
      const version = card.dataset.offer;
      const {units, totalCents} = catalogue[version].plans[plan];
      const price = card.querySelector('.amount strong');
      price.textContent = euros(totalCents);
      card.querySelector('.amount span').textContent = period(plan);
      card.querySelector('.unit').textContent = showCount(units) + ' · ' +
        t('{price} per show').replace('{price}', euros(totalCents / units));
      const checkout = card.querySelector('[data-checkout]');
      if (checkout) {
        const lang = locale && locale !== 'en' ? '&lang=' + encodeURIComponent(locale) : '';
        checkout.setAttribute('href', '/checkout?offer=' + encodeURIComponent(version) + '&plan=' + encodeURIComponent(plan) + lang);
      }
      const summary = label(version) + ' · ' + price.textContent + ' ' + period(plan);
      if (reviewed === version) el('order-total').textContent = summary + ' · ' + showCount(units) + ' · ' + t('VAT included');
      return summary;
    });
    el('offer-status').textContent = summaries.join('. ');
  }

  for (const button of all('[data-cadence]')) {
    const offer = catalogue[button.closest('[data-offer]').dataset.offer];
    const {units, totalCents} = offer.plans[button.dataset.cadence];
    const savings = percentage.format(1 - totalCents / (units * offer.singleCents));
    button.querySelector('[data-saving]').textContent = t('{percentage} off').replace('{percentage}', savings);
  }

  for (const field of ['buy', 'qty', 'cadence']) {
    const controls = all('[data-' + field + ']');
    for (const button of controls) {
      button.addEventListener('click', () => {
        selection[field] = button.dataset[field];
        controls.forEach((peer) => peer.setAttribute('aria-pressed', String(peer.dataset[field] === selection[field])));
        updatePlans();
      });
    }
  }

  all('[data-review]').forEach((button) => button.addEventListener('click', () => {
    reviewed = button.dataset.review;
    el('order').hidden = false;
    updatePlans();
    el('order').scrollIntoView({block: 'nearest'});
  }));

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

  updatePlans();
  updateComparison();
})();
