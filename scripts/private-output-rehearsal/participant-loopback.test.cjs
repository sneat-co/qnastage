// Local test substitute for Daily's forwarding. Uses actual Chromium RTP
// tracks. No STUN, no provider account and no capture device.
const assert = require('node:assert/strict');
const http = require('node:http');
const { chromium } = require('@playwright/test');
const { observeGroups, admittedRoom } = require('./participant-observer.cjs');

async function installLoopback(actors, file, fault = '') {
  for (const actor of actors) {
    await actor.page.evaluate(
      async ({ file, label, fault }) => {
        const sdk = (await import('/app/' + file)).default;
        const call = sdk.getCallInstance();
        if (!call || !window.localOnlyDailyFixture)
          throw Error('loopback fixture required');
        const links = [];
        const cleanup = [];
        const local = { local: true, session_id: 'qa-' + label };
        const roster = { local };
        const room = await call.room();
        Object.assign(call, {
          participants() {
            if (
              fault === 'duplicate-roster' &&
              label === 'staff' &&
              roster['qa-alice'] &&
              roster['qa-bob']
            ) {
              return { ...roster, 'qa-bob': roster['qa-alice'] };
            }
            return roster;
          },
          subscribeToTracksAutomatically: () => true,
          async setInputDevicesAsync({ audioSource, videoSource }) {
            if (label === 'guest' && fault === 'foreign-audio') {
              const ctx = new AudioContext();
              const tone = ctx.createOscillator();
              tone.frequency.value = 660;
              const volume = ctx.createGain();
              volume.gain.value = 0.22;
              const mix = ctx.createMediaStreamDestination();
              const original = ctx.createMediaStreamSource(
                new MediaStream([audioSource]),
              );
              original.connect(mix);
              tone.connect(volume).connect(mix);
              tone.start();
              await ctx.resume();
              audioSource = mix.stream.getAudioTracks()[0];
              cleanup.push(async () => {
                audioSource.stop();
                tone.stop();
                await ctx.close();
              });
            }
            // The first color was measured after a real provider codec round trip.
            const videoControls = {
              'measured-shift': 'rgb(75,212,69)',
              'ambiguous-midpoint': 'rgb(70,180,125)',
              'ambiguous-margin': 'rgb(70,180,107)',
              'wrong-video': 'rgb(70,180,180)',
              'foreign-video': 'rgb(70,180,70)',
              'weak-blend': 'rgb(70,180,70)',
            };
            if (label === 'alice' && videoControls[fault]) {
              const canvas = document.createElement('canvas');
              canvas.width = 96;
              canvas.height = 64;
              const drawing = canvas.getContext('2d');
              const paint = () => {
                drawing.fillStyle = videoControls[fault];
                drawing.fillRect(0, 0, 96, 64);
                if (fault === 'foreign-video' || fault === 'weak-blend') {
                  drawing.fillStyle =
                    fault === 'weak-blend'
                      ? 'rgba(70,180,180,0.27)'
                      : 'rgb(70,180,180)';
                  drawing.fillRect(8, 8, 16, 16);
                }
              };
              paint();
              videoSource = canvas.captureStream(12).getVideoTracks()[0];
              const tick = setInterval(paint, 65);
              cleanup.push(() => {
                clearInterval(tick);
                videoSource.stop();
              });
            }
            for (const { audio, video } of links) {
              await audio.sender.replaceTrack(
                fault === 'missing-audio' && label === 'guest'
                  ? null
                  : audioSource,
              );
              await video.sender.replaceTrack(videoSource);
            }
          },
          setLocalAudio() {},
          setLocalVideo() {},
        });
        window.localRtp = {
          room: room.name,
          links,
          roster,
          label,
          async add(other, offering) {
            const pc = new RTCPeerConnection({ iceServers: [] });
            const audio =
              offering && pc.addTransceiver('audio', { direction: 'sendrecv' });
            const video =
              offering && pc.addTransceiver('video', { direction: 'sendrecv' });
            const record = { pc, audio, video };
            links.push(record);
            const id = 'qa-' + other;
            const p = {
              local: false,
              session_id: id,
              tracks: {
                audio: { state: 'loading' },
                video: { state: 'loading' },
              },
            };
            roster[id] = p;
            pc.ontrack = ({ track }) => {
              p.tracks[track.kind] = { state: 'playable', track };
            };
            return links.length - 1;
          },
          async description(i, type, remote) {
            const pc = links[i].pc;
            if (remote) await pc.setRemoteDescription(remote);
            if (type === 'answer')
              for (const tx of pc.getTransceivers()) {
                tx.direction = 'sendrecv';
                links[i][tx.receiver.track.kind] = tx;
              }
            if (!type) return;
            await pc.setLocalDescription(
              type === 'offer'
                ? await pc.createOffer()
                : await pc.createAnswer(),
            );
            const limit = Date.now() + 4000;
            while (pc.iceGatheringState !== 'complete') {
              if (Date.now() > limit)
                throw Error('local ICE gathering timed out');
              await new Promise((r) => setTimeout(r, 20));
            }
            return pc.localDescription.toJSON();
          },
          async close() {
            for (const { pc } of links) pc.close();
            for (const release of cleanup) await release();
          },
        };
      },
      { file, label: actor.label, fault },
    );
  }
  try {
    for (let i = 0; i < actors.length; i++)
      for (let j = i + 1; j < actors.length; j++) {
        const a = actors[i];
        const b = actors[j];
        // Local router is driven by the native-admitted rooms, never the test's expected group array.
        if (
          a.room !== b.room &&
          !(
            fault === 'cross-room' &&
            a.label === 'guest' &&
            b.label === 'alice'
          )
        )
          continue;
        const ai = await a.page.evaluate(
          (label) => window.localRtp.add(label, true),
          b.label,
        );
        const bi = await b.page.evaluate(
          (label) => window.localRtp.add(label, false),
          a.label,
        );
        const offer = await a.page.evaluate(
          (i) => window.localRtp.description(i, 'offer'),
          ai,
        );
        const answer = await b.page.evaluate(
          ([i, offer]) => window.localRtp.description(i, 'answer', offer),
          [bi, offer],
        );
        await a.page.evaluate(
          ([i, answer]) => window.localRtp.description(i, null, answer),
          [ai, answer],
        );
      }
  } catch (e) {
    await closeLinks(actors);
    throw e;
  }
}
async function closeLinks(actors) {
  await Promise.all(
    actors.map((a) => a.page.evaluate(() => window.localRtp?.close())),
  );
}

