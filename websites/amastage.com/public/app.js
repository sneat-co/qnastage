const ROUTES = {
  '/': {
    title: 'AMAStage — Video-First AMAs & Live Q&A',
    render: () => `
      <section class="hero view-enter">
        <p class="eyebrow"><span class="dot"></span> One stage for every Ask Me Anything</p>
        <h1>Host live <em>video AMAs</em> on AMAStage.tv — text Q&amp;A coming on AMAStage.app.</h1>
        <p class="lead">
          AMAStage gives YouTube creators, Reddit hosts, and communities a dedicated stage for audience Q&amp;A.
          Bring viewers on camera live with <strong>AMAStage.tv</strong> today, or keep an eye out for async text AMAs on <strong>AMAStage.app</strong>.
        </p>
        <div class="hero-actions">
          <a class="btn btn-primary" href="https://amastage.tv/" rel="noopener">
            <span>Launch a video AMA on AMAStage.tv</span>
            <span aria-hidden="true">&rarr;</span>
          </a>
          <a class="btn btn-secondary" href="/text" data-route="/text">
            <span>Explore AMAStage.app (Coming soon)</span>
          </a>
        </div>
      </section>

      <section class="stage-grid view-enter" aria-label="AMAStage products">
        <article class="stage-card primary">
          <div>
            <div class="badge-row">
              <span class="domain-tag">amastage.tv</span>
              <span class="status-badge live"><span class="dot" style="background:#fff;box-shadow:none"></span> Live now</span>
            </div>
            <h2>Video AMA Sessions</h2>
            <p>
              Turn your YouTube, Twitch, or Reddit AMA into a live call-in show. Viewers submit questions, raise a hand,
              and join you on air right from the browser.
            </p>
            <ul class="feature-list">
              <li>Audience question queue with live moderation before anyone goes on air</li>
              <li>Browser-based video call-ins — zero app downloads for callers</li>
              <li>Broadcast-ready layout built for OBS, YouTube Live, and creator streams</li>
            </ul>
          </div>
          <div class="card-actions">
            <a class="btn btn-gold" href="https://amastage.tv/" rel="noopener">
              <span>Go to AMAStage.tv</span>
              <span aria-hidden="true">&rarr;</span>
            </a>
            <a class="btn btn-secondary" href="/video" data-route="/video">How video AMAs work</a>
          </div>
        </article>

        <article class="stage-card">
          <div>
            <div class="badge-row">
              <span class="domain-tag">amastage.app</span>
              <span class="status-badge soon">Coming soon</span>
            </div>
            <h2>Text Questions &amp; Async AMAs</h2>
            <p>
              Structured written Q&amp;A for creators, founders, and teams who want clean question boards,
              community upvoting, and permanent searchable answers.
            </p>
            <ul class="feature-list">
              <li>Collect and upvote text questions before, during, or after a session</li>
              <li>Clean, distraction-free Q&amp;A threads without noisy chat scroll</li>
              <li>Shareable AMA pages that pair naturally with your AMAStage.tv video shows</li>
            </ul>
          </div>
          <div class="card-actions">
            <a class="btn btn-secondary" href="/text" data-route="/text">
              <span>See what&rsquo;s planned</span>
              <span aria-hidden="true">&rarr;</span>
            </a>
            <a class="btn btn-primary" href="https://amastage.tv/" rel="noopener">Start with video on .tv</a>
          </div>
        </article>
      </section>

      <section class="strip view-enter" aria-label="Why AMAStage">
        <div>
          <h3>Built for creators first</h3>
          <p>Designed around YouTube live streams, Reddit AMAs, and community Q&amp;As where speed and moderation matter.</p>
        </div>
        <div>
          <h3>Two focused domains</h3>
          <p><strong>AMAStage.tv</strong> is purpose-built for live video shows; <strong>AMAStage.app</strong> focuses on text questions.</p>
        </div>
        <div>
          <h3>Zero viewer friction</h3>
          <p>Share one link in your stream description or subreddit post. Viewers ask or call in straight from any browser.</p>
        </div>
      </section>
    `,
  },

  '/video': {
    title: 'Video AMA Sessions — AMAStage.tv',
    render: () => `
      <section class="hero view-enter">
        <p class="eyebrow"><span class="dot"></span> AMAStage.tv &middot; Live now</p>
        <h1>Video-first <em>AMA sessions</em> for live creators.</h1>
        <p class="lead">
          Chat moves too fast for real conversations. <strong>AMAStage.tv</strong> organizes audience questions and lets you bring
          vetted viewers live on video or audio in one click.
        </p>
        <div class="hero-actions">
          <a class="btn btn-primary" href="https://amastage.tv/" rel="noopener">
            <span>Open AMAStage.tv</span>
            <span aria-hidden="true">&rarr;</span>
          </a>
          <a class="btn btn-secondary" href="https://amastage.tv/how-it-works/" rel="noopener">
            <span>Read the full guide</span>
          </a>
        </div>
      </section>

      <section class="detail-grid view-enter" aria-label="How AMAStage.tv works">
        <article class="detail-card">
          <span class="step-num">Step 01</span>
          <h3>Share your stage link</h3>
          <p>Drop your AMAStage.tv show link in YouTube Live chat, a Reddit AMA thread, or Discord so viewers can submit questions.</p>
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
    title: 'Text Questions — AMAStage.app (Coming Soon)',
    render: () => `
      <section class="hero view-enter">
        <p class="eyebrow">AMAStage.app &middot; Coming soon</p>
        <h1>Structured <em>text Q&amp;A</em> for every AMA.</h1>
        <p class="lead">
          <strong>AMAStage.app</strong> is our upcoming companion space for text-first Ask Me Anything sessions — built for
          asynchronous Q&amp;A, community voting, and clean readable archives.
        </p>
        <div class="hero-actions">
          <a class="btn btn-primary" href="https://amastage.tv/" rel="noopener">
            <span>Try live video AMAs on AMAStage.tv now</span>
            <span aria-hidden="true">&rarr;</span>
          </a>
          <a class="btn btn-secondary" href="/" data-route="/">Back to overview</a>
        </div>
      </section>

      <section class="detail-grid view-enter" aria-label="AMAStage.app roadmap">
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
          <p>Promote top text questions straight into a live AMAStage.tv video session whenever you want to answer on camera.</p>
        </article>
      </section>
    `,
  },

  '/about': {
    title: 'About AMAStage',
    render: () => `
      <section class="hero view-enter">
        <p class="eyebrow">About AMAStage</p>
        <h1>Built for real conversations with your audience.</h1>
        <p class="lead">
          AMAStage is built by <strong>Petamatic Limited</strong> (trading as Sneat, registered in Ireland).
          Our goal is simple: make Ask Me Anything sessions effortless for creators and genuinely engaging for viewers.
        </p>
        <div class="hero-actions">
          <a class="btn btn-primary" href="https://amastage.tv/" rel="noopener">Visit AMAStage.tv</a>
          <a class="btn btn-secondary" href="https://amastage.tv/about/tech-stack/" rel="noopener">Tech stack on AMAStage.tv</a>
        </div>
      </section>

      <section class="strip view-enter">
        <div>
          <h3>AMAStage.tv</h3>
          <p>Primary platform for live video AMA sessions and audience call-in shows. Live today.</p>
        </div>
        <div>
          <h3>AMAStage.app</h3>
          <p>Dedicated space for text questions and async AMA boards. Launching soon.</p>
        </div>
        <div>
          <h3>Contact &amp; Legal</h3>
          <p>Reach us at <a href="mailto:support@amastage.tv" style="text-decoration:underline">support@amastage.tv</a> or review our <a href="https://amastage.tv/terms/" rel="noopener" style="text-decoration:underline">Terms</a> and <a href="https://amastage.tv/privacy/" rel="noopener" style="text-decoration:underline">Privacy Notice</a>.</p>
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
