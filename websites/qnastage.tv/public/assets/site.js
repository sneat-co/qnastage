/* AskStage.TV site script. Ported from design direction 4b "Raised Hands".
   Every block is guarded so one file serves every page. */
(function () {
  // Translated pages set window.QNASTAGE_T (built from i18n/<locale>/common.json); English falls back to the key.
  var T = window.QNASTAGE_T || {};
  var t = function (s) { return T[s] || s; };

  // The "Host your AMA" links open the app's /start page. A discount the
  // visitor arrived with (?voucher= gift voucher, ?code= give-away code) rides
  // along, so /start can carry it on to Studio and checkout.
  var landing = new URLSearchParams(location.search);
  var carried = ['voucher', 'code'].filter(function (name) {
    return /^[A-Za-z0-9]{1,32}$/.test(landing.get(name) || '');
  });
  if (carried.length) {
    document.querySelectorAll('a[data-host]').forEach(function (link) {
      var url = new URL(link.href, location.href);
      carried.forEach(function (name) { url.searchParams.set(name, landing.get(name)); });
      link.href = url.pathname + url.search;
    });
  }

  // Start with a working YouTube link. Only load the player after activation.
  var intro = document.querySelector('[data-intro-video]');
  if (intro) {
    intro.addEventListener('click', function (e) {
      var art = intro.closest('.hero-art');
      if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey ||
          art.hasAttribute('data-intro-active')) return;
      var id = new URL(intro.href).searchParams.get('v');
      if (!/^[A-Za-z0-9_-]{11}$/.test(id)) return;

      e.preventDefault();
      var player = document.createElement('iframe');
      player.className = 'hero-intro-player';
      player.title = intro.title;
      player.referrerPolicy = 'strict-origin-when-cross-origin';
      player.allow = 'autoplay; encrypted-media; picture-in-picture; fullscreen';
      player.allowFullscreen = true;
      player.src = 'https://www.youtube-nocookie.com/embed/' + id + '?autoplay=1';
      var screen = document.createElement('div');
      screen.className = 'hero-intro-screen';
      screen.append(player);
      art.prepend(screen);
      art.setAttribute('data-intro-active', '');
      player.focus({ preventScroll: true });
    });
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

  // The homepage demo follows the reader once. Direct interaction makes the
  // entire queue available immediately and lets the visitor take over.
  var experience = document.getElementById('experience-title');
  var phoneColumn = document.querySelector('.studio-phone') || (experience && experience.closest('section').querySelector('.phone-column'));
  if (phoneColumn) {
    if (!calm.matches && typeof Element.prototype.animate === 'function') {
      startPhoneDemo(phoneColumn);
    } else {
      phoneColumn.querySelector('.phone').classList.add('is-in');
      var firstQuestion = phoneColumn.querySelector('.phone-questions .question');
      if (firstQuestion) firstQuestion.classList.add('is-leading');
    }
    return;
  }

  function startPhoneDemo(column) {
    var phone = column.querySelector('.phone');
    var list = phone.querySelector('.phone-questions');
    var rows = Array.from(list.querySelectorAll('.question'));
    var votes = rows.map(function (row) { return row.querySelector('.vote'); });
    var labels = rows.map(function (row) { return row.querySelector('.q-body small'); });
    var leading = labels[0].textContent;
    var queued = labels[1].textContent;
    var revealDuration = 730, promotionDuration = 700;
    var revealHold = 800, voteHold = 420, promotionHold = 880;
    var steps = [
      { at: .08, shown: 2, totals: [129, 86, 42], hold: revealHold },
      { at: .24, shown: 2, totals: [132, 107, 42], hold: voteHold },
      { at: .40, shown: 2, totals: [134, 140, 42], promote: 1, hold: promotionHold },
      { at: .58, shown: 3, totals: [135, 144, 117], hold: revealHold },
      { at: .73, shown: 3, totals: [137, 147, 132], hold: voteHold },
      { at: .90, shown: 3, totals: [138, 153, 145], promote: 2 },
    ];
    var frame = 0, hold = 0, stepIndex = -1, furthestStep = -1;
    var heightMotion, pointerInput = false, pointerRelease = 0, ended = false;
    var ease = 'cubic-bezier(.2,.7,.2,1)';
    var running = new Set();

    phone.classList.add('is-in', 'phone-scroll');
    column.classList.add('phone-scroll-column');
    rows[0].classList.add('is-leading');
    rows.slice(1).forEach(function (row) { row.hidden = true; });

    function animate(element, keyframes, options) {
      var motion = element.animate(keyframes, options);
      running.add(motion);
      motion.onfinish = motion.oncancel = function () { running.delete(motion); };
      return motion;
    }

    function stopWatching() {
      ended = true;
      cancelAnimationFrame(frame);
      clearTimeout(hold);
      cancelAnimationFrame(pointerRelease);
      window.removeEventListener('scroll', schedule);
      window.removeEventListener('resize', schedule);
      window.removeEventListener('keydown', clearPointerInput, true);
      window.removeEventListener('pointerup', onPointerUp, true);
      window.removeEventListener('pointercancel', clearPointerInput, true);
      phone.removeEventListener('pointerdown', onPointerDown);
      phone.removeEventListener('focusin', onFocus);
      phone.removeEventListener('click', onControlClick);
    }

    function takeOver() {
      stopWatching();
      running.forEach(function (motion) { motion.cancel(); });
      rows.forEach(function (row) { row.hidden = false; });
    }

    function onPointerDown() {
      cancelAnimationFrame(pointerRelease);
      pointerInput = true;
    }

    function onPointerUp() {
      if (pointerInput) pointerRelease = requestAnimationFrame(clearPointerInput);
    }

    function clearPointerInput() {
      cancelAnimationFrame(pointerRelease);
      pointerInput = false;
    }

    function onFocus() {
      // A pointer can focus a field before the click completes. Keep its
      // position stable until the visitor activates the control.
      if (!pointerInput) takeOver();
    }

    function onControlClick(event) {
      clearPointerInput();
      if (event.target.closest('button, textarea')) takeOver();
    }

    function showStep(step) {
      var fromHeight = parseFloat(getComputedStyle(phone).height);
      var before = new Map(rows.filter(function (row) { return !row.hidden; })
        .map(function (row) { return [row, row.getBoundingClientRect().top]; }));
      if (heightMotion) heightMotion.cancel();

      rows.forEach(function (row, i) {
        row.hidden = i >= step.shown;
        if (row.hidden) return;
        var count = votes[i].querySelector('[data-count]');
        var total = step.totals[i] + (votes[i].getAttribute('aria-pressed') === 'true' ? 1 : 0);
        if (Number(count.textContent) !== total) {
          count.textContent = total;
          tick(votes[i]);
        }
      });

      var promoted = rows[step.promote];
      if (promoted) {
        list.insertBefore(promoted, list.children[step.promote - 1]);
        rows.forEach(function (row, i) {
          var isLeading = row === list.firstElementChild;
          row.classList.toggle('is-leading', isLeading);
          labels[i].textContent = isLeading ? leading : queued;
        });
      }

      var toHeight = phone.offsetHeight;
      if (Math.abs(toHeight - fromHeight) > 1) {
        heightMotion = animate(phone, { height: [fromHeight + 'px', toHeight + 'px'] },
          { duration: revealDuration, easing: ease });
      }

      rows.forEach(function (row) {
        if (row.hidden) return;
        if (!before.has(row)) {
          animate(row, [
            { opacity: 0, transform: 'translateY(34px) scale(.96)' },
            { opacity: 1, transform: 'translateY(-2px)', offset: .76 },
            { opacity: 1, transform: 'none' },
          ], { duration: revealDuration, easing: ease });
        } else if (promoted) {
          var offset = before.get(row) - row.getBoundingClientRect().top;
          if (Math.abs(offset) > 1) {
            var slide = animate(row, { transform: ['translateY(' + offset + 'px)', 'none'] },
              { duration: promotionDuration, easing: ease });
            if (row === promoted) {
              row.classList.add('is-promoting');
              var lower = function () { row.classList.remove('is-promoting'); };
              slide.addEventListener('finish', lower, { once: true });
              slide.addEventListener('cancel', lower, { once: true });
            }
          }
        }
      });
    }

    function update() {
      frame = 0;
      if (stepIndex === -1 && window.scrollY === 0) return;
      var viewport = window.innerHeight;
      var top = column.getBoundingClientRect().top;
      var progress = (.72 * viewport - top) / (.64 * viewport);
      while (furthestStep + 1 < steps.length && progress >= steps[furthestStep + 1].at) {
        furthestStep++;
      }
      if (hold || stepIndex >= furthestStep) return;

      // Keep the two rank changes distinct even when a quick flick crosses
      // more than one threshold in a frame.
      var step = steps[++stepIndex];
      showStep(step);
      if (!step.hold) {
        stopWatching();
      } else {
        hold = window.setTimeout(function () {
          hold = 0;
          if (stepIndex < furthestStep) schedule();
        }, step.hold);
      }
    }

    function schedule() {
      if (!ended && !frame) frame = requestAnimationFrame(update);
    }

    window.addEventListener('scroll', schedule, { passive: true });
    window.addEventListener('resize', schedule);
    window.addEventListener('keydown', clearPointerInput, true);
    window.addEventListener('pointerup', onPointerUp, true);
    window.addEventListener('pointercancel', clearPointerInput, true);
    phone.addEventListener('pointerdown', onPointerDown, { passive: true });
    phone.addEventListener('focusin', onFocus);
    phone.addEventListener('click', onControlClick);
    calm.addEventListener('change', function (event) {
      if (event.matches) takeOver();
    });
    schedule();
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

// Shared appearance preference. Leaving System selected follows device changes.
(() => {
  const menu = document.querySelector('.site-theme');
  if (!menu) return;
  const summary = menu.querySelector('summary');
  const buttons = [...menu.querySelectorAll('[data-site-theme]')];
  const icons = {system: '◐', light: '☼', dark: '☾'};
  const preference = 'qnastage-site-theme';
  function apply(theme) {
    document.documentElement.dataset.siteTheme = theme;
    summary.textContent = icons[theme];
    for (const button of buttons) {
      button.setAttribute('aria-pressed', String(button.dataset.siteTheme === theme));
    }
  }
  let saved;
  try { saved = localStorage.getItem(preference); } catch {}
  apply(Object.hasOwn(icons, saved) ? saved : 'light');
  for (const button of buttons) {
    button.addEventListener('click', () => {
      const theme = button.dataset.siteTheme;
      apply(theme);
      try { localStorage.setItem(preference, theme); } catch {}
      menu.open = false;
      summary.focus({preventScroll: true});
    });
  }
  menu.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape') return;
    menu.open = false;
    summary.focus({preventScroll: true});
  });
  document.addEventListener('click', (event) => {
    if (menu.open && !menu.contains(event.target)) menu.open = false;
  });
})();

// Header sign-in link / signed-in user menu. Keeps a plain working "Sign in"
// link when signed out (or without JS), and upgrades to a user menu when this
// origin already holds a signed-in Firebase Auth session (read-only; never
// creates an empty IndexedDB database).
(() => {
  const root = document.querySelector('[data-site-account]');
  if (!root) return;
  const signIn = root.querySelector('.site-sign-in');
  const menu = root.querySelector('.site-user-menu');
  const summary = menu && menu.querySelector('summary');
  const avatarEl = menu && menu.querySelector('.site-user-avatar');
  const nameEl = menu && menu.querySelector('.site-user-name');
  const identityEl = menu && menu.querySelector('.site-user-identity');
  if (!signIn || !menu || !summary || !avatarEl || !nameEl || !identityEl) return;

  const T = window.QNASTAGE_T || {};
  const t = (s) => T[s] || s;

  function pickUser(value) {
    if (!value || typeof value !== 'object') return null;
    if (typeof value.uid !== 'string' || !value.uid || value.isAnonymous === true) return null;
    const displayName = typeof value.displayName === 'string' ? value.displayName.trim() : '';
    const email = typeof value.email === 'string' ? value.email.trim() : '';
    return { uid: value.uid, displayName, email };
  }

  function readLocalStorageUser() {
    try {
      for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i);
        if (!key || !key.startsWith('firebase:authUser:')) continue;
        const raw = localStorage.getItem(key);
        if (!raw) continue;
        try {
          const user = pickUser(JSON.parse(raw));
          if (user) return user;
        } catch {}
      }
    } catch {}
    return null;
  }

  function readIndexedDbUser() {
    return new Promise((resolve) => {
      if (typeof indexedDB === 'undefined') { resolve(null); return; }
      const openExisting = () => {
        let req;
        try { req = indexedDB.open('firebaseLocalStorageDb'); } catch { resolve(null); return; }
        let aborted = false;
        req.onupgradeneeded = () => {
          aborted = true;
          try { req.transaction.abort(); } catch {}
        };
        req.onerror = () => resolve(null);
        req.onsuccess = () => {
          const db = req.result;
          if (aborted || !db.objectStoreNames.contains('firebaseLocalStorage')) {
            try { db.close(); } catch {}
            resolve(null);
            return;
          }
          try {
            const tx = db.transaction('firebaseLocalStorage', 'readonly');
            const getAll = tx.objectStore('firebaseLocalStorage').getAll();
            getAll.onerror = () => { try { db.close(); } catch {} resolve(null); };
            getAll.onsuccess = () => {
              try { db.close(); } catch {}
              const rows = Array.isArray(getAll.result) ? getAll.result : [];
              for (const row of rows) {
                if (!row || typeof row.fbase_key !== 'string' || !row.fbase_key.startsWith('firebase:authUser:')) continue;
                const user = pickUser(row.value);
                if (user) { resolve(user); return; }
              }
              resolve(null);
            };
          } catch {
            try { db.close(); } catch {}
            resolve(null);
          }
        };
      };
      if (typeof indexedDB.databases === 'function') {
        indexedDB.databases().then((list) => {
          if (Array.isArray(list) && list.some((info) => info && info.name === 'firebaseLocalStorageDb')) {
            openExisting();
          } else {
            resolve(null);
          }
        }).catch(() => resolve(null));
      } else {
        openExisting();
      }
    });
  }

  function labelFor(user) {
    if (user.displayName) return user.displayName.split(/\s+/)[0];
    if (user.email) return user.email.split('@')[0];
    return t('Account');
  }

  function initialFor(user) {
    const source = user.displayName || user.email || '';
    const first = Array.from(source.trim())[0];
    return first ? first.toUpperCase() : '●';
  }

  function showSignedIn(user) {
    const shortLabel = labelFor(user);
    avatarEl.textContent = initialFor(user);
    nameEl.textContent = shortLabel;
    summary.setAttribute('aria-label', t('Account menu') + ': ' + (user.displayName || user.email || shortLabel));
    identityEl.textContent = '';
    if (user.displayName || user.email) {
      if (user.displayName) {
        const strong = document.createElement('strong');
        strong.textContent = user.displayName;
        identityEl.append(strong);
      }
      if (user.email && user.email !== user.displayName) {
        const small = document.createElement('small');
        small.textContent = user.email;
        identityEl.append(small);
      }
      identityEl.hidden = false;
    } else {
      identityEl.hidden = true;
    }
    signIn.hidden = true;
    menu.hidden = false;
  }

  function showSignedOut() {
    menu.open = false;
    menu.hidden = true;
    signIn.hidden = false;
  }

  let refreshSeq = 0;
  function refresh() {
    const seq = ++refreshSeq;
    const localUser = readLocalStorageUser();
    if (localUser) {
      showSignedIn(localUser);
      return;
    }
    readIndexedDbUser().then((user) => {
      if (seq !== refreshSeq) return;
      if (user) showSignedIn(user);
      else showSignedOut();
    });
  }

  menu.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || !menu.open) return;
    event.preventDefault();
    menu.open = false;
    summary.focus({ preventScroll: true });
  });
  document.addEventListener('click', (event) => {
    if (menu.open && !menu.contains(event.target)) menu.open = false;
  });
  window.addEventListener('pageshow', (event) => {
    if (event.persisted) refresh();
  });

  refresh();
})();