async function localControls() {
  const roomA = 'grpt-' + 'a'.repeat(40),
    roomB = 'grpt-' + 'b'.repeat(40);
  const server = http.createServer((req, res) => {
    if (req.url === '/app/sdk.js') {
      res.setHeader('content-type', 'text/javascript');
      res.end(
        'export default { getCallInstance: () => window.localOnlyDailyFixture }',
      );
      return;
    }
    res.setHeader('content-type', 'text/html');
    res.end('<!DOCTYPE html><title>Participant control</title>');
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  let browser;
  try {
    const origin = 'http://127.0.0.1:' + server.address().port;
    browser = await chromium.launch({
      args: [
        '--autoplay-policy=no-user-gesture-required',
        '--disable-features=WebRtcHideLocalIpsWithMdns',
        '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1',
      ],
    });
    const actors = [];
    for (const label of ['guest', 'staff', 'alice', 'bob']) {
      const page = await browser.newPage();
      await page.route('**/*', (route) =>
        new URL(route.request().url()).origin === origin
          ? route.continue()
          : route.abort(),
      );
      await page.goto(origin);
      const room = ['guest', 'staff'].includes(label) ? roomA : roomB;
      await page.evaluate((name) => {
        window.localOnlyDailyFixture = {
          meetingState: () => 'joined-meeting',
          room: async () => ({ name }),
        };
      }, room);
      actors.push({ page, room, label });
    }
    const options = {
      apiOrigin: origin,
      dailyHost: 'fixture.daily.co',
      code: 'ab12',
      roomID: 'a'.repeat(32),
    };
    const response = {
      url: () => origin + '/v0/amastage/follow_up_enter',
      status: () => 200,
      request: () => ({
        method: () => 'POST',
        postDataJSON: () => ({ code: options.code, roomID: options.roomID }),
      }),
      json: async () => ({
        outcome: 'admitted',
        token: 'synthetic',
        roomURL: 'https://fixture.daily.co/' + roomA,
      }),
    };
    assert.equal(await admittedRoom(response, options), roomA);
    await assert.rejects(
      admittedRoom(response, { ...options, roomID: 'b'.repeat(32) }),
    );
    await assert.rejects(
      admittedRoom(response, { ...options, dailyHost: 'foreign.daily.co' }),
    );
    await assert.rejects(
      admittedRoom(
        { ...response, json: async () => ({ outcome: 'pending' }) },
        options,
      ),
    );
    let groups = [
      ['guest', 'staff'],
      ['alice', 'bob'],
    ];
    for (const fault of [
      '',
      'measured-shift',
      'weak-blend',
      'ambiguous-midpoint',
      'ambiguous-margin',
      'wrong-video',
      'cross-room',
      'missing-audio',
      'foreign-audio',
      'foreign-video',
      'duplicate-roster',
    ]) {
      if (fault === 'duplicate-roster') {
        const staff = actors.find((a) => a.label === 'staff');
        staff.room = roomB;
        await staff.page.evaluate((name) => {
          window.localOnlyDailyFixture.room = async () => ({ name });
        }, roomB);
        groups = [['guest'], ['staff', 'alice', 'bob']];
      }
      await installLoopback(actors, 'sdk.js', fault);
      try {
        if (fault && fault !== 'measured-shift' && fault !== 'weak-blend') {
          await assert.rejects(
            observeGroups(actors, groups, 'sdk.js'),
            ['cross-room', 'duplicate-roster'].includes(fault)
              ? /unexpected remote participant roster/
              : [
                    'foreign-video',
                    'wrong-video',
                    'ambiguous-midpoint',
                    'ambiguous-margin',
                  ].includes(fault)
                ? /unexpected or missing remote video marker/
                : /incomplete remote media|unexpected or missing remote audio/,
          );
        } else {
          const report = await observeGroups(actors, groups, 'sdk.js');
          assert.deepEqual(report.guest.received, ['staff']);
          const alice = report.bob.measured.alice;
          assert.ok(alice.maxOwnDeviation <= 39 && alice.minSeparation >= 42);
          if (fault === 'measured-shift') assert.ok(alice.maxOwnDeviation > 27);
          if (fault === 'weak-blend') {
            // The tile survived RTP yet stayed within the calibrated acceptance bounds.
            assert.ok(alice.maxOwnDeviation > 20 && alice.minSeparation < 65);
          }
        }
      } catch (e) {
        for (const a of actors)
          console.error(
            a.label,
            await a.page.evaluate(() =>
              window.localRtp.links.map(({ pc, audio, video }) => [
                pc.connectionState,
                pc.iceConnectionState,
                audio.currentDirection,
                video.currentDirection,
                pc.getReceivers().map((r) => [r.track.kind, r.track.muted]),
                pc.getSenders().map((r) => r.track?.kind),
              ]),
            ),
          );
        throw e;
      } finally {
        await closeLinks(actors);
      }
      console.log('passed local RTP control', fault || 'correct two rooms');
    }
  } finally {
    try {
      await browser?.close();
    } finally {
      await new Promise((r) => server.close(r));
    }
  }
}
module.exports = { installLoopback, closeLinks };
if (require.main === module)
  localControls().catch((err) => {
    console.error(err.message);
    process.exitCode = 1;
  });
