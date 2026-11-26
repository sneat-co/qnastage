// QnAStage server-only paths. Private records include the per-space module
// document, settled purchases, shows and their questions/people/followUps/voteCounts/board, and the global
// ext/qnastage coordination records except the single public show stamp. Private
// records are read and written only through the
// QnAStage backend API (Admin SDK). An unpublished show must stay invisible to
// ordinary Space members, so no client may get, list, query, create, update or
// delete these paths, whether signed out, a non-member, a Space member, the
// Space owner, or a user named in the document's own userIDs/spaceIDs.
// The control block proves the suite distinguishes: the same membership shape
// is still readable under an ordinary module (contactus).
// Set QNASTAGE_RULES_ARTIFACT to a previous ruleset to watch these tests fail.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { after, before, describe, it } from 'node:test';
import { initializeTestEnvironment, assertFails, assertSucceeds } from '@firebase/rules-unit-testing';
import { collection, collectionGroup, deleteDoc, doc, getDoc, getDocs, query, setDoc, updateDoc, where } from 'firebase/firestore';

const projectId = 'demo-qnastage';
const address = process.env.FIRESTORE_EMULATOR_HOST;
if (!address || !/^(127\.0\.0\.1|localhost):\d+$/.test(address)) {
 throw new Error('QnAStage privacy tests require an explicit loopback Firestore emulator');
}
const [host, port] = address.split(':');
const rules = readFileSync(process.env.QNASTAGE_RULES_ARTIFACT, 'utf8');

const owner = 'as-owner', member = 'as-member', listed = 'as-listed-on-doc', sharer = 'as-shares-space', outsider = 'as-outsider';
const space = 'AS_SPACE', otherSpace = 'AS_OTHER';
const ext = `spaces/${space}/ext/qnastage`;
const show = `${ext}/shows/show1`;
const scoped = [
 ext,
 `${ext}/purchases/settled-period`,
 `${ext}/askQuestions/pending`,
 `${ext}/askQuestions/approved`,
 show,
 `${show}/questions/q1`,
 `${show}/people/p1`,
 `${show}/followUps/0123456789abcdef0123456789abcdef`,
 `${show}/voteCounts/v1`,
 `${show}/board/current`,
];
// Root-level QnAStage coordination documents.
const stampPath = 'ext/qnastage/showStamps/st_0123456789abcdefghij';
const stamp = { v: 3, removedAt: 2, state: 'live', submissions: 'open' };
const global = [
 'ext/qnastage',
 'ext/qnastage/slugNamespaces/ns1',
 'ext/qnastage/slugNamespaces/askPage/claims/qnastage',
 'ext/qnastage/slugNamespaces/ns1/slugs/slug1',
];
// User-scoped namespace: QnAStage stores nothing here today, but the whole
// qnastage namespace is backend-only, even for the owning user.
const userPaths = [`users/${member}/ext/qnastage`, `users/${member}/ext/qnastage/shows/show1`];
const docPaths = [...scoped, ...global, ...userPaths];
const groupNames = ['askQuestions', 'claims', 'purchases', 'shows', 'questions', 'people', 'followUps', 'voteCounts', 'board', 'showStamps', 'slugNamespaces', 'slugs'];
// Membership-shaped fields on every record: none of them may grant a read.
const fields = { userIDs: [owner, member, listed], spaceIDs: [space], status: 'draft', secret: 'disposable' };

