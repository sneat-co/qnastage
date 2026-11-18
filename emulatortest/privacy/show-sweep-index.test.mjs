import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { isDeepStrictEqual } from 'node:util';

const policy = JSON.parse(readFileSync(new URL('../../firebase/policy.json', import.meta.url), 'utf8'));

test('AskStage declares its extension as server-only', () => {
 assert.equal(policy.serverOnlyExtension, 'askstage');
});

test('the deployed index includes the product declaration for DueShowsQuery', () => {
 const sweep = {
  collectionGroup: 'shows',
  queryScope: 'COLLECTION_GROUP',
  fields: [
   { fieldPath: 'kind', order: 'ASCENDING' },
   { fieldPath: 'sweepAt', order: 'ASCENDING' },
  ],
 };
 const declaration = policy.indexes.find(index => isDeepStrictEqual(index, sweep));
 assert.ok(declaration, 'AskStage policy must index kind ASC, sweepAt ASC on the shows collection group');
 const deployed = JSON.parse(readFileSync(process.env.ASKSTAGE_INDEXES_ARTIFACT, 'utf8'));
 assert.ok(deployed.indexes.some(index => isDeepStrictEqual(index, declaration)), 'Missing declared AskStage show sweep index from deployment');
});
