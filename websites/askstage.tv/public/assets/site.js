/* AskStage.tv site script. Ported from design direction 4b "Raised Hands".
   Every block is guarded so one file serves every page. */
(function () {
  // Translated pages set window.ASKSTAGE_T (built from i18n/<locale>/common.json); English falls back to the key.
  var T = window.ASKSTAGE_T || {};
  var t = function (s) { return T[s] || s; };
  var dialog = document.querySelector('.preview-dialog');

  // The "Host your AMA" buttons open the demo + pilot-host application dialog.
  // There is no form backend on this static site: submit opens a prefilled
  // mailto to hello@sneat.co (the only published contact in this repo).
  var SUPPORT_INBOX = 'hello@sneat.co';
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
    var apply = dialog.querySelector('[data-host-apply]');
    if (apply) {
      apply.addEventListener('submit', function (e) {
        e.preventDefault();
        if (typeof apply.reportValidity === 'function' && !apply.reportValidity()) return;
        var val = function (id) {
          var el = apply.querySelector('#' + id);
          return el ? String(el.value).trim() : '';
        };
        var name = val('host-apply-name');
        var email = val('host-apply-email');
        var channel = val('host-apply-channel');
        var audience = val('host-apply-audience');
        var show = val('host-apply-show');
        var lines = [
          'Name: ' + name,
          'Email: ' + email,
          'Channel: ' + channel,
          'Audience size: ' + audience
        ];
        if (show) lines.push('What they would run: ' + show);
        var href = 'mailto:' + SUPPORT_INBOX
          + '?subject=' + encodeURIComponent('Pilot host application')
          + '&body=' + encodeURIComponent(lines.join('\n'));
        window.location.href = href;
        var status = apply.querySelector('.form-status');
        if (status) {
          status.textContent = t('Your email app should open with the application ready to send. If it does not, email hello@sneat.co with the same details.');
        }
      });
    }
  }

  // Language menu: a disclosure (<details>: <summary> toggles a list of plain links), so it
  // works without JS. Here Escape and an outside click close it, and the choice is kept on
  // this origin as localStorage "sneat.lang" (en|es|de|ru|fr|pt-BR) for the app at /app/.
  document.querySelectorAll('.lang-menu').forEach(function (menu) {
    var summary = menu.querySelector('summary');
    menu.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && menu.open) { e.preventDefault(); menu.open = false; summary.focus(); }
    });
    document.addEventListener('click', function (e) { if (menu.open && !menu.contains(e.target)) menu.open = false; });
    menu.querySelectorAll('a[data-lang]').forEach(function (a) {
      a.addEventListener('click', function () {
        try { localStorage.setItem('sneat.lang', a.getAttribute('data-lang')); } catch (err) {}
      });
    });
  });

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
      button.setAttribute('aria-label', (voted ? t('Upvote: ') : t('Remove vote from: ')) + button.dataset.question);
      tick(button);
    });
  });

  // Sample "ask a question" box: video first, typed fallback. It appends to the
  // preview queue only. It never opens the camera, records, stores or sends.
  var form = document.querySelector('.askform');
  if (form) {
    var addRow = function (thumbHTML, text, status) {
      var list = document.querySelector('.phone-questions');
      var row = document.createElement('div'); row.className = 'question';
      var thumb = document.createElement('span'); thumb.innerHTML = thumbHTML; thumb = thumb.firstChild;
      var body = document.createElement('div'); body.className = 'q-body'; body.textContent = text;
      var label = document.createElement('small'); label.textContent = t('YOUR QUESTION · WAITS FOR THE HOST');
      var count = document.createElement('span'); count.className = 'vote'; count.textContent = '↑ 1';
      body.append(label); row.append(thumb, body, count); list.append(row);
      form.querySelector('.form-status').textContent = status;
    };
    var record = form.querySelector('[data-record]');
    if (record) {
      record.addEventListener('click', function () {
        addRow('<span class="q-thumb q-thumb--d" role="img" aria-label="' + t('Sample video question, 0:15') + '"><svg viewBox="0 0 48 64" aria-hidden="true" focusable="false"><circle cx="24" cy="17" r="5" fill="#f6d38a"/><circle cx="24" cy="28" r="9" fill="#f6d38a"/><path d="M6 64Q7 42 24 42Q41 42 42 64z" fill="#f6d38a"/></svg><span class="q-play"></span><span class="q-dur" aria-hidden="true">0:15</span></span>',
          t('Your video question'),
          t('Preview only: in the app, this opens your camera for a short video. Nothing was recorded here; a sample clip is in the preview queue. The host approves it before it shows.'));
      });
    }
    form.addEventListener('submit', function (e) {
      e.preventDefault();
      var field = form.querySelector('textarea');
      if (!field.value.trim()) { field.value = ''; field.reportValidity(); return; }
      addRow('<span class="q-thumb q-thumb--text" role="img" aria-label="' + t('Typed question') + '"><span class="q-aa" aria-hidden="true">Aa</span><span class="q-dur" aria-hidden="true">' + t('TEXT') + '</span></span>',
        field.value.trim(),
        t('Your question is in the preview queue. The host approves it before it shows.'));
      field.value = '';
    });
  }

  // Sample host strip: one caller at a time, the rest wait backstage.
  var host = document.querySelector('.host-control');
  if (host) {
    host.addEventListener('click', function () {
      var live = host.getAttribute('aria-pressed') === 'true';
      host.setAttribute('aria-pressed', String(!live));
      host.textContent = live ? t('Bring on air →') : t('End call □');
      var off = document.querySelector('.offair');
      if (off) off.textContent = live ? t('2 waiting') : t('1 on air · 1 waiting');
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
      toggle.textContent = on ? t('Show logo version') : t('Show emoji version');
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
