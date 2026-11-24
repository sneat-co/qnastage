const ROUTES = {
  '/': {
    title: 'QnAStage — Video-First Live Q&A & Call-In Shows',
    render: () => `
      <section class="hero view-enter">
        <p class="eyebrow"><span class="dot"></span> One stage for every live Q&amp;A</p>
        <h1>Host live <em>video Q&amp;A</em> on QnAStage.tv — text Q&amp;A coming on QnAStage.app.</h1>
        <p class="lead">
          QnAStage gives YouTube creators, Reddit hosts, and communities a dedicated stage for audience Q&amp;A.
          Bring viewers on camera live with <strong>QnAStage.tv</strong> today, or keep an eye out for async text Q&amp;A on <strong>QnAStage.app</strong>.
        </p>
        <div class="hero-actions">
          <a class="btn btn-primary" href="https://qnastage.tv/" rel="noopener">
            <span>Launch a video Q&amp;A on QnAStage.tv</span>
            <span aria-hidden="true">&rarr;</span>
          </a>
          <a class="btn btn-secondary" href="/text" data-route="/text">
            <span>Explore QnAStage.app (Coming soon)</span>
          </a>
        </div>
      </section>

      <section class="stage-grid view-enter" aria-label="QnAStage products">
        <article class="stage-card primary">
          <div>
            <div class="badge-row">
              <span class="domain-tag">qnastage.tv</span>
              <span class="status-badge live"><span class="dot" style="background:#fff;box-shadow:none"></span> Live now</span>
            </div>
            <h2>Video Q&amp;A Sessions</h2>
            <p>
              Turn your YouTube, Twitch, or community Q&amp;A into a live call-in show. Viewers submit questions, raise a hand,
              and join you on air right from the browser.
            </p>
            <ul class="feature-list">
              <li>Audience question queue with live moderation before anyone goes on air</li>
              <li>Browser-based video call-ins — zero app downloads for callers</li>
              <li>Broadcast-ready layout built for OBS, YouTube Live, and creator streams</li>
            </ul>
          </div>
          <div class="card-actions">
            <a class="btn btn-gold" href="https://qnastage.tv/" rel="noopener">
              <span>Go to QnAStage.tv</span>
              <span aria-hidden="true">&rarr;</span>
            </a>
            <a class="btn btn-secondary" href="/video" data-route="/video">How video Q&amp;A works</a>
          </div>
        </article>

        <article class="stage-card">
          <div>
            <div class="badge-row">
              <span class="domain-tag">qnastage.app</span>
              <span class="status-badge soon">Coming soon</span>
            </div>
            <h2>Text Questions &amp; Async Q&amp;A</h2>
            <p>
              Structured written Q&amp;A for creators, founders, and teams who want clean question boards,
              community upvoting, and permanent searchable answers.
            </p>
            <ul class="feature-list">
              <li>Collect and upvote text questions before, during, or after a session</li>
              <li>Clean, distraction-free Q&amp;A threads without noisy chat scroll</li>
              <li>Shareable Q&amp;A pages that pair naturally with your QnAStage.tv video shows</li>
            </ul>
          </div>
          <div class="card-actions">
            <a class="btn btn-secondary" href="/text" data-route="/text">
              <span>See what&rsquo;s planned</span>
              <span aria-hidden="true">&rarr;</span>
            </a>
            <a class="btn btn-primary" href="https://qnastage.tv/" rel="noopener">Start with video on .tv</a>
          </div>
        </article>
      </section>

      <section class="strip view-enter" aria-label="Why QnAStage">
        <div>
          <h3>Built for creators first</h3>
          <p>Designed around YouTube live streams, creator Q&amp;As, and community Q&amp;As where speed and moderation matter.</p>
        </div>
        <div>
          <h3>Two focused domains</h3>
          <p><strong>QnAStage.tv</strong> is purpose-built for live video shows; <strong>QnAStage.app</strong> focuses on text questions.</p>
        </div>
        <div>
          <h3>Zero viewer friction</h3>
          <p>Share one link in your stream description or subreddit post. Viewers ask or call in straight from any browser.</p>
        </div>
      </section>
    `,
  },

  '/video': {
    title: 'Video Q&amp;A Sessions — QnAStage.tv',
    render: () => `
      <section class="hero view-enter">
        <p class="eyebrow"><span class="dot"></span> QnAStage.tv &middot; Live now</p>
        <h1>Video-first <em>Q&amp;A sessions</em> for live creators.</h1>
        <p class="lead">
          Chat moves too fast for real conversations. <strong>QnAStage.tv</strong> organizes audience questions and lets you bring
          vetted viewers live on video or audio in one click.
        </p>
        <div class="hero-actions">
          <a class="btn btn-primary" href="https://qnastage.tv/" rel="noopener">
            <span>Open QnAStage.tv</span>
            <span aria-hidden="true">&rarr;</span>
          </a>
          <a class="btn btn-secondary" href="https://qnastage.tv/how-it-works/" rel="noopener">
            <span>Read the full guide</span>
          </a>
        </div>
      </section>

      <section class="detail-grid view-enter" aria-label="How QnAStage.tv works">
        <article class="detail-card">
          <span class="step-num">Step 01</span>
          <h3>Share your stage link</h3>
          <p>Drop your QnAStage.tv show link in YouTube Live chat, a community thread, or Discord so viewers can submit questions.</p>
        </article>
        <article class="detail-card">
          <span class="step-num">Step 02</span>
          <h3>Pick the best questions</h3>
          <p>Review incoming questions and optional call-in requests privately before inviting anyone onto the broadcast stage.</p>
        </article>
        <article class="detail-card">
          <span class="step-num">Step 03</span>
          <h3>Go live on camera</h3>
          <p>Bring callers on air in the browser with clear broadcast consent and instant host controls to mute, remove, or move on.</p>
        </article>
      </section>
    `,
  },

  '/text': {
    title: 'Text Questions — QnAStage.app (Coming Soon)',
    render: () => `
      <section class="hero view-enter">
        <p class="eyebrow">QnAStage.app &middot; Coming soon</p>
        <h1>Structured <em>text Q&amp;A</em> for every Q&amp;A.</h1>
        <p class="lead">
          <strong>QnAStage.app</strong> is our upcoming companion space for text-first Q&amp;A sessions — built for
          asynchronous Q&amp;A, community voting, and clean readable archives.
        </p>
        <div class="hero-actions">
          <a class="btn btn-primary" href="https://qnastage.tv/" rel="noopener">
            <span>Try live video Q&amp;A on QnAStage.tv now</span>
            <span aria-hidden="true">&rarr;</span>
          </a>
          <a class="btn btn-secondary" href="/" data-route="/">Back to overview</a>
        </div>
      </section>

      <section class="detail-grid view-enter" aria-label="QnAStage.app roadmap">
        <article class="detail-card">
          <span class="step-num">Planned</span>
          <h3>Curated question boards</h3>
          <p>Collect written questions ahead of time so your community can upvote the topics they care about most.</p>
        </article>
        <article class="detail-card">
          <span class="step-num">Planned</span>
          <h3>Moderated text answers</h3>
          <p>Answer at your own pace with verified host replies, topic tags, and spam protection out of the box.</p>
        </article>
        <article class="detail-card">
          <span class="step-num">Planned</span>
          <h3>Seamless .tv handoff</h3>
          <p>Promote top text questions straight into a live QnAStage.tv video session whenever you want to answer on camera.</p>
        </article>
      </section>
    `,
  },

  '/about': {
    title: 'About QnAStage',
    render: () => `
      <section class="hero view-enter">
        <p class="eyebrow">About QnAStage</p>
        <h1>Built for real conversations with your audience.</h1>
        <p class="lead">
          QnAStage is built by <strong>Petamatic Limited</strong> (trading as Sneat, registered in Ireland).
          Our goal is simple: make Q&amp;A sessions effortless for creators and genuinely engaging for viewers.
        </p>
        <div class="hero-actions">
          <a class="btn btn-primary" href="https://qnastage.tv/" rel="noopener">Visit QnAStage.tv</a>
          <a class="btn btn-secondary" href="https://qnastage.tv/about/tech-stack/" rel="noopener">Tech stack on QnAStage.tv</a>
        </div>
      </section>

      <section class="strip view-enter">
        <div>
          <h3>QnAStage.tv</h3>
          <p>Primary platform for live video Q&amp;A sessions and audience call-in shows. Live today.</p>
        </div>
        <div>
          <h3>QnAStage.app</h3>
          <p>Dedicated space for text questions and async Q&amp;A boards. Launching soon.</p>
        </div>
        <div>
          <h3>Contact &amp; Legal</h3>
          <p>Reach us at <a href="mailto:support@qnastage.tv" style="text-decoration:underline">support@qnastage.tv</a> or review our <a href="https://qnastage.tv/terms/" rel="noopener" style="text-decoration:underline">Terms</a> and <a href="https://qnastage.tv/privacy/" rel="noopener" style="text-decoration:underline">Privacy Notice</a>.</p>
        </div>
      </section>
    `,
  },
};

