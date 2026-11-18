import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

// DueShowsQuery filters by show kind, then scans sweepAt in ascending order.
test('due show sweep has an ordered collection-group index', () => {
  const { indexes } = JSON.parse(readFileSync(process.env.ASKSTAGE_INDEXES_ARTIFACT, 'utf8'));
  const expected = ['kind', 'sweepAt'];
  const found = indexes.some(index => index.collectionGroup === 'shows'
    && index.queryScope === 'COLLECTION_GROUP'
    && index.fields.length === expected.length
    && index.fields.every((field, i) => field.fieldPath === expected[i] && field.order === 'ASCENDING'));
  assert.ok(found, 'Missing shows collection-group index on kind ASC, sweepAt ASC');
});
