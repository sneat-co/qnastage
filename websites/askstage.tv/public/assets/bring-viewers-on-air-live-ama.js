// Section visuals for /guides/bring-viewers-on-air-live-ama/: each .oa-anim figure
// plays its motion once when it scrolls into view, then rests on its final frame.
// Under prefers-reduced-motion (or without IntersectionObserver) nothing moves and
// the final frame is what shows. A Replay button plays it again.
(() => {
  const figs = document.querySelectorAll('.oa-anim');
  if (!figs.length || !('IntersectionObserver' in window)) return;
  if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  document.documentElement.classList.add('oa-motion');
  const play = (fig) => {
    fig.classList.add('oa-reset');
    fig.classList.remove('oa-play');
    void fig.getBoundingClientRect(); // restart the CSS animations
    fig.classList.remove('oa-reset');
    fig.classList.add('oa-play');
  };
  const io = new IntersectionObserver((entries) => {
    for (const e of entries) if (e.isIntersecting) { play(e.target); io.unobserve(e.target); }
  }, { threshold: 0.25 });
  for (const fig of figs) {
    io.observe(fig);
    const btn = fig.querySelector('.oa-replay');
    if (btn) { btn.hidden = false; btn.addEventListener('click', () => play(fig)); }
  }
})();
