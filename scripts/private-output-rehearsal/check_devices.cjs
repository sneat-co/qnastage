// Verify each Chromium process actually opens its own synthetic camera and mic.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require('@playwright/test');

async function observeDevices() {
  const stream = await navigator.mediaDevices.getUserMedia({
    video: true,
    audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: false },
  });
  const audio = new AudioContext();
  const video = document.createElement('video');
  try {
    video.srcObject = stream;
    video.muted = true;
    await video.play();
    await audio.resume();
    const analyser = audio.createAnalyser();
    analyser.fftSize = 4096;
    audio.createMediaStreamSource(stream).connect(analyser);
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 1;
    const ctx = canvas.getContext('2d');
    const read = () => {
      ctx.drawImage(video, 0, 0, 1, 1);
      const rgb = Array.from(ctx.getImageData(0, 0, 1, 1).data.slice(0, 3));
      const spectrum = new Float32Array(analyser.frequencyBinCount);
      analyser.getFloatFrequencyData(spectrum);
      const index = spectrum.indexOf(Math.max(...spectrum));
      return { rgb, hz: Math.round(index * audio.sampleRate / analyser.fftSize) };
    };
    await new Promise(resolve => setTimeout(resolve, 900));
    const before = read();
    await new Promise(resolve => setTimeout(resolve, 3300));
    return [before, read()];
  } finally {
    stream.getTracks().forEach(track => track.stop());
    video.srcObject = null;
    await audio.close();
  }
}

async function run() {
  const dir = fs.realpathSync(process.argv[2]);
  const server = http.createServer((_request, response) =>
    response.writeHead(200, { 'Content-Type': 'text/html' }).end('<title>Local devices</title>'),
  );
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const origin = 'http://127.0.0.1:' + server.address().port;
  const { host, private: room } = require('./markers.json');
  const participants = [['host', host], ['caller-a', room.alice], ['caller-b', room.bob],
    ['guest', room.guest], ['staff', room.staff]];
  async function check([label, marker]) {
    const browser = await chromium.launch({
      channel: 'chrome', headless: true,
      args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream',
        '--autoplay-policy=no-user-gesture-required',
        '--use-file-for-fake-video-capture=' + path.join(dir, label + '.y4m'),
        '--use-file-for-fake-audio-capture=' + path.join(dir, label + '.wav')],
    });
    try {
      const page = await browser.newPage({ permissions: ['camera','microphone'] });
      await page.route('**/*', route => new URL(route.request().url()).origin === origin
        ? route.continue() : route.abort());
      await page.goto(origin);
      const observations = await page.evaluate(observeDevices);
      for (const { rgb, hz: observed } of observations) {
        assert(rgb.every((v, i) => Math.abs(v - marker.rgb[i]) <= 39), label + ' camera marker missing');
        assert(Math.abs(observed - marker.hz) < 20, label + ' mic marker missing');
      }
      return { label, observations };
    } finally {
      await browser.close();
    }
  }
  try {
    const checks = await Promise.allSettled(participants.map(check));
    const failed = checks.find(item => item.status === 'rejected');
    if (failed) throw failed.reason;
    console.log(JSON.stringify({ devices: checks.map(item => item.value) }, null, 2));
  } finally {
    await new Promise(resolve => server.close(resolve));
  }
}

run().catch(error => { console.error(error.message); process.exitCode = 1; });
