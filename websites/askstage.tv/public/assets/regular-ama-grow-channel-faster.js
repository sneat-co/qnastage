// Section figures on /guides/regular-ama-grow-channel-faster/: play each animated figure
// once when it scrolls into view, then rest on its final frame; a Replay button replays it.
// Under prefers-reduced-motion (or without IntersectionObserver) nothing is armed, so every
// figure simply shows its final, static frame. Illustration only; sends nothing.
(() => {
  const T = window.ASKSTAGE_T || {}; // translated pages only; English falls back to the key
  const t = (s) => T[s] || s;
  const figs = document.querySelectorAll('.gg-anim');
  const reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  if (!figs.length || reduce || !('IntersectionObserver' in window)) return;
  const play = (f) => {
    f.classList.remove('gg-play');
    void f.getBoundingClientRect(); // restart the CSS animations
    f.classList.add('gg-play');
  };
  const io = new IntersectionObserver((entries) => entries.forEach((e) => {
    if (!e.isIntersecting) return;
    io.unobserve(e.target);
    play(e.target);
  }), { threshold: 0.4 });
  figs.forEach((f) => {
    f.classList.add('gg-armed');
    const b = f.querySelector('.gg-replay');
    if (b) {
      b.hidden = false;
      b.setAttribute('aria-label', t('Replay this animation'));
      b.addEventListener('click', () => { io.unobserve(f); play(f); });
    }
    io.observe(f);
  });
})();
