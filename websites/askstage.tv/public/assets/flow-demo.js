/* How it works: the flow demo. Steps through one question, from asking to on air,
   on the viewer's page and the host's queue. Illustration only: it sends nothing.
   Under prefers-reduced-motion it does not play by itself; the steps stay as text
   and each one can be opened by its button. */
(function () {
  // Translated pages set window.ASKSTAGE_T (built from i18n/<locale>/common.json); English falls back to the key.
  var T = window.ASKSTAGE_T || {};
  var t = function (s) { return T[s] || s; };
  var root = document.querySelector('.flow');
  if (!root) return;
  var buttons = [].slice.call(root.querySelectorAll('.flow-step'));
  var toggle = root.querySelector('.flow-toggle');
  var bar = root.querySelector('.flow-bar i');
  var calm = matchMedia('(prefers-reduced-motion: reduce)');
  var DUR = 4200, TOP = 64;
  var step = 1, playing = !calm.matches, visible = false, timer = 0, counter = 0;

  var setVotes = function (v) {
    root.querySelectorAll('[data-votes]').forEach(function (el) { el.textContent = v; });
  };

  var show = function (n) {
    step = n;
    root.setAttribute('data-step', String(n));
    buttons.forEach(function (b, i) {
      if (i + 1 === n) b.setAttribute('aria-current', 'step'); else b.removeAttribute('aria-current');
    });
    clearInterval(counter);
    if (n === 2 && !calm.matches) {
      var v = 1; setVotes(v);
      counter = setInterval(function () {
        v = Math.min(TOP, v + Math.max(1, Math.round((TOP - v) / 6)));
        setVotes(v);
        if (v >= TOP) clearInterval(counter);
      }, 140);
    } else {
      setVotes(n === 1 ? 1 : TOP);
    }
  };

  var schedule = function () {
    clearTimeout(timer);
    if (bar) { bar.classList.remove('is-run'); void bar.offsetWidth; }
    if (!playing || !visible || document.hidden) return;
    if (bar) bar.classList.add('is-run');
    timer = setTimeout(function () { show(step % buttons.length + 1); schedule(); }, DUR);
  };

  var setPlaying = function (p) {
    playing = p;
    root.classList.toggle('is-paused', !p);
    toggle.querySelector('[data-icon]').textContent = p ? '❚❚' : '▶';
    toggle.querySelector('[data-label]').textContent = p ? t('Pause') : t('Play');
    toggle.setAttribute('aria-label', p ? t('Pause the demo') : t('Play the demo'));
    schedule();
  };

  root.style.setProperty('--flow-dur', DUR + 'ms');
  buttons.forEach(function (b, i) {
    b.addEventListener('click', function () { show(i + 1); setPlaying(false); });
  });
  toggle.addEventListener('click', function () { setPlaying(!playing); });
  document.addEventListener('visibilitychange', schedule);
  if (calm.addEventListener) calm.addEventListener('change', function () { if (calm.matches) setPlaying(false); });

  if ('IntersectionObserver' in window) {
    new IntersectionObserver(function (entries) {
      entries.forEach(function (e) { visible = e.isIntersecting; schedule(); });
    }, { threshold: 0.25 }).observe(root.querySelector('.flow-stage') || root);
  } else {
    visible = true;
  }
  show(1);
  setPlaying(playing);
})();