function normalizePath(pathname) {
  if (!pathname || pathname === '/') return '/';
  const trimmed = pathname.replace(/\/+$/, '');
  return ROUTES[trimmed] ? trimmed : '/';
}

function updateActiveNav(path) {
  document.querySelectorAll('.main-nav a[data-route]').forEach((link) => {
    if (link.getAttribute('data-route') === path) {
      link.setAttribute('aria-current', 'page');
    } else {
      link.removeAttribute('aria-current');
    }
  });
}

export function renderRoute(pathname, { push = false } = {}) {
  const path = normalizePath(pathname);
  const route = ROUTES[path];
  const main = document.getElementById('main-content');
  if (!main) return;

  if (push && window.location.pathname !== path) {
    window.history.pushState({ path }, '', path);
  }

  document.title = route.title;
  main.innerHTML = route.render();
  updateActiveNav(path);
  window.scrollTo({ top: 0, behavior: 'instant' });
}

if (typeof window !== 'undefined' && typeof document !== 'undefined') {
  document.addEventListener('click', (event) => {
    const link = event.target.closest('a[data-route]');
    if (!link) return;
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    renderRoute(link.getAttribute('data-route'), { push: true });
  });

  window.addEventListener('popstate', () => {
    renderRoute(window.location.pathname, { push: false });
  });

  renderRoute(window.location.pathname, { push: false });
}