let env;
before(async () => {
 env = await initializeTestEnvironment({ projectId, firestore: { host, port: Number(port), rules } });
 await env.clearFirestore();
 await env.withSecurityRulesDisabled(async ctx => {
  const db = ctx.firestore();
  await setDoc(doc(db, `spaces/${space}`), { ownerUserID: owner, userIDs: [owner, member] });
  await setDoc(doc(db, `spaces/${otherSpace}`), { ownerUserID: outsider, userIDs: [outsider] });
  for (const uid of [owner, member, sharer]) await setDoc(doc(db, `users/${uid}`), { spaceIDs: [space] });
  for (const uid of [listed, outsider]) await setDoc(doc(db, `users/${uid}`), { spaceIDs: [otherSpace] });
  await setDoc(doc(db, stampPath), stamp);
  for (const path of docPaths) await setDoc(doc(db, path), fields);
  for (const state of ['pending', 'approved']) {
   await setDoc(doc(db, `${ext}/askQuestions/${state}`), {
    ...fields, authorUserId: listed, kind: 'text', text: 'A private record',
    state, consentVersion: 'ask-publication-v1',
   });
  }
  // Control fixtures: the same shape under ordinary modules.
  await setDoc(doc(db, `spaces/${space}/ext/contactus`), { title: 'contactus module' });
  await setDoc(doc(db, `spaces/${space}/ext/contactus/contacts/c1`), fields);
  await setDoc(doc(db, `spaces/${space}/ext/qnastagex/shows/near-miss`), fields);
  await setDoc(doc(db, 'ext/contactus/globalThings/g1'), fields);
  await setDoc(doc(db, `users/${member}/ext/contactus`), fields);
  await setDoc(doc(db, `users/${member}/ext/contactus/things/t1`), fields);
 });
});
after(async () => { if (env) await env.cleanup(); });

const actors = [
 ['signed-out', () => env.unauthenticatedContext().firestore()],
 ['non-member of any matching space', () => env.authenticatedContext(outsider).firestore()],
 ['space member', () => env.authenticatedContext(member).firestore()],
 ['space owner', () => env.authenticatedContext(owner).firestore()],
 ['space owner with admin claim', () => env.authenticatedContext(owner, { admin: true }).firestore()],
 ['user listed in the document userIDs only', () => env.authenticatedContext(listed).firestore()],
 ['user sharing the space through spaceIDs only', () => env.authenticatedContext(sharer).firestore()],
];

describe('only a known public show stamp can be read directly', () => {
 for (const [name, dbFor] of actors) {
  it(`${name} can get an exact public stamp and cannot get private records`, async () => {
   const db = dbFor();
   for (const path of docPaths) {
    await assertFails(getDoc(doc(db, path)));
    await assertFails(getDoc(doc(db, `${path}/missing/doc`)));
   }
   await assertFails(getDoc(doc(db, `${ext}/shows/missing-show`)));
   await assertFails(getDoc(doc(db, `${show}/questions/missing`)));
   await assertFails(getDoc(doc(db, `${show}/followUps/missing`)));
   await assertFails(getDoc(doc(db, `spaces/${space}_EMPTY/ext/qnastage`)));
   assert.deepEqual((await assertSucceeds(getDoc(doc(db, stampPath)))).data(), stamp);
   assert.equal((await assertSucceeds(getDoc(doc(db, 'ext/qnastage/showStamps/missing')))).exists(), false);
   for (const near of [stampPath + '/children/one', `${ext}/showStamps/stamp1`, 'ext/qnastage/showStamp/stamp1']) {
    await assertFails(getDoc(doc(db, near)));
   }
  });
  it(`${name} cannot list collections or run collection-group queries`, async () => {
   const db = dbFor();
   const parents = new Set([...docPaths, stampPath].map(p => p.split('/').slice(0, -1).join('/')).filter(p => p.split('/').length % 2 === 1));
   for (const parent of parents) {
    await assertFails(getDocs(collection(db, parent)));
    await assertFails(getDocs(query(collection(db, parent), where('userIDs', 'array-contains', listed))));
    await assertFails(getDocs(query(collection(db, parent), where('spaceIDs', 'array-contains', space))));
   }
   await assertFails(getDocs(collection(db, `spaces/${space}/ext`)));
   await assertFails(getDocs(collection(db, 'ext')));
   for (const group of groupNames) {
    await assertFails(getDocs(collectionGroup(db, group)));
    await assertFails(getDocs(query(collectionGroup(db, group), where('userIDs', 'array-contains', listed))));
    await assertFails(getDocs(query(collectionGroup(db, group), where('spaceIDs', 'array-contains', space))));
   }
  });
  it(`${name} cannot create, update or delete`, async () => {
   const db = dbFor();
   for (const path of [...docPaths, stampPath]) {
    await assertFails(setDoc(doc(db, `${path}/new/record`), { ...fields, forged: true }));
    await assertFails(setDoc(doc(db, path), { ...fields, forged: true }));
    await assertFails(updateDoc(doc(db, path), { forged: true }));
    await assertFails(deleteDoc(doc(db, path)));
   }
   await assertFails(setDoc(doc(db, `${show}/followUps/fedcba9876543210fedcba9876543210`), { ...fields, open: true, members: { [member]: { staff: true } } }));
   await assertFails(setDoc(doc(db, `${ext}/purchases/brand-new`), { ...fields, payerUserID: owner }));
   await assertFails(setDoc(doc(db, `${ext}/askQuestions/brand-new`), { state: 'approved' }));
   await assertFails(setDoc(doc(db, `${ext}/shows/brand-new`), { userIDs: [member], spaceIDs: [space] }));
   await assertFails(setDoc(doc(db, 'ext/qnastage/showStamps/brand-new'), { userIDs: [member] }));
  });
 }
});

