export const FOUNDING_TIERS_ORDER = ['regular', 'backer', 'believer', 'champion'];
export const DEFAULT_FOUNDING_PLANS = ['pack1', 'pack5', 'pack10', 'monthly', 'weekly'];

export function applyBasisPointsDiscount(baseCents, bp) {
  if (!bp) return baseCents;
  const discount = Math.floor((baseCents * bp + 5000) / 10000);
  return discount >= baseCents ? 0 : baseCents - discount;
}

export function resolveFoundingCents(planObj, discountBp) {
  return applyBasisPointsDiscount(planObj.totalCents, discountBp || 0);
}

export function computePlanTableRows(offer, planKeys) {
  return planKeys.map((planKey) => {
    const planObj = offer.plans[planKey];
    if (!planObj) {
      throw new Error(`Unknown plan "${planKey}" in offer`);
    }
    const singleBaseCents = offer.singleCents * planObj.units;
    const saveFraction =
      singleBaseCents > planObj.totalCents
        ? 1 - planObj.totalCents / singleBaseCents
        : 0;
    return {
      planKey,
      units: planObj.units,
      totalCents: planObj.totalCents,
      perShowCents: planObj.totalCents / planObj.units,
      singleBaseCents,
      saveFraction,
      interval: planObj.interval || null,
      intervalCount: planObj.intervalCount || null,
    };
  });
}

export function computeFoundingTableRows(
  offer,
  foundingOffer,
  planKeys = DEFAULT_FOUNDING_PLANS,
) {
  const tiersById = Object.fromEntries(
    foundingOffer.tiers.map((tier) => [tier.id, tier]),
  );
  return planKeys.map((planKey) => {
    const planObj = offer.plans[planKey];
    if (!planObj) {
      throw new Error(`Unknown plan "${planKey}" in offer`);
    }
    const cells = {};
    for (const col of FOUNDING_TIERS_ORDER) {
      const bp = col === 'regular' ? 0 : tiersById[col]?.discountBp || 0;
      const totalCents = resolveFoundingCents(planObj, bp);
      cells[col] = {
        totalCents,
        perShowCents: totalCents / planObj.units,
        discountBp: bp,
        savedCents: Math.max(0, planObj.totalCents - totalCents),
      };
    }
    return {
      planKey,
      units: planObj.units,
      interval: planObj.interval || null,
      intervalCount: planObj.intervalCount || null,
      cells,
    };
  });
}

export function computeWeeklyComparisonRows(offer, showCount) {
  const { singleCents, plans } = offer;
  return [
    { name: 'single', totalCents: singleCents * showCount, perShowCents: singleCents },
    { name: 'five', totalCents: plans.pack5.totalCents, perShowCents: plans.pack5.totalCents / 5 },
    { name: 'ten', totalCents: plans.pack10.totalCents, perShowCents: plans.pack10.totalCents / 10 },
    { name: 'weekly', totalCents: plans.weekly.totalCents, perShowCents: plans.weekly.totalCents / showCount },
  ];
}

export function computeFoundingSavings(offer, cadence, tier, horizonMonths) {
  const planObj = offer.plans[cadence];
  if (!planObj) {
    throw new Error(`Unknown cadence "${cadence}" in offer`);
  }
  const regularCents = planObj.totalCents;
  const discountedCents = resolveFoundingCents(planObj, tier.discountBp);
  const savedPerPeriodCents = Math.max(0, regularCents - discountedCents);
  const periodsPerYear = cadence === 'weekly' ? 13 : 1;
  const annualSavingsCents = savedPerPeriodCents * periodsPerYear;
  const horizonSavingsCents =
    cadence === 'weekly'
      ? savedPerPeriodCents * Math.round((horizonMonths * 13) / 12)
      : Math.round((savedPerPeriodCents * horizonMonths) / 12);
  const effectivePowerCents = Math.round(
    (tier.creditsCents * 10000) / (10000 - tier.discountBp),
  );
  const coveredPeriods =
    discountedCents > 0 ? Math.floor(tier.creditsCents / discountedCents) : 0;

  return {
    regularCents,
    discountedCents,
    savedPerPeriodCents,
    periodsPerYear,
    annualSavingsCents,
    creditsCents: tier.creditsCents,
    effectivePowerCents,
    coveredPeriods,
    horizonSavingsCents,
  };
}

