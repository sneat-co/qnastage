/* AskStage.tv site script. Ported from design direction 4b "Raised Hands".
   Every block is guarded so one file serves every page. */
(function () {
  var dialog = document.querySelector('.preview-dialog');

  // "Host your first show" opens a waitlist-style placeholder dialog.
  // TODO(waitlist): no waitlist exists yet. Wire this to a real sign-up flow
  // once one is approved; until then it collects nothing and links nowhere.
  if (dialog) {
    document.querySelectorAll('[data-host]').forEach(function (button) {
      button.addEventListener('click', function () { dialog.showModal(); });
    });
    dialog.querySelectorAll('[data-close]').forEach(function (button) {
      button.addEventListener('click', function () { dialog.close(); });
    });
    dialog.addEventListener('click', function (e) {
      if (e.target !== e.currentTarget) return;
      var r = e.currentTarget.getBoundingClientRect();
      if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) e.currentTarget.close();
    });
  }

  var calm = matchMedia('(prefers-reduced-motion: reduce)');
  var tick = function (btn) {
    var c = btn.querySelector('[data-count]');
    if (!c || calm.matches) return;
    c.classList.remove('tick'); btn.classList.remove('tick');
    void c.offsetWidth;
    c.classList.add('tick'); btn.classList.add('tick');
  };

  // Sample phone: one vote per question, toggled.
  document.querySelectorAll('.phone .vote').forEach(function (button) {
    button.addEventListener('click', function () {
      var voted = button.getAttribute('aria-pressed') === 'true';
      var count = button.querySelector('[data-count]');
      count.textContent = Number(count.textContent) + (voted ? -1 : 1);
      button.setAttribute('aria-pressed', String(!voted));
      button.setAttribute('aria-label', (voted ? 'Upvote: ' : 'Remove vote from: ') + button.dataset.question);
      tick(button);
    });
  });

  // Sample "ask a question" box: appends to the preview queue only.
  var form = document.querySelector('.askform');
  if (form) {
    form.addEventListener('submit', function (e) {
      e.preventDefault();
      var field = form.querySelector('textarea');
      if (!field.value.trim()) { field.value = ''; field.reportValidity(); return; }
      var list = document.querySelector('.phone-questions');
      var row = document.createElement('div'); row.className = 'question';
      var count = document.createElement('span'); count.className = 'vote'; count.textContent = '↑ 1';
      var body = document.createElement('div'); body.textContent = field.value.trim();
      var label = document.createElement('small'); label.textContent = 'YOUR QUESTION · WAITS FOR THE HOST';
      body.append(label); row.append(count, body); list.append(row);
      field.value = '';
      form.querySelector('.form-status').textContent = 'Your question is in the preview queue. The host approves it before it shows.';
    });
  }

  // Sample host strip: one caller at a time, the rest wait backstage.
  var host = document.querySelector('.host-control');
  if (host) {
    host.addEventListener('click', function () {
      var live = host.getAttribute('aria-pressed') === 'true';
      host.setAttribute('aria-pressed', String(!live));
      host.textContent = live ? 'Bring on air →' : 'End call □';
      var off = document.querySelector('.offair');
      if (off) off.textContent = live ? '2 waiting' : '1 on air · 1 waiting';
    });
  }

  // On-stream mark: emoji by default, logo version on request.
  var toggle = document.querySelector('.logo-toggle');
  var chip = document.querySelector('.stream-mark');
  if (toggle && chip) {
    toggle.addEventListener('click', function () {
      var on = chip.hasAttribute('data-logo');
      if (on) chip.removeAttribute('data-logo'); else chip.setAttribute('data-logo', '');
      toggle.setAttribute('aria-pressed', String(!on));
      toggle.textContent = on ? 'Show logo version' : 'Show emoji version';
    });
  }

  // Motion: questions rise in when the phone is seen; occasional upvote ticks.
  // Skipped under reduced motion.
  var phone = document.querySelector('.phone');
  if (!phone) return;
  document.querySelectorAll('.phone .question').forEach(function (q, i) { q.style.setProperty('--i', i); });
  if (!('IntersectionObserver' in window) || calm.matches) { phone.classList.add('is-in'); return; }
  var visible = false, extra = 0, timer;
  new IntersectionObserver(function (entries) {
    entries.forEach(function (e) {
      visible = e.isIntersecting;
      if (visible) phone.classList.add('is-in');
      if (visible && !timer) {
        timer = setInterval(function () {
          if (!visible || calm.matches || extra >= 12 || document.hidden) return;
          var bs = [].slice.call(document.querySelectorAll('.phone .vote[aria-pressed=false]'), 0, 3);
          if (!bs.length) return;
          var b = bs[Math.random() < 0.55 ? 0 : Math.floor(Math.random() * bs.length)];
          var c = b.querySelector('[data-count]');
          if (!c) return;
          c.textContent = Number(c.textContent) + 1;
          extra++;
          tick(b);
        }, 3200);
      }
    });
  }, { threshold: 0.15 }).observe(phone);
})();
