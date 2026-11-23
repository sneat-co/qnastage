import {
  isReferralCode,
  readReferralCodes,
  clearReferralCodes,
  REFERRAL_CODE_MAX_AGE_DAYS,
} from '@sneat/auth-core';

type Observation = ReturnType<typeof readReferralCodes>[number];
type Pending = Observation & { owner: string };

const key = 'amastage.referrals.pending';
const maxOwners = 10;
const codesPerOwner = 10;
const same = (a: Observation, b: Observation) =>
  a.code === b.code && a.at === b.at && a.source === b.source;
function read(storage: Storage): Pending[] {
  const rows: unknown = JSON.parse(storage.getItem(key) ?? '[]');
  if (
    !Array.isArray(rows) ||
    rows.length > maxOwners * codesPerOwner ||
    rows.some(
      (row) =>
        !row ||
        !isReferralCode(row.code) ||
        !/^[a-f0-9]{64}$/.test(row.owner) ||
        !Number.isFinite(Date.parse(row.at)) ||
        (row.source !== undefined && !/^[a-z0-9_-]{1,32}$/.test(row.source)),
    )
  )
    throw new Error('Invalid pending referral observations');
  return rows.filter(
    (row) =>
      Date.parse(row.at) >= Date.now() - REFERRAL_CODE_MAX_AGE_DAYS * 86400000,
  );
}
function save(s: Storage, rows: Pending[]) {
  if (rows.length) s.setItem(key, JSON.stringify(rows));
  else s.removeItem(key);
}
export async function referralOwner(uid: string): Promise<string> {
  const digest = await crypto.subtle.digest(
    'SHA-256',
    new TextEncoder().encode('amastage/referral/' + uid),
  );
  return Array.from(new Uint8Array(digest), (b) =>
    b.toString(16).padStart(2, '0'),
  ).join('');
}

// All reads and writes, including capturing the landing URL, run under the
// same origin-wide Web Lock. Write the owner before removing signed-out hints:
// another tab can recover safely even if the first tab closes between writes.
export function claimReferralHints(
  storage: Storage,
  owner: string,
): Observation[] {
  const hints = readReferralCodes();
  let pending: Pending[];
  try {
    pending = read(storage);
    for (const hint of hints) {
      if (pending.some((row) => same(row, hint))) continue;
      const owned = pending.filter((row) => row.owner === owner);
      if (
        !owned.length &&
        new Set(pending.map((row) => row.owner)).size >= maxOwners
      )
        continue;
      // A genuine repeat of the same code replaces the earlier pending
      // device observation. The server preserves its first account date.
      const old =
        owned.find((row) => row.code === hint.code) ??
        (owned.length >= codesPerOwner ? owned[0] : undefined);
      if (old) pending.splice(pending.indexOf(old), 1);
      pending.push({ ...hint, owner });
    }
    save(storage, pending);
  } finally {
    // A failed local claim must never leave this account’s submitted hints
    // available for the next signed-in person on this browser.
    if (hints.length) clearReferralCodes();
  }
  return pending
    .filter((row) => row.owner === owner)
    .map(({ code, at, source }) => ({
      code,
      at,
      ...(source ? { source } : {}),
    }));
}
export function acknowledgeReferralHints(
  storage: Storage,
  owner: string,
  codes: readonly Observation[],
) {
  save(
    storage,
    read(storage).filter(
      (row) => row.owner !== owner || !codes.some((c) => same(row, c)),
    ),
  );
}