export function createPriceFormatters(locale = 'en', currency = 'EUR') {
  const money = new Intl.NumberFormat(locale, {
    style: 'currency',
    currency,
    trailingZeroDisplay: 'stripIfInteger',
  });
  const percentage = new Intl.NumberFormat(locale, {
    maximumFractionDigits: 1,
    style: 'percent',
  });
  return {
    money,
    percentage,
    euros: (cents) => money.format(Math.round(cents) / 100),
    percent: (fraction) => (fraction > 0 ? percentage.format(fraction) : ''),
  };
}

export function renderFoundingCellHtml(cell, units, { euros, t = (k) => k }) {
  if (units > 1) {
    const perShow = t('{price} per show').replace('{price}', euros(cell.perShowCents));
    return `${euros(cell.totalCents)} <small>${perShow}</small>`;
  }
  return euros(cell.totalCents);
}

function getPlanLabel(planKey, t) {
  switch (planKey) {
    case 'pack1':
      return { title: t('1 show'), sub: '', action: t('Buy'), intervalLabel: '' };
    case 'pack5':
      return { title: t('5 shows'), sub: '', action: t('Buy'), intervalLabel: '' };
    case 'pack10':
      return { title: t('10 shows'), sub: '', action: t('Buy'), intervalLabel: '' };
    case 'monthly':
      return {
        title: t('Monthly host'),
        sub: t('12 shows per year'),
        action: t('Subscribe'),
        intervalLabel: t('per year'),
      };
    case 'weekly':
      return {
        title: t('Weekly host'),
        sub: t('4 shows every 4 weeks'),
        action: t('Subscribe'),
        intervalLabel: t('every 4 weeks'),
      };
    default:
      throw new Error(`Unsupported plan key "${planKey}"`);
  }
}

function getFoundingRowLabel(planKey, t) {
  switch (planKey) {
    case 'pack1':
      return { title: t('Single show'), sub: t('1 show, pay once') };
    case 'pack5':
      return { title: t('5-pack'), sub: t('5 shows, pay once') };
    case 'pack10':
      return { title: t('10-pack'), sub: t('10 shows, pay once') };
    case 'monthly':
      return { title: t('Monthly host'), sub: t('12 shows per year, billed yearly') };
    case 'weekly':
      return { title: t('Weekly host'), sub: t('4 shows every 4 weeks') };
    default:
      throw new Error(`Unsupported founding row key "${planKey}"`);
  }
}

export function renderPlanTableRowsHtml(
  offer,
  offerVersion,
  group,
  { locale = 'en', t = (k) => k, langQuery = '' } = {},
) {
  const planKeys = group === 'packs' ? ['pack1', 'pack5', 'pack10'] : ['monthly', 'weekly'];
  const rows = computePlanTableRows(offer, planKeys);
  const { euros, percent } = createPriceFormatters(locale);

  return rows
    .map((row) => {
      const label = getPlanLabel(row.planKey, t);
      const heading = label.sub ? `${label.title} <small>${label.sub}</small>` : label.title;
      const saveText = percent(row.saveFraction);
      const totalHtml = label.intervalLabel
        ? `${euros(row.totalCents)} <small>${label.intervalLabel}</small>`
        : euros(row.totalCents);
      const langSuffix = langQuery ? `&amp;lang=${encodeURIComponent(langQuery)}` : '';
      const href = `/checkout?offer=${encodeURIComponent(offerVersion)}&amp;plan=${encodeURIComponent(row.planKey)}${langSuffix}`;
      return `<tr data-offer-row="${row.planKey}"><th scope="row">${heading}</th><td data-cell="per-show">${euros(row.perShowCents)}</td><td data-cell="save" class="plan-save">${saveText}</td><td data-cell="total">${totalHtml}</td><td class="plan-action-col"><a class="plan-buy" data-checkout="${offerVersion}" data-plan="${row.planKey}" href="${href}">${label.action}</a></td></tr>`;
    })
    .join('');
}

export function renderFoundingTableRowsHtml(
  offer,
  foundingOffer,
  { locale = 'en', t = (k) => k } = {},
) {
  const rows = computeFoundingTableRows(offer, foundingOffer);
  const { euros } = createPriceFormatters(locale);

  return rows
    .map((row) => {
      const label = getFoundingRowLabel(row.planKey, t);
      const tds = FOUNDING_TIERS_ORDER.map(
        (col) =>
          `<td data-col="${col}">${renderFoundingCellHtml(row.cells[col], row.units, { euros, t })}</td>`,
      ).join('');
      return `<tr data-founding-row="${row.planKey}"><th scope="row">${label.title} <small>${label.sub}</small></th>${tds}</tr>`;
    })
    .join('');
}
