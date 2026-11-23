// Operator harness for already-authenticated synthetic AMAStage pages. It
// operates the existing follow-up UI; all grants still come from the product.
const assert = require('node:assert/strict');
const { admittedRoom, transferredRoom } = require('./participant-observer.cjs');

function checkedPage(page, scope) {
  const local = new URL(page.url());
  assert.ok(['localhost', '127.0.0.1', '[::1]'].includes(local.hostname));
  assert.equal(
    local.pathname.replace(/^\/app\//, '/'),
    '/follow-up/' + scope.code,
  );
  const api = new URL(scope.apiOrigin);
  assert.ok(
    ['localhost', '127.0.0.1', '[::1]'].includes(api.hostname) ||
      api.hostname.endsWith('.localhost'),
  );
}
async function observeAction(page, scope, operation, matches, click) {
  const [request] = await Promise.all([
    page.waitForRequest(
      (req) => {
        const url = new URL(req.url());
        if (
          req.method() !== 'POST' ||
          url.origin !== scope.apiOrigin ||
          url.pathname !== '/v0/amastage/' + operation
        )
          return false;
        const body = req.postDataJSON();
        return body?.code === scope.code && matches(body);
      },
      { timeout: 15000 },
    ),
    click(),
  ]);
  let timer;
  try {
    const response = await Promise.race([
      request.response(),
      new Promise((_, reject) => {
        timer = setTimeout(
          () => reject(new Error('follow-up action response timed out')),
          15000,
        );
      }),
    ]);
    assert.ok(response, 'expected a response to the observed follow-up action');
    return response;
  } finally {
    clearTimeout(timer);
  }
}

async function transferFromStage(page, scope, participants, destination) {
  checkedPage(page, scope);
  assert.ok(participants.length > 0 && participants.length <= 6);
  assert.equal(
    new Set(participants.map((p) => p.name)).size,
    participants.length,
  );
  const statusResponse = await page.waitForResponse(
    (response) => {
      const url = new URL(response.url());
      return (
        response.request().method() === 'GET' &&
        url.origin === scope.apiOrigin &&
        url.pathname === '/v0/amastage/follow_up_status' &&
        url.searchParams.get('code') === scope.code
      );
    },
    { timeout: 15000 },
  );
  assert.equal(statusResponse.status(), 200);
  const board = await statusResponse.json();
  assert.equal(board.canTransfer, true);
  for (const { id, name } of participants) {
    const matches = board.onAir.filter((person) => person.name === name);
    assert.equal(
      matches.length,
      1,
      'expected one on-air caller with the selected name',
    );
    assert.equal(
      matches[0].id,
      id,
      'selected name and participant ID must match',
    );
  }
  let target;
  if (typeof destination === 'string') {
    assert.ok(destination.trim().length > 0);
    target = { newRoomName: destination.trim() };
  } else {
    assert.ok(destination && typeof destination === 'object');
    assert.deepEqual(Object.keys(destination), ['roomID']);
    assert.match(destination.roomID, /^[a-f0-9]{32}$/);
    assert.ok(
      board.rooms.some((room) => room.id === destination.roomID),
      'expected destination on the organizer board',
    );
    target = { roomID: destination.roomID };
  }
  const choices = page.getByRole('group', { name: 'Callers on air' });
  for (const p of participants)
    await choices.getByRole('checkbox', { name: p.name, exact: true }).check();
  assert.equal(
    await choices.locator('input:checked').count(),
    participants.length,
  );
  const picker = page.getByRole('combobox', { name: /Destination/ });
  if ('roomID' in target) {
    await picker.selectOption(target.roomID);
  } else {
    await picker.selectOption('');
    await page.getByLabel('New room name').fill(target.newRoomName);
  }
  assert.equal(await picker.inputValue(), target.roomID ?? '');
  const participantIDs = participants.map((person) => person.id).sort();
  const response = await observeAction(
    page,
    scope,
    'follow_up_transfer',
    (body) => {
      if (
        !/^[a-zA-Z0-9_-]{16,64}$/.test(body.requestID ?? '') ||
        body.stageVersion !== board.stageVersion ||
        body.roomID !== target.roomID ||
        body.newRoomName !== target.newRoomName ||
        !Array.isArray(body.participantIDs)
      )
        return false;
      const sent = [...body.participantIDs].sort();
      return (
        sent.length === participantIDs.length &&
        sent.every((id, index) => id === participantIDs[index])
      );
    },
    () =>
      page
        .getByText('Transfer selected callers (' + participants.length + ')', {
          exact: true,
        })
        .click(),
  );
  return transferredRoom(response, {
    ...scope,
    participantIDs,
    stageVersion: board.stageVersion,
    ...target,
  });
}

async function joinFollowUp(page, scope, roomID, name, staff = false) {
  checkedPage(page, scope);
  if (staff) {
    const row = page
      .getByRole('listitem')
      .filter({ has: page.getByText(name, { exact: true }) });
    await row.getByText('Open room', { exact: true }).click();
  } else {
    await page.getByRole('heading', { name, exact: true }).waitFor();
    await page.getByText('Open private room', { exact: true }).click();
  }
  const response = await observeAction(
    page,
    scope,
    'follow_up_enter',
    (body) => body.roomID === roomID,
    () =>
      page
        .locator('sneat-meeting-room')
        .getByRole('button', { name: 'Join', exact: true })
        .click(),
  );
  return admittedRoom(response, { ...scope, roomID });
}
module.exports = { joinFollowUp, transferFromStage };
