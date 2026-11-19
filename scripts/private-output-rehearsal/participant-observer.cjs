// QA only. The normal authenticated AskStage pages own all transfer and entry requests.
const assert = require('node:assert/strict');
const path = require('node:path');

const markers = Object.freeze({
  guest: { rgb: [70, 180, 180], hz: 440 },
  staff: { rgb: [180, 160, 70], hz: 1400 },
  alice: { rgb: [70, 180, 70], hz: 660 },
  bob: { rgb: [180, 70, 70], hz: 1000 },
});

function localOrigin(origin) {
  const url = new URL(origin);
  assert.ok(
    ['http:', 'https:'].includes(url.protocol) &&
      !url.username &&
      !url.password &&
      (['127.0.0.1', 'localhost', '[::1]'].includes(url.hostname) ||
        url.hostname.endsWith('.localhost')),
    'requires an isolated local test host',
  );
  return url.origin;
}

function sdkFile(stats) {
  const matches = Object.entries(stats.outputs).filter(([, bundle]) =>
    /\/@daily-co\/daily-js\/dist\/daily-esm\.js$/.test(bundle.entryPoint || ''),
  );
  assert.equal(
    matches.length,
    1,
    'build must contain exactly one Daily JS entry',
  );
  const file = path.basename(matches[0][0]);
  assert.match(file, /^[\w.-]+\.js$/);
  return file;
}

// Call while the native Enter request is still outstanding. Keep only the room
// name and visit scope. Never store or return the bearer token.
async function admittedRoom(response, { apiOrigin, code, roomID, dailyHost }) {
  const url = new URL(response.url());
  const request = response.request();
  assert.equal(url.origin, localOrigin(apiOrigin));
  assert.equal(url.pathname, '/v0/askstage/follow_up_enter');
  assert.equal(request.method(), 'POST');
  const visit = request.postDataJSON();
  assert.equal(visit.code, code);
  assert.match(roomID, /^[a-f0-9]{32}$/);
  assert.equal(visit.roomID, roomID);
  assert.equal(response.status(), 200);
  const data = await response.json();
  assert.ok(
    data.outcome === 'admitted' &&
      typeof data.token === 'string' &&
      data.token.length > 0,
  );
  const room = new URL(data.roomURL);
  assert.match(dailyHost, /^[a-z0-9-]+\.daily\.co$/);
  assert.ok(
    room.protocol === 'https:' &&
      room.host === dailyHost &&
      !room.username &&
      !room.password &&
      !room.search &&
      !room.hash,
  );
  assert.match(room.pathname, /^\/grpt-[A-Za-z0-9_-]{40}$/);
  return room.pathname.slice(1);
}

// This function runs inside the actual admitted product page. Dynamic import
// reuses the SDK instance loaded by Angular; the observer never joins a room.
async function attach({ file, roomName, marker }) {
  if (!['127.0.0.1', 'localhost', '[::1]'].includes(location.hostname))
    throw Error('expected local rehearsal origin');
  const sdk = (await import(new URL('/app/' + file, location.origin).href))
    .default;
  const call = sdk.getCallInstance();
  if (
    !call ||
    call.subscribeToTracksAutomatically() !== true ||
    call.meetingState() !== 'joined-meeting' ||
    (await call.room())?.name !== roomName
  )
    throw Error('active SDK room differs from the native admission');
  const local = call.participants().local;
  if (!local?.local || !local.session_id)
    throw Error('missing local provider session');

  const canvas = document.createElement('canvas');
  canvas.width = 96;
  canvas.height = 64;
  const drawing = canvas.getContext('2d');
  const paint = () => {
    drawing.fillStyle = 'rgb(' + marker.rgb.join(',') + ')';
    drawing.fillRect(0, 0, 96, 64);
  };
  paint();
  const camera = canvas.captureStream(12);
  const ticker = setInterval(paint, 65);
  const audio = new AudioContext();
  const tone = audio.createOscillator();
  const volume = audio.createGain();
  const mic = audio.createMediaStreamDestination();
  tone.frequency.value = marker.hz;
  volume.gain.value = 0.35;
  tone.connect(volume).connect(mic);
  tone.start();
  const stop = async () => {
    try {
      if (
        sdk.getCallInstance() === call &&
        call.meetingState() === 'joined-meeting'
      ) {
        call.setLocalAudio(false);
        call.setLocalVideo(false);
      }
    } finally {
      clearInterval(ticker);
      camera.getTracks().forEach((track) => track.stop());
      mic.stream.getTracks().forEach((track) => track.stop());
      tone.stop();
      await audio.close();
    }
  };
  try {
    await audio.resume();
    await call.setInputDevicesAsync({
      videoSource: camera.getVideoTracks()[0],
      audioSource: mic.stream.getAudioTracks()[0],
    });
    call.setLocalAudio(true);
    call.setLocalVideo(true);
    return { call, sdk, roomName, session: local.session_id, stop };
  } catch (e) {
    await stop();
    throw e;
  }
}