describe('users/{user}/ext/qnastage is server-only for its own user too', () => {
 const readers = [['owning user', member], ['user listed in the document userIDs', listed], ['user sharing the space through spaceIDs', sharer]];
 for (const [name, uid] of readers) {
  it(`${name} cannot get or list users/{user}/ext/qnastage or a descendant`, async () => {
   const db = env.authenticatedContext(uid).firestore();
   for (const path of userPaths) await assertFails(getDoc(doc(db, path)));
   await assertFails(getDoc(doc(db, `users/${member}/ext/qnastage/shows/missing`)));
   await assertFails(getDocs(collection(db, `users/${member}/ext/qnastage/shows`)));
   await assertFails(getDocs(query(collection(db, `users/${member}/ext/qnastage/shows`), where('userIDs', 'array-contains', uid))));
  });
 }
 it('control: another module under users/{user}/ext stays readable by its user, listed and sharing users', async () => {
  for (const uid of [member, listed, sharer]) {
   const db = env.authenticatedContext(uid).firestore();
   await assertSucceeds(getDoc(doc(db, `users/${member}/ext/contactus`)));
   await assertSucceeds(getDoc(doc(db, `users/${member}/ext/contactus/things/t1`)));
  }
  await assertSucceeds(getDocs(collection(env.authenticatedContext(member).firestore(), `users/${member}/ext/contactus/things`)));
  await assertFails(getDoc(doc(env.authenticatedContext(outsider).firestore(), `users/${member}/ext/contactus/things/t1`)));
 });
});

describe('control: ordinary modules keep their reads', () => {
 it('the same membership shape stays readable under contactus and a prefix near-miss', async () => {
  for (const uid of [owner, member]) {
   const db = env.authenticatedContext(uid).firestore();
   await assertSucceeds(getDoc(doc(db, `spaces/${space}/ext/contactus`)));
   await assertSucceeds(getDoc(doc(db, `spaces/${space}/ext/contactus/contacts/c1`)));
   await assertSucceeds(getDocs(collection(db, `spaces/${space}/ext/contactus/contacts`)));
   await assertSucceeds(getDoc(doc(db, `spaces/${space}/ext/qnastagex/shows/near-miss`)));
   await assertFails(setDoc(doc(db, `spaces/${space}/ext/contactus/contacts/new`), { title: 'forged' }));
  }
  await assertSucceeds(getDoc(doc(env.authenticatedContext(listed).firestore(), `spaces/${space}/ext/contactus/contacts/c1`)));
  await assertSucceeds(getDoc(doc(env.authenticatedContext(listed).firestore(), 'ext/contactus/globalThings/g1')));
  await assertFails(getDoc(doc(env.unauthenticatedContext().firestore(), 'ext/contactus/globalThings/g1')));
  await assertFails(getDoc(doc(env.authenticatedContext(outsider).firestore(), `spaces/${space}/ext/contactus/contacts/c1`)));
 });
});
