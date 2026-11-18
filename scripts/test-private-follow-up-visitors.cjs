// Additional browser actors for the two-Worker room acceptance runner.
// Product authority and media are local fixtures. Each actor has isolated
// Firebase state, and the transport verifies the synthetic bearer identity.
const assert = require('node:assert/strict');
const { createHash } = require('node:crypto');
const { expect } = require('@playwright/test');

module.exports = async function checkVisitors({
  browser,
  origin,
  code,
  roomURL,
  token,
  installRoutes,
  seedAuth,
}) {
  const room = { id: 'private-group', name: 'Green room', invitedCount: 2 };
  const defaultThanks = 'Thank you for joining the show!';
  const customThanks = 'Thank you for sharing your story.';
  const contexts = [];
  const baseline = {
    stageVersion: 5,
    placementVersion: 1,
    canTransfer: false,
    canFollowUp: false,
    canEditThanks: false,
    onAir: [],
    rooms: [],
    ownOnAir: false,
    thankYouMessage: defaultThanks,
  };
  async function visitor(uid, changes = {}) {
    const context = await browser.newContext({
      serviceWorkers: 'block',
      viewport: { width: 390, height: 844 },
    });
    contexts.push(context);
    const state = { ...baseline, ...changes };
    const requests = [];
    await installRoutes(context, uid, (req, url, reply) => {
      const op = url.pathname.split('/').pop();
      requests.push(op);
      if (op === 'follow_up_status') {
        assert.equal(url.searchParams.get('code'), code);
        return reply(200, state);
      }
      const body = req.postDataJSON();
      assert.equal(body.code, code);
      assert.equal(body.roomID, room.id);
      assert.equal(body.placementVersion, state.placementVersion);
      if (op === 'follow_up_enter') {
        assert.ok(body.deviceID);
        assert.ok(state.invitation?.roomID === room.id || state.canFollowUp);
        if (!state.invitation) {
          state.placementVersion++;
          state.invitation = {
            roomID: room.id,
            name: room.name,
            entryRequestID: body.deviceID,
          };
        }
        return reply(200, {
          outcome: 'admitted',
          roomURL,
          token,
          expiresAt: new Date(Date.now() + 60000).toISOString(),
        });
      }
      assert.equal(op, 'follow_up_leave');
      assert.equal(state.invitation?.roomID, room.id);
      state.placementVersion++;
      delete state.invitation;
      return reply(200, { ok: true });
    });
    const page = await context.newPage();
    page.setDefaultTimeout(12000);
    await page.goto(origin + '/fixture-auth');
    if (uid) await seedAuth(page, uid);
    return { page, state, requests };
  }
  const path = '/follow-up/' + code;
  const tracks = (page) =>
    page.evaluate(() =>
      (window.fixtureCalls ?? []).map(({ track }) => track.readyState),
    );
  const noRoom = (page) =>
    expect(page.getByText(room.name, { exact: true })).toHaveCount(0);
  const empty = 'You have no current follow-up invitation.';
  async function openRoom(person, button) {
    await person.page.getByText(button, { exact: true }).click();
    assert.equal(person.requests.includes('follow_up_enter'), false);
    await person.page
      .locator('sneat-meeting-room')
      .getByRole('button', { name: 'Join', exact: true })
      .click();
    await expect.poll(() => tracks(person.page)).toEqual(['live']);
  }
  try {
    const anonymous = await visitor(undefined);
    await anonymous.page.goto(origin + path);
    await expect
      .poll(() => new URL(anonymous.page.url()).pathname)
      .toBe('/login');
    assert.equal(new URL(anonymous.page.url()).hash, '#' + path);
    assert.deepEqual(anonymous.requests, []);
    await noRoom(anonymous.page);

    const stranger = await visitor('other-guest');
    await stranger.page.goto(origin + path + '?roomID=' + room.id);
    await expect(stranger.page.getByText(empty)).toBeVisible();
    await noRoom(stranger.page);
    await stranger.page.reload();
    await expect(stranger.page.getByText(empty)).toBeVisible();
    assert.ok(stranger.requests.every((op) => op === 'follow_up_status'));

    const caller = await visitor('invited-caller', { callerTurnEnded: true });
    // A returning caller's participation hint only allows a private status
    // read. The signed response determines completion and invitation.
    const marker = createHash('sha256')
      .update(JSON.stringify(['invited-caller', code]))
      .digest('hex');
    await caller.page.evaluate(
      (k) => sessionStorage.setItem('askstage.turn.' + k, '1'),
      marker,
    );
    await caller.page.goto(origin + '/' + code);
    await expect(
      caller.page.getByText(defaultThanks, { exact: true }),
    ).toBeVisible();
    await expect(
      caller.page.getByText('Open private follow-up', { exact: true }),
    ).toHaveCount(0);
    caller.state.thankYouMessage = customThanks;
    await caller.page.reload();
    await expect(
      caller.page.getByText(customThanks, { exact: true }),
    ).toBeVisible();
    caller.state.invitation = { roomID: room.id, name: room.name };
    await caller.page.reload();
    await expect(
      caller.page.getByText(customThanks, { exact: true }),
    ).toBeVisible();
    await caller.page
      .getByRole('link', { name: 'Open private follow-up' })
      .click();
    await expect(
      caller.page.getByText(/An organiser can join you here/),
    ).toBeVisible();
    await caller.page.reload();
    await expect(
      caller.page.getByText(room.name, { exact: true }),
    ).toBeVisible();
    await openRoom(caller, 'Open private room');

    const second = await visitor('second-invited-caller', {
      invitation: { roomID: room.id, name: room.name },
    });
    await second.page.goto(origin + path);
    await expect(
      second.page.getByText(/An organiser can join you here/),
    ).toBeVisible();
    await openRoom(second, 'Open private room');

    const staff = await visitor('assigned-follow-upper', {
      canFollowUp: true,
      rooms: [room],
    });
    await staff.page.goto(origin + path);
    await expect(
      staff.page.getByText('2 invited', { exact: true }),
    ).toBeVisible();
    await openRoom(staff, 'Open room');
    await expect.poll(() => tracks(caller.page)).toEqual(['live']);
    staff.state.canFollowUp = false;
    staff.state.rooms = [];
    staff.state.placementVersion++;
    delete staff.state.invitation;
    await expect(staff.page.getByText(empty)).toBeVisible({ timeout: 12000 });
    await expect.poll(() => tracks(staff.page)).toEqual(['ended']);
    await staff.page.reload();
    await expect(staff.page.getByText(empty)).toBeVisible();
    await noRoom(staff.page);
    assert.equal(
      staff.requests.filter((op) => op === 'follow_up_enter').length,
      1,
    );

    await caller.page
      .getByText('Leave private follow-up', { exact: true })
      .click();
    await expect(
      caller.page.getByText('You left private follow-up.', { exact: true }),
    ).toBeVisible();
    await expect.poll(() => tracks(caller.page)).toEqual(['ended']);
    await expect.poll(() => tracks(second.page)).toEqual(['live']);
    await second.page
      .getByText('Leave private follow-up', { exact: true })
      .click();
    await expect.poll(() => tracks(second.page)).toEqual(['ended']);
    await caller.page.getByRole('link', { name: 'Back to show' }).click();
    await expect(
      caller.page.getByText(customThanks, { exact: true }),
    ).toBeVisible();
    assert.equal(
      caller.requests.filter((op) => op === 'follow_up_leave').length,
      1,
    );
  } finally {
    await Promise.all(contexts.map((context) => context.close()));
  }
};