async function observe(state, { peers, markers, samples }) {
  const { call, sdk, roomName, session } = state;
  function remote() {
    const all = call.participants();
    if (
      sdk.getCallInstance() !== call ||
      call.meetingState() !== 'joined-meeting' ||
      all.local?.session_id !== session
    )
      throw Error('admitted session changed');
    const members = Object.entries(all)
      .filter(([key]) => key !== 'local')
      .map(([, participant]) => participant);
    const observed = new Set(members.map((p) => p.session_id));
    if (
      members.some((p) => p.local) ||
      observed.size !== members.length ||
      observed.size !== peers.length ||
      !peers.every((peer) => observed.has(peer.id))
    )
      throw Error('unexpected remote participant roster');
    return members;
  }
  const sound = new AudioContext();
  const readers = [];
  const measured = {};
  const silent = sound.createGain();
  silent.gain.value = 0;
  silent.connect(sound.destination);
  try {
    await sound.resume();
    // RTP subscription can start after the application admits a participant.
    // Evidence begins only when every expected stream is playable.
    const deadline = Date.now() + 7000;
    for (;;) {
      const roster = remote();
      if (
        roster.every(
          (p) =>
            p.tracks.audio.state === 'playable' &&
            p.tracks.video.state === 'playable' &&
            p.tracks.audio.track &&
            !p.tracks.audio.track.muted &&
            p.tracks.video.track &&
            !p.tracks.video.track.muted,
        )
      )
        break;
      if (Date.now() >= deadline) throw Error('incomplete remote media');
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
    for (const p of remote()) {
      const peer = peers.find((item) => item.id === p.session_id);
      const a = p.tracks.audio,
        v = p.tracks.video;
      if (
        a.state !== 'playable' ||
        v.state !== 'playable' ||
        !a.track ||
        !v.track
      )
        throw Error('incomplete remote media');
      measured[peer.label] = {
        maxOwnDeviation: 0,
        minForeignDistance: Infinity,
        minSeparation: Infinity,
        minOwnToneAmplitude: Infinity,
        maxForeignToneAmplitude: 0,
      };
      const analyser = sound.createAnalyser();
      analyser.fftSize = 8192;
      const source = sound.createMediaStreamSource(new MediaStream([a.track]));
      source.connect(analyser).connect(silent);
      const video = document.createElement('video');
      video.muted = true;
      video.playsInline = true;
      video.srcObject = new MediaStream([v.track, a.track]);
      const canvas = document.createElement('canvas');
      canvas.width = 96;
      canvas.height = 64;
      const drawing = canvas.getContext('2d', { willReadFrequently: true });
      readers.push({
        peer,
        analyser,
        source,
        video,
        drawing,
        audioTrack: a.track,
        videoTrack: v.track,
      });
      await Promise.race([
        video.play(),
        new Promise((_, reject) =>
          setTimeout(() => reject(Error('remote video stalled')), 3000),
        ),
      ]);
    }
    for (let iteration = 0; iteration < samples; iteration++) {
      await new Promise((resolve) => setTimeout(resolve, 240));
      const members = remote();
      for (const reader of readers) {
        const { peer, analyser, video, drawing, audioTrack, videoTrack } =
          reader;
        const tracks = members.find((p) => p.session_id === peer.id)?.tracks;
        if (
          !tracks ||
          tracks.audio.track !== audioTrack ||
          tracks.video.track !== videoTrack ||
          [audioTrack, videoTrack].some(
            (track) => track.readyState !== 'live' || track.muted,
          ) ||
          Object.entries(tracks).some(
            ([kind, t]) =>
              kind !== 'audio' &&
              kind !== 'video' &&
              (t?.track || t?.state === 'playable'),
          )
        )
          throw Error('remote tracks changed or contain extra media');
        if (
          video.readyState < 2 ||
          !video.videoWidth ||
          video.currentTime <= (reader.lastTime ?? -1)
        )
          throw Error('missing fresh remote frame');
        reader.lastTime = video.currentTime;
        const { width, height } = drawing.canvas;
        drawing.drawImage(video, 0, 0, width, height);
        const frame = drawing.getImageData(0, 0, width, height).data;
        const evidence = measured[peer.label];
        const expected = markers[peer.label].rgb;
        const alternatives = Object.entries(markers)
          .filter(([label]) => label !== peer.label)
          .map(([, marker]) => marker.rgb);
        function distance(i, rgb) {
          return Math.max(
            Math.abs(rgb[0] - frame[i]),
            Math.abs(rgb[1] - frame[i + 1]),
            Math.abs(rgb[2] - frame[i + 2]),
          );
        }
        for (let i = 0; i < frame.length; i += 4) {
          const own = distance(i, expected);
          let foreign = Infinity;
          for (const color of alternatives)
            foreign = Math.min(foreign, distance(i, color));
          const margin = foreign - own;
          // Every pixel must match the expected sender with a clear margin.
          // Real synthetic video shifted up to 32 units from its source RGB.
          if (own > 39 || margin < 42)
            throw Error(
              'unexpected or missing remote video marker in ' + peer.label,
            );
          evidence.maxOwnDeviation = Math.max(evidence.maxOwnDeviation, own);
          evidence.minForeignDistance = Math.min(
            evidence.minForeignDistance,
            foreign,
          );
          evidence.minSeparation = Math.min(evidence.minSeparation, margin);
        }
        const signal = new Float32Array(analyser.fftSize);
        analyser.getFloatTimeDomainData(signal);
        for (const [label, mark] of Object.entries(markers)) {
          let re = 0,
            im = 0;
          for (let i = 0; i < signal.length; i++) {
            const angle = (2 * Math.PI * i * mark.hz) / sound.sampleRate;
            re += signal[i] * Math.cos(angle);
            im += signal[i] * Math.sin(angle);
          }
          const power = (2 * Math.hypot(re, im)) / signal.length;
          if (label === peer.label)
            evidence.minOwnToneAmplitude = Math.min(
              evidence.minOwnToneAmplitude,
              power,
            );
          else
            evidence.maxForeignToneAmplitude = Math.max(
              evidence.maxForeignToneAmplitude,
              power,
            );
          if (power > 0.035 !== (label === peer.label))
            throw Error(
              'unexpected or missing remote audio/video marker ' +
                label +
                ' in ' +
                peer.label +
                ', sample ' +
                iteration +
                ', tone ' +
                power.toFixed(3),
            );
        }
      }
    }
    if ((await call.room())?.name !== roomName)
      throw Error('room changed during observation');
    return {
      received: readers.map(({ peer }) => peer.label).sort(),
      samples,
      measured,
    };
  } finally {
    for (const { video, source } of readers) {
      video.pause();
      video.srcObject = null;
      source.disconnect();
    }
    silent.disconnect();
    await sound.close();
  }
}

// groups is the expected outcome of the organizer action, independent of the SDK roster.
async function observeGroups(actors, groups, file) {
  const expected = groups.flat();
  assert.deepEqual([...expected].sort(), Object.keys(markers).sort());
  assert.deepEqual(
    actors.map((a) => a.label).sort(),
    Object.keys(markers).sort(),
  );
  assert.equal(groups.length, 2);
  const rooms = groups.map(
    (group) =>
      new Set(group.map((label) => actors.find((a) => a.label === label).room)),
  );
  assert.ok(
    rooms.every((room) => room.size === 1) &&
      [...rooms[0]][0] !== [...rooms[1]][0],
    'native room split differs',
  );
  const attached = [];
  try {
    for (const a of actors) {
      assert.match(a.room, /^grpt-[A-Za-z0-9_-]{40}$/);
      const handle = await a.page.evaluateHandle(attach, {
        file,
        roomName: a.room,
        marker: markers[a.label],
      });
      attached.push({ ...a, handle });
    }
    for (const a of attached)
      a.id = await a.handle.evaluate((state) => state.session);
    assert.equal(new Set(attached.map((a) => a.id)).size, actors.length);
    const results = await Promise.allSettled(
      attached.map(async (a) => {
        const labels = groups.find((group) => group.includes(a.label));
        const peers = attached
          .filter((p) => p !== a && labels.includes(p.label))
          .map(({ id, label }) => ({ id, label }));
        return [
          a.label,
          await a.handle.evaluate(observe, { peers, markers, samples: 8 }),
        ];
      }),
    );
    const failed = results.find((r) => r.status === 'rejected');
    if (failed) throw failed.reason;
    return Object.fromEntries(results.map((r) => r.value));
  } finally {
    const closed = await Promise.allSettled(
      attached.map(async ({ handle }) => {
        try {
          await handle.evaluate((state) => state.stop());
        } finally {
          await handle.dispose();
        }
      }),
    );
    if (closed.some((r) => r.status === 'rejected'))
      throw Error('synthetic media cleanup incomplete');
  }
}
// Supply the normal UI action. This helper observes the resulting HTTP
// exchange and never creates a transfer, invitation or grant of its own.
async function transferredRoom(
  response,
  {
    apiOrigin,
    code,
    participantIDs,
    newRoomName,
    roomID: expectedRoomID,
    stageVersion,
  },
) {
  const url = new URL(response.url());
  assert.equal(url.origin, localOrigin(apiOrigin));
  assert.equal(url.pathname, '/v0/askstage/follow_up_transfer');
  const req = response.request();
  assert.equal(req.method(), 'POST');
  const body = req.postDataJSON();
  assert.equal(body.code, code);
  assert.ok(Number.isSafeInteger(body.stageVersion) && body.stageVersion >= 0);
  if (stageVersion !== undefined) assert.equal(body.stageVersion, stageVersion);
  if (expectedRoomID !== undefined) {
    assert.match(expectedRoomID, /^[a-f0-9]{32}$/);
    assert.equal(newRoomName, undefined);
    assert.equal(body.newRoomName, undefined);
    assert.equal(body.roomID, expectedRoomID);
  } else {
    assert.equal(typeof newRoomName, 'string');
    assert.ok(newRoomName.trim().length > 0);
    assert.equal(body.newRoomName, newRoomName);
    assert.equal(body.roomID, undefined);
  }
  assert.ok(
    participantIDs.length > 0 &&
      new Set(participantIDs).size === participantIDs.length,
  );
  assert.deepEqual([...body.participantIDs].sort(), [...participantIDs].sort());
  assert.equal(response.status(), 200);
  const { roomID } = await response.json();
  assert.match(roomID, /^[a-f0-9]{32}$/);
  if (expectedRoomID !== undefined) assert.equal(roomID, expectedRoomID);
  return roomID;
}
module.exports = { admittedRoom, observeGroups, sdkFile, transferredRoom };
