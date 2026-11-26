(() => {
  // The marketing demo is dependency-free. Its icons all use the same stroke and view box.
  const paths = {
    'align-left': 'M4 5h16M4 10h12M4 15h16M4 20h12',
    'arrow-up-circle': 'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20ZM12 16V8m-4 4 4-4 4 4',
    'calendar-days': 'M4 5h16v16H4zm0 5h16M8 3v4m8-4v4m-8 7h2m4 0h2m-8 4h2m4 0h2',
    'columns-3': 'M3 5h18v14H3zm5 0v14m8-14v14',
    crosshair: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18Zm0-19v5m0 10v5M2 12h5m10 0h5',
    headphones: 'M3 15v-3a9 9 0 0 1 18 0v3m-18-2h4v7H4a1 1 0 0 1-1-1zm18 0h-4v7h3a1 1 0 0 0 1-1z',
    'list-checks': 'm3 6 2 2 4-4m-6 10 2 2 4-4m3-6h9m-9 8h9m-9 6h9',
    'messages-square': 'M3 4h13v10H8l-5 4zm15 4h3v12l-4-3h-6',
    mic: 'M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3ZM5 10v2a7 7 0 0 0 14 0v-2m-7 9v3m-3 0h6',
    'mic-off': 'M3 3l18 18M9 7V5a3 3 0 0 1 6 0v7m-6-1v1a3 3 0 0 0 4 3M5 10v2a7 7 0 0 0 12 5m2-7v2m-7 7v3m-3 0h6',
    monitor: 'M3 4h18v13H3zm9 13v4m-4 0h8',
    'panel-right': 'M3 5h18v14H3zm12 0v14m0-7h6',
    play: 'm8 4 13 8-13 8z',
    'qr-code': 'M3 3h6v6H3zm12 0h6v6h-6zM3 15h6v6H3zm9-3h3m3 0h3m-9 3v6m3-3h6m-3-3v6m3-6v2',
    radio: 'M9 9a4 4 0 0 0 0 6m6-6a4 4 0 0 1 0 6M6 6a8 8 0 0 0 0 12M18 6a8 8 0 0 1 0 12m-6-6h.01',
    'radio-tower': 'm8 22 4-13 4 13m-6-6h4M7 5a7 7 0 0 0 0 8m10-8a7 7 0 0 1 0 8M4 2a11 11 0 0 0 0 14m16-14a11 11 0 0 1 0 14',
    scissors: 'm6 7 14 13M6 17 20 4M5 8a3 3 0 1 0 0-6 3 3 0 0 0 0 6Zm0 14a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z',
    'sliders-horizontal': 'M4 6h4m4 0h8M4 12h10m4 0h2M4 18h2m4 0h10M8 4h4v4H8zm6 6h4v4h-4zM6 16h4v4H6z',
    square: 'M4 4h16v16H4z',
    ticket: 'M3 7h18v3a2 2 0 0 0 0 4v3H3v-3a2 2 0 0 0 0-4zm11 0v2m0 2v2m0 2v2',
    users: 'M9 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zm-7 8v-2a4 4 0 0 1 4-4h6a4 4 0 0 1 4 4v2m1-15a4 4 0 0 1 0 7m1 2a4 4 0 0 1 4 4v2',
    video: 'M3 6h12v12H3zm12 4 6-4v12l-6-4',
    workflow: 'M3 3h6v6H3zm12 12h6v6h-6zM9 6h4a5 5 0 0 1 5 5v4M9 17h3m-6 0h.01',
  };
  const ns = 'http://www.w3.org/2000/svg';
  function render() {
    for (const placeholder of document.querySelectorAll('i[data-lucide]')) {
      const definition = paths[placeholder.dataset.lucide];
      if (!definition) continue;
      const icon = document.createElementNS(ns, 'svg');
      icon.setAttribute('class', 'lucide ' + placeholder.className);
      icon.setAttribute('viewBox', '0 0 24 24');
      icon.setAttribute('fill', 'none');
      icon.setAttribute('stroke', 'currentColor');
      icon.setAttribute('stroke-width', '2');
      icon.setAttribute('stroke-linecap', 'round');
      icon.setAttribute('stroke-linejoin', 'round');
      icon.setAttribute('aria-hidden', 'true');
      const path = document.createElementNS(ns, 'path');
      path.setAttribute('d', definition);
      icon.append(path);
      placeholder.replaceWith(icon);
    }
  }
  window.renderStudioIcons = render;
  render();
})();
