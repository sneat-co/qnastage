// Guide "7 tips for a successful live AMA": play each figure's animation once
// when it scrolls into view, with a Replay button; wire the checklist's Print
// button. Under prefers-reduced-motion nothing is armed, so the CSS shows
// every figure's final frame. Illustration only: sends nothing.
(() => {
  const T = window.ASKSTAGE_T || {}; // translated pages only; English falls back to the key
  const t = (s) => T[s] || s;
  const printBtn = document.querySelector('.lat-print');
  if (printBtn) {
    printBtn.hidden = false;
    const root = document.documentElement;
    printBtn.addEventListener('click', () => { root.classList.add('lat-print-only'); window.print(); });
    window.addEventListener('afterprint', () => root.classList.remove('lat-print-only'));
  }

  const figs = document.querySelectorAll('[data-lat-anim]');
  if (!figs.length || !('IntersectionObserver' in window)) return;
  if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;

  const play = (f) => { f.classList.remove('lat-play'); void f.getBoundingClientRect().width; f.classList.add('lat-play'); };
  const io = new IntersectionObserver((entries) => {
    for (const e of entries) {
      if (!e.isIntersecting) continue;
      io.unobserve(e.target);
      play(e.target);
      const b = e.target.querySelector('.lat-replay');
      if (b) b.hidden = false;
    }
  }, { threshold: 0.4 });

  for (const f of figs) {
    f.classList.add('lat-armed');
    const panel = f.querySelector('.gf-panel');
    if (panel) {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'lat-replay';
      b.textContent = t('Replay');
      b.hidden = true;
      b.setAttribute('aria-label', t('Replay this animation'));
      b.addEventListener('click', () => play(f));
      panel.append(b);
    }
    io.observe(f);
  }
})();
