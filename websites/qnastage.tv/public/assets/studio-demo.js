(() => {
  const root = document.querySelector('#main.studio-showcase');
  if (!root) return;
  const t = (key, values = {}) => (window.QNASTAGE_T?.[key] || key)
    .replace(/\{(\w+)\}/g, (token, name) => values[name] ?? token);
  const el = (id) => root.querySelector('#qna-' + id);
  const all = (selector) => [...root.querySelectorAll(selector)];
  const pressed = (selector, key, value) => all(selector).forEach((button) => {
    button.setAttribute('aria-pressed', String(button.dataset[key] === value));
  });
  const choice = (id) => el(id).querySelector('[data-choice][aria-pressed="true"]').dataset.choice;
  function onChoice(id, change) {
    const buttons = [...el(id).querySelectorAll('[data-choice]')];
    for (const button of buttons) button.addEventListener('click', () => {
      buttons.forEach((peer) => peer.setAttribute('aria-pressed', String(peer === button)));
      change(button.dataset.choice);
    });
  }

  all('[data-show-step]').forEach((button) => button.addEventListener('click', () => {
    const selected = button.dataset.showStep;
    pressed('[data-show-step]', 'showStep', selected);
    all('[data-show-panel]').forEach((panel) => { panel.hidden = panel.dataset.showPanel !== selected; });
  }));

  const questions = [
    { text: t('Can I run a show on my existing channel?'), kind: 'text', votes: 12, state: 'On air' },
    { text: t('What can my moderator do while I’m live?'), kind: 'video', votes: 8, state: 'Approved' },
    { text: t('Can my audience ask questions before the show?'), kind: 'audio', votes: 0, state: 'Awaiting approval' }
  ];
  const formats = { text: [t('Text'), 'align-left'], video: [t('Video'), 'video'], audio: [t('Audio'), 'mic'] };
  const roleLabels = { Producer: t('Producer'), Guest: t('Guest'), Host: t('Host'), Moderator: t('Moderator') };
  const questionStates = {
    'On air': t('On air'),
    Approved: t('Approved'),
    'Awaiting approval': t('Awaiting approval'),
  };
  const rooms = [
    { id: 'on-air', label: t('On air') },
    { id: 'backstage', label: t('Backstage') },
    { id: 'follow-1', label: t('Guest debrief') }
  ];
  const operator = { id: 'operator', name: t('You'), description: t('Show producer'), role: 'Producer', room: null, canGoLive: true };
  const caller = { id: 'sofia', name: 'Sofia', fullName: 'Sofia Torres', description: t('Audience caller'), role: 'Guest', room: null, request: 'Watching' };
  const speakers = [
    { id: 'maya', name: 'Maya', fullName: 'Maya Chen', description: t('Host of The Creator Desk'), role: 'Host', room: 'on-air' },
    { id: 'jules', name: 'Jules', fullName: 'Jules Rivera', description: t('Independent filmmaker'), role: 'Guest', room: 'on-air' },
    { id: 'nina', name: 'Nina', fullName: 'Nina Patel', description: t('Community moderator'), role: 'Moderator', room: 'on-air' },
    { id: 'devon', name: 'Devon', fullName: 'Devon Brooks', description: t('Video creator'), role: 'Guest', room: 'on-air' },
    { id: 'leila', name: 'Leila', fullName: 'Leila Hassan', description: t('Audience caller'), role: 'Guest', room: 'backstage' },
    caller,
    operator
  ];
  const occupants = (room) => speakers.filter((speaker) => speaker.room === room);
  let viewingTab = 'on-air';
  let viewingFollowUp = 'follow-1';
  const frameWidths = { s: '1.65fr', m: '2.6fr', l: '4.15fr' };
  const scene = { layout: 'stage', size: 'm', focus: '', floor: 'maya', spotlight: null, lineup: [] };
  let demoView = 'audience';
  let capture = null;
  let attached = null;
  let recordingRevision = 0;
  const permitted = (action) => {
    const policy = choice('who-' + action);
    return policy === 'everyone' || (policy === 'member' && choice('as') === 'member');
  };
  const explain = (action) => choice('who-' + action) === 'invite' ? t('By invitation only') : t('Paid members only');

  function syncOnAir(onAir) {
    scene.lineup = scene.lineup.filter((speaker) => onAir.includes(speaker));
    for (const speaker of onAir) {
      if (!scene.lineup.includes(speaker)) scene.lineup.push(speaker);
    }
    if (!onAir.some((speaker) => speaker.id === scene.floor)) scene.floor = onAir[0]?.id ?? '';
    if (!onAir.some((speaker) => speaker.id === scene.focus)) scene.focus = '';
    if (scene.spotlight) {
      for (const id of scene.spotlight) if (!onAir.some((speaker) => speaker.id === id)) scene.spotlight.delete(id);
      if (!scene.spotlight.size) scene.spotlight = null;
    }
  }

  function selectLayout(layout, speaker = '') {
    scene.layout = layout;
    scene.focus = speaker;
    pressed('[data-scene]', 'scene', layout);
    renderOverlay({ keepRoster: true });
  }

  function giveFloor(speaker) {
    const wasMuted = speaker.muted;
    speaker.muted = false;
    scene.floor = speaker.id;
    renderOverlay({ keepRoster: true });
    if (wasMuted) deskStatus(t('{name} is active and unmuted.', { name: speaker.name }));
  }

  const equalTileLayout = (layout) => layout === 'split' || layout === 'tall';

  function aimAt(speaker) {
    if (scene.layout === 'spotlight') {
      scene.spotlight = new Set([speaker.id, ...(scene.spotlight ?? [])]);
    } else if (!equalTileLayout(scene.layout)) {
      scene.focus = speaker.id;
    }
    giveFloor(speaker);
  }

  function isAimTarget(speaker) {
    if (scene.floor !== speaker.id) return false;
    if (equalTileLayout(scene.layout)) return true;
    if (scene.layout !== 'spotlight') return !scene.focus || scene.focus === speaker.id;
    return scene.spotlight ? scene.spotlight.values().next().value === speaker.id : speaker.role === 'Guest';
  }

  function personTile(speaker) {
    const tile = document.createElement('div');
    tile.className = 'camera-tile';
    tile.dataset.person = speaker.id;
    tile.setAttribute('role', 'group');
    const fullName = speaker.fullName ?? speaker.name;
    tile.setAttribute('aria-label', speaker.muted ? t('{name} video tile, muted', { name: fullName }) : t('{name} video tile', { name: fullName }));
    tile.setAttribute('aria-description', speaker.description);
    const caption = document.createElement('span');
    const first = document.createElement('span');
    const full = document.createElement('span');
    const description = document.createElement('span');
    caption.className = 'tile-person-name';
    caption.setAttribute('aria-hidden', 'true');
    first.className = 'tile-person-first';
    first.textContent = speaker.name;
    full.className = 'tile-person-full';
    full.textContent = fullName;
    description.className = 'tile-person-description';
    description.textContent = speaker.description;
    caption.append(first, full, description);
    tile.append(caption);
    return tile;
  }

  const framingLayouts = [
    ['stage', 'columns-3', t('Center')],
    ['focus', 'panel-right', t('Focus')],
    ['solo', 'square', t('Solo')]
  ];

  function frameSizePicker() {
    const picker = document.createElement('div');
    picker.className = 'tile-frame-size';
    picker.setAttribute('role', 'group');
    picker.setAttribute('aria-label', t('Video tile size'));
    for (const [size, label] of [['s', t('Small')], ['m', t('Medium')], ['l', t('Large')]]) {
      const button = document.createElement('button');
      button.type = 'button';
      button.textContent = size.toUpperCase();
      button.dataset.frameSize = size;
      button.setAttribute('aria-label', label);
      button.setAttribute('aria-pressed', String(size === scene.size));
      button.addEventListener('click', (event) => {
        scene.size = size;
        renderOverlay({ keepRoster: true });
        if (event.detail === 0) el('stage-cameras').querySelector('[data-frame-size="' + size + '"]')?.focus({ preventScroll: true });
      });
      picker.append(button);
    }
    return picker;
  }

  function cameraTile(speaker, index) {
    const tile = personTile(speaker);
    tile.dataset.slot = String(index);
    tile.toggleAttribute('data-floor', scene.floor === speaker.id);
    if (scene.layout === 'spotlight') {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'spotlight-control';
      button.setAttribute('aria-label', t('Spotlight {name}', { name: speaker.name }));
      button.setAttribute('aria-pressed', String(scene.spotlight?.has(speaker.id) ?? false));
      button.addEventListener('click', (event) => {
        const picked = new Set(scene.spotlight ?? []);
        if (picked.has(speaker.id)) picked.delete(speaker.id);
        else picked.add(speaker.id);
        scene.spotlight = picked.size ? picked : null;
        renderOverlay({ keepRoster: true });
        if (event.detail === 0) el('stage-cameras').querySelector('[data-person="' + speaker.id + '"] .spotlight-control')?.focus({ preventScroll: true });
      });
      tile.append(button);
    }
    const tools = document.createElement('div');
    tools.className = 'tile-tools';
    const tileButton = (key, icon, label, hint, active, action) => {
      const button = document.createElement('button');
      const glyph = document.createElement('i');
      const text = document.createElement('span');
      button.type = 'button';
      button.className = key;
      button.setAttribute('aria-label', hint);
      button.setAttribute('aria-pressed', String(active));
      button.dataset.tooltip = hint;
      glyph.dataset.lucide = icon;
      glyph.setAttribute('aria-hidden', 'true');
      text.textContent = label;
      button.append(glyph, text);
      button.addEventListener('click', action);
      return button;
    };
    const options = document.createElement('div');
    options.className = 'tile-options';
    options.append(tileButton('aim-tile', 'crosshair', t('Aim'), t('Aim at {name}', { name: speaker.name }), isAimTarget(speaker), (event) => {
      aimAt(speaker);
      if (event.detail === 0) el('stage-cameras').querySelector('[data-person="' + speaker.id + '"] .aim-tile')?.focus({ preventScroll: true });
    }));
    options.append(tileButton('mute-tile', speaker.muted ? 'mic-off' : 'mic', t('Mute'), muteLabel(speaker), Boolean(speaker.muted), (event) => {
      toggleMute(speaker);
      if (event.detail === 0) el('stage-cameras').querySelector('[data-person="' + speaker.id + '"] .mute-tile')?.focus({ preventScroll: true });
    }));
    for (const [layout, icon, label] of framingLayouts) {
      const key = 'tile-' + layout;
      const hint = label + ' ' + speaker.name;
      tools.append(tileButton(key, icon, label, hint, scene.layout === layout && scene.focus === speaker.id, (event) => {
        selectLayout(layout, speaker.id);
        if (event.detail === 0) el('stage-cameras').querySelector('[data-person="' + speaker.id + '"] .' + key)?.focus({ preventScroll: true });
      }));
    }
    tile.append(tools, options);
    if (index === 0 && (scene.layout === 'stage' || scene.layout === 'focus')) tile.append(frameSizePicker());
    return tile;
  }

  function captureFrameSwap(cameras, featured) {
    const framedLayouts = ['stage', 'focus'];
    if (!featured || !framedLayouts.includes(cameras.dataset.layout) || !framedLayouts.includes(scene.layout)) return [];
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return [];
    const previous = cameras.querySelector('[data-slot="0"]');
    if (!previous || previous.dataset.person === featured.id) return [];
    const incoming = cameras.querySelector('[data-person="' + featured.id + '"]');
    if (!incoming) return [];
    return [incoming, previous].map((tile) => ({ person: tile.dataset.person, bounds: tile.getBoundingClientRect() }));
  }

  function playFrameSwap(cameras, positions) {
    const moves = positions.map(({ person, bounds }) => {
      const tile = cameras.querySelector('[data-person="' + person + '"]');
      return { tile, from: bounds, to: tile?.getBoundingClientRect() };
    });
    moves.forEach(({ tile, from, to }, index) => {
      if (!tile?.animate || !from.width || !from.height || !to.width || !to.height) return;
      const transform = 'translate(' + (from.left - to.left) + 'px, ' + (from.top - to.top) + 'px) scale(' +
        (from.width / to.width) + ', ' + (from.height / to.height) + ')';
      const layer = { transformOrigin: 'top left', zIndex: index === 0 ? '3' : '2' };
      tile.animate([{ ...layer, transform }, { ...layer, transform: 'none' }], {
        duration: 340,
        easing: 'cubic-bezier(.22,.75,.24,1)',
      });
    });
  }

  function renderOverlay({ keepRoster = false } = {}) {
    const onAir = occupants('on-air');
    syncOnAir(onAir);
    const floor = onAir.find((speaker) => speaker.id === scene.floor) ?? onAir[0];
    const featured = onAir.find((speaker) => speaker.id === scene.focus) ?? floor;
    const cameras = el('stage-cameras');
    const swapPositions = cameras.dataset.count === String(onAir.length) ? captureFrameSwap(cameras, featured) : [];
    cameras.dataset.layout = onAir.length ? scene.layout : 'idle';
    cameras.dataset.count = String(onAir.length);
    cameras.style.setProperty('--on-air', onAir.length);
    cameras.style.setProperty('--others', Math.max(1, onAir.length - 1));
    cameras.style.setProperty('--stage-rows', Math.max(1, Math.ceil((onAir.length - 1) / 2)));
    cameras.style.setProperty('--lead-size', frameWidths[scene.size]);
    const splitColumns = Math.ceil(Math.sqrt(onAir.length));
    cameras.style.setProperty('--split-columns', splitColumns);
    cameras.style.setProperty('--split-rows', Math.ceil(onAir.length / splitColumns));
    if (!featured) {
      const idle = document.createElement('div');
      idle.className = 'stage-idle';
      idle.textContent = t('Nobody is on air.');
      cameras.replaceChildren(idle);
    } else if (scene.layout === 'spotlight') {
      const picked = scene.spotlight
        ? [...scene.spotlight].map((id) => onAir.find((speaker) => speaker.id === id)).filter(Boolean)
        : onAir.filter((speaker) => speaker.role === 'Guest');
      const stars = picked.length ? picked : [featured];
      const row = (people) => {
        const group = document.createElement('div');
        group.className = 'spot-row';
        group.append(...people.map(cameraTile));
        return group;
      };
      const others = onAir.filter((speaker) => !stars.includes(speaker));
      cameras.replaceChildren(row(stars), ...(others.length ? [row(others)] : []));
    } else if (equalTileLayout(scene.layout)) {
      cameras.replaceChildren(...onAir.map(cameraTile));
    } else {
      const featuredSlot = scene.lineup.indexOf(featured);
      if (featuredSlot > 0) {
        [scene.lineup[0], scene.lineup[featuredSlot]] = [featured, scene.lineup[0]];
      }
      const visible = scene.layout === 'solo' ? [featured] : scene.lineup;
      cameras.replaceChildren(...visible.map(cameraTile));
    }
    playFrameSwap(cameras, swapPositions);
    if (keepRoster) updateOnAirControls(onAir);
    else renderOnAirRoster();
    window.renderStudioIcons();
    el('on-air-floor').textContent = floor ? t('On-screen question') : t('Stage is empty');
    el('on-air-question').textContent = questions.find((question) => question.state === 'On air')?.text ?? '';
  }

  function queueItem(title, detail, action, handle) {
    const row = document.createElement('li');
    const description = document.createElement('span');
    const status = document.createElement('small');
    const button = document.createElement('button');
    description.textContent = title;
    status.textContent = detail;
    description.append(status);
    button.type = 'button';
    button.textContent = action;
    button.setAttribute('aria-label', action + ' · ' + title);
    button.disabled = !handle;
    if (handle) button.addEventListener('click', handle);
    row.append(description, button);
    return row;
  }

  const roomById = (id) => rooms.find((room) => room.id === id);
  const mayEnter = (person, room) => person !== operator || room !== 'on-air' || operator.canGoLive;
  const deskStatus = (message) => { el('desk-feedback').textContent = message; };
  const roomAction = (label, hint, handler) => {
    const button = document.createElement('button');
    button.type = 'button';
    button.textContent = label;
    button.setAttribute('aria-label', hint);
    button.addEventListener('click', handler);
    return button;
  };

  function moveTo(person, id, restoreFocus = false) {
    if (!roomById(id) || !mayEnter(person, id)) return;
    person.room = id;
    if (person === caller) caller.request = 'Admitted';
    deskStatus(person === operator ? t('You joined {room}.', { room: roomById(id).label }) : t('{name} moved to {room}.', { name: person.name, room: roomById(id).label }));
    renderRooms();
    renderOverlay();
    if (restoreFocus) {
      const next = all('[data-room-person="' + person.id + '"] button').find((button) => !button.closest('[hidden]')) ?? activeRoomTab();
      next?.focus({ preventScroll: true });
    }
  }

  function roomMoveAction(person, room) {
    const button = roomAction(room.label, t('Move {name} to {room}', { name: person.name, room: room.label }), () => moveTo(person, room.id, true));
    const arrow = document.createElement('span');
    arrow.className = 'room-move-arrow';
    arrow.textContent = '→';
    arrow.setAttribute('aria-hidden', 'true');
    button.prepend(arrow);
    return button;
  }

  function roomRemoveAction(person) {
    const button = roomAction(person === operator ? t('Leave room') : t('Kick out'), person === operator ? t('Leave your room') : t('Kick out {name}', { name: person.name }), () => removeFromRoom(person));
    button.className = 'kick-action';
    return button;
  }

  function personStateLabel(person) {
    return roleLabels[person.role] + (person.muted ? ' · ' + t('Muted') : '');
  }

  const muteLabel = (person) => person.muted ? t('Unmute {name}', { name: person.name }) : t('Mute {name}', { name: person.name });

  function updateMuteButton(button, person) {
    const pressed = String(Boolean(person.muted));
    if (button.getAttribute('aria-pressed') === pressed) return;
    const label = muteLabel(person);
    button.setAttribute('aria-pressed', pressed);
    button.setAttribute('aria-label', label);
    button.dataset.tooltip = label;
    const mic = document.createElement('i');
    mic.dataset.lucide = person.muted ? 'mic-off' : 'mic';
    mic.setAttribute('aria-hidden', 'true');
    button.replaceChildren(mic);
  }

  function toggleMute(person) {
    person.muted = !person.muted;
    deskStatus(person.muted ? t('{name} muted.', { name: person.name }) : t('{name} unmuted.', { name: person.name }));
    if (person.room === 'on-air') renderOverlay({ keepRoster: true });
    else renderRoomView();
  }

  function roomMuteAction(person) {
    const button = roomAction('', muteLabel(person), (event) => {
      toggleMute(person);
      if (person.room !== 'on-air' && event.detail === 0) {
        root.querySelector('[data-room-person="' + person.id + '"] .mute-action')?.focus({ preventScroll: true });
      }
    });
    button.className = 'mute-action';
    updateMuteButton(button, person);
    return button;
  }

  function updateFloorButton(button, person) {
    const hasFloor = scene.floor === person.id;
    const label = hasFloor ? t('Has floor') : t('Take floor');
    button.textContent = label;
    button.setAttribute('aria-label', label + ' · ' + person.name);
    button.setAttribute('aria-pressed', String(hasFloor));
  }

  function updateOnAirControls(people) {
    const roster = el('on-air-people');
    for (const person of people) {
      const row = roster.querySelector('[data-room-person="' + person.id + '"]');
      if (!row) continue;
      row.querySelector('.room-person-state').textContent = personStateLabel(person);
      updateMuteButton(row.querySelector('.mute-action'), person);
      updateFloorButton(row.querySelector('.row-floor'), person);
      for (const button of row.querySelectorAll('[data-row-layout]')) {
        button.setAttribute('aria-pressed', String(scene.focus === person.id && scene.layout === button.dataset.rowLayout));
      }
    }
  }

  function personRow(person) {
    const row = document.createElement('li');
    row.className = 'room-person';
    row.dataset.roomPerson = person.id;
    row.dataset.person = person.id;
    const name = document.createElement('strong');
    const role = document.createElement('small');
    const identity = document.createElement('div');
    const identityName = document.createElement('div');
    const actions = document.createElement('div');
    const stage = document.createElement('div');
    const moves = document.createElement('div');
    const controls = document.createElement('div');
    name.textContent = person.name;
    role.className = 'room-person-state';
    role.textContent = personStateLabel(person);
    identityName.className = 'room-person-name';
    identity.append(identityName, role);
    actions.className = 'room-person-controls';
    moves.className = controls.className = 'room-actions';
    moves.setAttribute('role', 'group');
    moves.setAttribute('aria-label', t('Move {name}', { name: person.name }));
    for (const room of rooms) {
      if (room.id === person.room || !mayEnter(person, room.id)) continue;
      moves.append(roomMoveAction(person, room));
    }
    identityName.append(name, roomMuteAction(person));
    controls.append(roomRemoveAction(person));
    if (person.room === 'on-air') {
      stage.className = 'room-actions stage-row-actions';
      stage.setAttribute('role', 'group');
      stage.setAttribute('aria-label', t('On-air controls for {name}', { name: person.name }));
      const floor = roomAction('', '', () => giveFloor(person));
      floor.className = 'row-floor';
      updateFloorButton(floor, person);
      stage.append(floor);
      for (const [layout, , label] of framingLayouts) {
        const frame = roomAction(label, label + ' ' + person.name, () => selectLayout(layout, person.id));
        frame.dataset.rowLayout = layout;
        frame.setAttribute('aria-pressed', String(scene.layout === layout && scene.focus === person.id));
        stage.append(frame);
      }
      actions.append(stage);
    }
    actions.append(moves, controls);
    row.append(identity, actions);
    return row;
  }

  function privatePersonTile(person) {
    const participant = document.createElement('div');
    participant.className = 'private-participant';
    participant.dataset.roomPerson = person.id;
    const tile = personTile(person);
    if (mayEnter(person, 'on-air')) {
      const promote = roomMoveAction(person, roomById('on-air'));
      promote.className = 'private-tile-action private-tile-on-air';
      tile.append(promote);
    }
    const mute = roomMuteAction(person);
    mute.classList.add('private-tile-action', 'private-tile-mute');
    tile.append(mute);

    const otherActions = document.createElement('div');
    otherActions.className = 'room-actions';
    for (const room of rooms) {
      if (room.id === person.room || room.id === 'on-air' || !mayEnter(person, room.id)) continue;
      otherActions.append(roomMoveAction(person, room));
    }
    if (person !== operator) otherActions.append(roomRemoveAction(person));
    participant.append(tile, otherActions);
    return participant;
  }

  function fillRoster(id, people) {
    const empty = document.createElement('li');
    empty.className = 'muted';
    empty.textContent = t('Nobody in this room yet.');
    el(id).replaceChildren(...(people.length ? people.map(personRow) : [empty]));
  }

  function renderOnAirRoster() {
    fillRoster('on-air-people', occupants('on-air'));
    const allowed = mayEnter(operator, 'on-air');
    el('join-air').hidden = operator.room === 'on-air';
    el('join-air').disabled = !allowed;
    el('join-air').textContent = allowed ? t('Join on air') : t('On-air permission needed');
  }

  function renderRooms() {
    renderRoomView();
    renderCallPath();
  }
  const activeRoomTab = () => el('room-choices').querySelector('[aria-selected="true"]');
  const privateRoomId = () => viewingTab === 'follow-ups' ? viewingFollowUp : 'backstage';

  function viewDeskTab(id) {
    viewingTab = id;
    renderRoomView();
    activeRoomTab()?.focus({ preventScroll: true });
  }

  function viewFollowUp(id) {
    viewingTab = 'follow-ups';
    viewingFollowUp = id;
    renderRoomView();
    el('follow-up-choices').querySelector('[aria-selected="true"]')?.focus({ preventScroll: true });
  }

  function renderTabs(listId, panelId, active, items, choose) {
    el(listId).replaceChildren(...items.map(({ id, label, count }) => {
      const button = roomAction(label, count === undefined ? label : label + ', ' + count, () => choose(id));
      button.id = 'qna-' + listId + '-' + id;
      button.className = 'desk-tab';
      button.setAttribute('role', 'tab');
      button.setAttribute('aria-selected', String(id === active));
      button.tabIndex = id === active ? 0 : -1;
      button.setAttribute('aria-controls', 'qna-' + panelId);
      if (count !== undefined) {
        const badge = document.createElement('span');
        badge.className = 'desk-tab-count';
        badge.textContent = String(count);
        badge.setAttribute('aria-hidden', 'true');
        button.append(badge);
      }
      return button;
    }));
    el(panelId).setAttribute('aria-labelledby', 'qna-' + listId + '-' + active);
  }

  function renderRoomView() {
    const followUps = rooms.slice(2);
    renderTabs('room-choices', 'room-roster', viewingTab, [
      { id: 'on-air', label: t('On air'), count: occupants('on-air').length },
      { id: 'backstage', label: t('Backstage'), count: occupants('backstage').length },
      { id: 'follow-ups', label: t('Follow-ups'), count: followUps.length },
      { id: 'questions', label: t('Questions'), count: questions.length },
      { id: 'overlay', label: t('Overlay') }
    ], viewDeskTab);
    const viewingPrivate = viewingTab === 'backstage' || viewingTab === 'follow-ups';
    el('air-tab').hidden = viewingTab !== 'on-air';
    el('private-room-page').hidden = !viewingPrivate;
    el('questions-tab').hidden = viewingTab !== 'questions';
    el('overlay-tab').hidden = viewingTab !== 'overlay';
    if (!viewingPrivate) {
      el('room-people').replaceChildren();
      el('private-cameras').replaceChildren();
      return;
    }
    const followingUp = viewingTab === 'follow-ups';
    el('backstage-journey').hidden = followingUp;
    el('follow-up-controls').hidden = !followingUp;
    if (followingUp) {
      el('private-roster').setAttribute('role', 'tabpanel');
      renderTabs('follow-up-choices', 'private-roster', viewingFollowUp,
        followUps.map((room) => ({ ...room, count: occupants(room.id).length })), viewFollowUp);
    } else {
      el('private-roster').removeAttribute('role');
      el('private-roster').removeAttribute('aria-labelledby');
    }
    const room = roomById(privateRoomId());
    const people = occupants(room.id);
    el('view-room-name').textContent = room.label;
    el('operator-location').textContent = operator.room ? t('You’re in {room}.', { room: roomById(operator.room).label }) : t('You’re viewing the desk.');
    const joined = operator.room === room.id;
    el('join-room').hidden = joined;
    el('join-room').textContent = t('Join {room}', { room: room.label });
    el('leave-room').hidden = !joined;
    const showTiles = !followingUp || joined;
    const cameras = el('private-cameras');
    const roster = el('room-people');
    cameras.hidden = !showTiles;
    roster.hidden = showTiles;
    cameras.toggleAttribute('data-joined', joined);
    if (!showTiles) {
      cameras.replaceChildren();
      fillRoster('room-people', people);
    } else {
      roster.replaceChildren();
      const empty = document.createElement('p');
      empty.className = 'muted';
      empty.textContent = t('Nobody in this room yet.');
      cameras.replaceChildren(...(people.length ? people.map(privatePersonTile) : [empty]));
    }
    window.renderStudioIcons();
  }

  for (const id of ['room-choices', 'follow-up-choices']) {
    el(id).addEventListener('keydown', (event) => {
      const tab = event.target.closest('[role="tab"]');
      if (!tab) return;
      const tabs = [...el(id).querySelectorAll('[role="tab"]')];
      const index = tabs.indexOf(tab);
      const vertical = el(id).getAttribute('aria-orientation') === 'vertical';
      const destinations = { [vertical ? 'ArrowUp' : 'ArrowLeft']: (index + tabs.length - 1) % tabs.length, [vertical ? 'ArrowDown' : 'ArrowRight']: (index + 1) % tabs.length, Home: 0, End: tabs.length - 1 };
      if (!Object.hasOwn(destinations, event.key)) return;
      event.preventDefault();
      tabs[destinations[event.key]].click();
    });
  }

  function removeFromRoom(person) {
    person.room = null;
    if (person === caller) caller.request = 'Removed';
    deskStatus(person === operator ? t('You left the room.') : t('{name} was removed from the show.', { name: person.name }));
    renderRooms();
    renderOverlay();
    activeRoomTab()?.focus({ preventScroll: true });
  }

  function renderCallPath() {
    const room = roomById(caller.room);
    const states = {
      Watching: [t('Watching the show.'), t('Waiting for a request.'), t('The stream shows the current panel.')],
      Waiting: [t('Request sent.'), t('{name} is waiting to be admitted.', { name: caller.name }), t('The stream shows the current panel.')],
      Removed: [t('The caller has left.'), t('Call ended.'), t('The stream shows the current panel.')],
      backstage: [t('Getting ready backstage.'), t('Ready to be brought on air.'), t('The stream shows the current panel.')],
      'on-air': [t('Joined the conversation.'), t('Caller on air.'), t('The caller is available in the broadcast layout.')]
    };
    const [audience, desk, overlay] = states[room?.id ?? caller.request] ??
      [t('In a private follow-up.'), t('Follow-up in {room}.', { room: room.label }), t('The stream shows the current panel.')];
    el('caller-screen').textContent = audience;
    el('caller-desk').textContent = desk;
    el('caller-overlay').textContent = overlay;
    el('request-join').hidden = caller.request !== 'Watching';
    el('admit-guest').hidden = caller.request !== 'Waiting';
  }

  function requestToJoin() {
    if (caller.request !== 'Watching') return false;
    caller.request = 'Waiting';
    renderCallPath();
    deskStatus(t('{name} requested to join. Admit the caller backstage from the desk.', { name: caller.name }));
    return true;
  }
  el('request-join').addEventListener('click', () => {
    if (requestToJoin()) el('admit-guest').focus({ preventScroll: true });
  });
  el('admit-guest').addEventListener('click', () => {
    if (caller.request !== 'Waiting') return;
    viewingTab = 'backstage';
    moveTo(caller, 'backstage', true);
  });
  el('join-air').addEventListener('click', () => moveTo(operator, 'on-air', true));
  el('join-room').addEventListener('click', () => {
    moveTo(operator, privateRoomId());
    el('leave-room').focus({ preventScroll: true });
  });
  el('leave-room').addEventListener('click', () => removeFromRoom(operator));
  el('new-follow-up').addEventListener('click', () => {
    const id = 'follow-' + (rooms.length - 1);
    rooms.push({ id, label: t('Follow up {number}', { number: rooms.length - 1 }) });
    deskStatus(t('Follow-up room created.'));
    viewFollowUp(id);
  });

  function advanceQuestion(question) {
    if (question.state === 'Awaiting approval') {
      question.state = 'Approved';
      return t('Approved. It now appears on the audience board.');
    }
    questions.forEach((item) => { if (item.state === 'On air') item.state = 'Approved'; });
    question.state = 'On air';
    return t('On air') + ' · ' + question.text;
  }

  const nextQuestionAction = (question) => question.state === 'Awaiting approval' ? t('Approve') : question.state === 'On air' ? t('On air') : t('Take live');
  function renderDeskQuestions() {
    el('message-queue').replaceChildren(...questions.map((question) => queueItem(
      question.text,
      formats[question.kind][0] + ' · ' + questionStates[question.state],
      nextQuestionAction(question),
      question.state === 'On air' ? null : () => {
        el('desk-feedback').textContent = advanceQuestion(question);
        renderQuestions();
      }
    )));
    renderRoomView();
    renderOverlay();
  }
  renderRooms();
  all('[data-scene]').forEach((button) => button.addEventListener('click', () => selectLayout(button.dataset.scene)));
  onChoice('overlay-color', (value) => { el('audience-overlay').dataset.ink = value; });
  onChoice('overlay-font', (value) => { el('audience-overlay').dataset.type = value; });

  function makePlayer(kind, url) {
    const player = document.createElement(kind);
    player.controls = true;
    player.preload = 'metadata';
    player.setAttribute('playsinline', '');
    player.setAttribute('aria-label', t('{format} question recording', { format: formats[kind][0] }));
    player.src = url;
    return player;
  }

  function setAttachment(recording, keepPrevious = false) {
    if (attached && !keepPrevious) URL.revokeObjectURL(attached.url);
    attached = recording;
    el('media-preview').replaceChildren();
    if (recording) el('media-preview').append(makePlayer(recording.kind, recording.url));
    el('remove-media').hidden = !recording;
    el('recording-status').textContent = recording ? t('{format} attached to your question.', { format: formats[recording.kind][0] }) : '';
  }

  function finishCapture(keep) {
    if (!capture) return;
    const current = capture;
    capture = null;
    current.keep = keep;
    clearTimeout(current.timer);
    if (current.recorder?.state === 'recording') current.recorder.stop();
    current.stream?.getTracks().forEach((track) => track.stop());
    el('stop').hidden = true;
    all('[data-record]').forEach((option) => { option.disabled = false; });
    if (!keep) el('recording-status').textContent = '';
  }

  function clearRecording() {
    recordingRevision++;
    finishCapture(false);
    setAttachment(null);
    el('media-file').value = '';
    el('file-fallback').hidden = true;
    el('recorder').hidden = true;
    all('[data-record-toggle]').forEach((button) => button.setAttribute('aria-expanded', 'false'));
  }

  function offerFile(kind) {
    el('media-file').accept = kind + '/*';
    el('media-file').setAttribute('capture', 'user');
    el('file-fallback').hidden = false;
    el('recording-status').textContent = t('Camera or microphone unavailable here. You can choose a recording instead.');
  }

  async function startCapture(kind) {
    if (!permitted('ask') || capture) return;
    el('file-fallback').hidden = true;
    const policy = document.permissionsPolicy ?? document.featurePolicy;
    if (!navigator.mediaDevices?.getUserMedia || !window.MediaRecorder ||
      (policy && (!policy.allowsFeature('microphone') || (kind === 'video' && !policy.allowsFeature('camera'))))) {
      offerFile(kind);
      return;
    }
    const current = { keep: false, parts: [], revision: recordingRevision };
    capture = current;
    all('[data-record]').forEach((option) => { option.disabled = true; });
    el('recording-status').textContent = t('Waiting for browser permission…');
    try {
      current.stream = await navigator.mediaDevices.getUserMedia({ audio: true, video: kind === 'video' });
      if (capture !== current) {
        current.stream.getTracks().forEach((track) => track.stop());
        return;
      }
      current.recorder = new MediaRecorder(current.stream);
      current.recorder.addEventListener('dataavailable', (event) => {
        if (event.data.size) current.parts.push(event.data);
      });
      current.recorder.addEventListener('stop', () => {
        if (!current.keep || current.revision !== recordingRevision || el('recorder').hidden || capture) return;
        const blob = new Blob(current.parts, { type: current.recorder.mimeType });
        if (blob.size) {
          setAttachment({ kind, url: URL.createObjectURL(blob) });
        } else {
          offerFile(kind);
        }
      });
      current.recorder.start();
      current.timer = setTimeout(() => finishCapture(true), 30000);
      el('stop').hidden = false;
      el('recording-status').textContent = t('Recording {format} · up to 30 seconds', { format: formats[kind][0] });
    } catch {
      if (capture !== current) return;
      finishCapture(false);
      offerFile(kind);
    }
  }

  all('[data-record-toggle]').forEach((button) => button.addEventListener('click', () => {
    if (!el('recorder').hidden) {
      clearRecording();
    } else {
      el('recorder').hidden = false;
      button.setAttribute('aria-expanded', 'true');
    }
  }));
  all('[data-record]').forEach((button) => button.addEventListener('click', () => startCapture(button.dataset.record)));
  el('stop').addEventListener('click', () => finishCapture(true));
  el('remove-media').addEventListener('click', () => { setAttachment(null); el('media-file').value = ''; });
  el('media-file').addEventListener('change', () => {
    const file = el('media-file').files[0];
    if (!file) return;
    const kind = el('media-file').accept.split('/')[0];
    if (!file.type.startsWith(kind + '/') || file.size > 25 * 1024 * 1024) {
      el('recording-status').textContent = t('Choose a file in {format} format, up to 25 MB.', { format: formats[kind][0] });
      return;
    }
    setAttachment({ kind, url: URL.createObjectURL(file) });
  });
  window.addEventListener('pagehide', (event) => {
    clearRecording();
    if (!event.persisted) questions.forEach((question) => { if (question.url) URL.revokeObjectURL(question.url); });
  });

  function renderQuestions() {
    const items = questions.filter((question) => demoView === 'crew' || question.state !== 'Awaiting approval');
    items.sort((a,b) => b.votes - a.votes);
    el('questions').replaceChildren(...items.map((question) => {
      const li = document.createElement('li');
      const text = document.createElement('div');
      text.className = 'question-copy';
      const detail = document.createElement('small');
      const button = document.createElement('button');
      text.textContent = question.text;
      const [format, icon] = formats[question.kind];
      detail.textContent = demoView === 'crew' || question.state === 'On air' ? questionStates[question.state] : '';
      if (detail.textContent) text.append(detail);
      const formatLabel = document.createElement('span');
      const formatIcon = document.createElement('i');
      formatLabel.className = 'format-label';
      formatIcon.dataset.lucide = icon;
      formatIcon.setAttribute('aria-hidden', 'true');
      formatLabel.append(formatIcon, format);
      if (question.url) text.append(makePlayer(question.kind, question.url));
      button.type = 'button';
      if (demoView === 'audience') {
        button.textContent = '↑ ' + question.votes;
        button.setAttribute('aria-label', t('Vote for {question}', { question: question.text }));
        button.setAttribute('aria-pressed', String(Boolean(question.voted)));
        button.disabled = !permitted('vote');
        button.addEventListener('click', () => {
          question.voted = !question.voted;
          question.votes += question.voted ? 1 : -1;
          renderQuestions();
          all('#qna-questions button').find((next) => next.getAttribute('aria-label') === button.getAttribute('aria-label'))?.focus();
        });
      } else {
        button.textContent = nextQuestionAction(question);
        button.disabled = question.state === 'On air';
        button.addEventListener('click', () => {
          el('demo-feedback').textContent = advanceQuestion(question);
          renderQuestions();
        });
      }
      li.append(formatLabel, text, button);
      return li;
    }));
    window.renderStudioIcons();
    el('question').disabled = !permitted('ask');
    el('send').disabled = !permitted('ask');
    el('record').disabled = !permitted('ask');
    if (!permitted('ask') && !el('recorder').hidden) clearRecording();
    const hint = [!permitted('ask') ? t('Asking') + ' · ' + explain('ask') : '', !permitted('vote') ? t('Voting') + ' · ' + explain('vote') : ''].filter(Boolean);
    el('access-hint').textContent = hint.join(' · ');
    renderDeskQuestions();
  }
  all('[data-demo-view]').forEach((button) => button.addEventListener('click', () => {
    demoView = button.dataset.demoView;
    if (demoView === 'crew') clearRecording();
    pressed('[data-demo-view]', 'demoView', demoView);
    el('demo-audience').hidden = demoView !== 'audience';
    el('demo-crew').hidden = demoView !== 'crew';
    el('demo-feedback').textContent = '';
    renderQuestions();
  }));
  ['as','who-ask','who-vote','who-call'].forEach((id) => onChoice(id, () => {
    el('demo-feedback').textContent = '';
    renderQuestions();
  }));
  el('call').addEventListener('click', () => {
    if (!permitted('call')) {
      el('demo-feedback').textContent = t('Call requests') + ' · ' + explain('call') + '.';
      return;
    }
    el('demo-feedback').textContent = requestToJoin() ? t('Call requested. Admit {name} from the demo desk.', { name: caller.name }) : t('{name} has already requested to join.', { name: caller.name });
  });
  el('ask-form').addEventListener('submit', (event) => {
    event.preventDefault();
    const question = el('question').value.trim();
    if (!permitted('ask')) return;
    if (capture) {
      el('demo-feedback').textContent = t('Stop the recording before adding your question.');
      return;
    }
    if (!question && !attached) {
      el('demo-feedback').textContent = t('Type a question or add a recording.');
      return;
    }
    const kind = attached?.kind ?? 'text';
    questions.push({ text: question || t('{format} question', { format: formats[kind][0] }), kind, url: attached?.url, votes: 0, state: 'Awaiting approval' });
    setAttachment(null, true);
    clearRecording();
    el('demo-feedback').textContent = t('Question added. Open Crew desk to see it in the sample queue.');
    el('question').value = '';
    renderQuestions();
  });
  renderQuestions();
})();
