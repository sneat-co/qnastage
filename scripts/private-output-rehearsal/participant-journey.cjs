// Operator harness for already-authenticated synthetic AskStage pages. It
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
function resultFor(page, scope, operation) {
  return page.waitForResponse(
    (response) => {
      const u = new URL(response.url());
      return (
        response.request().method() === 'POST' &&
        u.origin === scope.apiOrigin &&
        u.pathname === '/v0/askstage/' + operation
      );
    },
    { timeout: 15000 },
  );
}

async function transferFromStage(page, scope, participants, name) {
  checkedPage(page, scope);
  assert.ok(participants.length > 0 && participants.length <= 6);
  assert.equal(
    new Set(participants.map((p) => p.name)).size,
    participants.length,
  );
  const choices = page.getByRole('group', { name: 'Callers on air' });
  for (const p of participants)
    await choices.getByRole('checkbox', { name: p.name, exact: true }).check();
  assert.equal(
    await choices.locator('input:checked').count(),
    participants.length,
  );
  await page.getByRole('combobox', { name: /Destination/ }).selectOption('');
  await page.getByLabel('New room name').fill(name);
  const [response] = await Promise.all([
    resultFor(page, scope, 'follow_up_transfer'),
    page
      .getByText('Transfer selected callers (' + participants.length + ')', {
        exact: true,
      })
      .click(),
  ]);
  return transferredRoom(response, {
    ...scope,
    participantIDs: participants.map((p) => p.id),
    newRoomName: name,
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
  const [response] = await Promise.all([
    resultFor(page, scope, 'follow_up_enter'),
    page
      .locator('sneat-meeting-room')
      .getByRole('button', { name: 'Join', exact: true })
      .click(),
  ]);
  return admittedRoom(response, { ...scope, roomID });
}
module.exports = { joinFollowUp, transferFromStage };
