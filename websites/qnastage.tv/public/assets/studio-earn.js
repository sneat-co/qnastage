(() => {
  const root = document.querySelector('#main.studio-showcase');
  const el = (id) => root.querySelector('#qna-' + id);
  const all = (selector) => [...root.querySelectorAll(selector)];
  const format = new Intl.NumberFormat(document.documentElement.lang, {style: 'currency', currency: 'EUR', trailingZeroDisplay: 'stripIfInteger'});
  const euros = (cents) => format.format(cents / 100);

  const tabs = all('[data-earn-tab]');
  tabs.forEach((button) => button.addEventListener('click', () => {
    const active = button.dataset.earnTab;
    tabs.forEach((tab) => {
      const selected = tab === button;
      tab.setAttribute('aria-selected', String(selected));
      tab.tabIndex = selected ? 0 : -1;
    });
    all('[data-earn-panel]').forEach((panel) => { panel.hidden = panel.dataset.earnPanel !== active; });
    button.focus({ preventScroll: true });
  }));

  function earningsCalculator(inputIds, outputIds, calculate) {
    const inputs = inputIds.map(el);
    const update = () => {
      const values = inputs.map((input) => input.valueAsNumber);
      const valid = inputs.every((input, index) => input.validity.valid && Number.isFinite(values[index]));
      const amounts = valid ? calculate(...values) : [];
      outputIds.forEach((id, index) => {
        const cents = amounts[index];
        el(id).textContent = Number.isSafeInteger(cents) ? (cents < 0 ? '−' : '') + euros(Math.abs(cents)) : '—';
      });
    };
    inputs.forEach((input) => input.addEventListener('input', update));
    update();
  }

  function audienceEstimate(gross, vat) {
    const beforeVat = Math.round(gross / (1 + vat / 100));
    const commission = Math.round(beforeVat * .2);
    return [gross, beforeVat - gross, -commission, beforeVat - commission];
  }
  earningsCalculator(['ticket-count', 'ticket-price', 'ticket-vat'], ['ticket-gross', 'ticket-tax', 'ticket-fee', 'ticket-net'],
    (count, price, vat) => audienceEstimate(count * Math.round(price * 100), vat));
  earningsCalculator(['boost-questions', 'boost-credits', 'boost-vat'], ['boost-gross', 'boost-tax', 'boost-fee', 'boost-net'],
    (count, averageCredits, vat) => audienceEstimate(Math.round(count * averageCredits * 10), vat));
  earningsCalculator(['referral-count', 'referral-hosting', 'referral-audience'], ['referral-hosting-share', 'referral-audience-share', 'referral-net'], (count, hosting, audience) => {
    const hostingShare = Math.round(count * Math.round(hosting * 100) * .25);
    const audienceShare = Math.round(count * Math.round(audience * 100) * .10);
    return [hostingShare, audienceShare, hostingShare + audienceShare];
  });
  const tabList = el('earn-tabs');
  tabList.addEventListener('keydown', (event) => {
    const index = tabs.indexOf(event.target);
    if (index < 0) return;
    const target = {
      ArrowUp: (index + tabs.length - 1) % tabs.length,
      ArrowDown: (index + 1) % tabs.length,
      Home: 0,
      End: tabs.length - 1,
    }[event.key];
    if (target === undefined) return;
    event.preventDefault();
    tabs[target].click();
  });
})();
