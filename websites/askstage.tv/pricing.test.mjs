// Exercise the same generated rows a signed-out visitor receives.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const root = new URL('./', import.meta.url);
const read = (path) => readFileSync(new URL(path, root), 'utf8');

test('each localized price row shows the allowance for its own checkout bracket', () => {
  execFileSync(process.execPath, ['build.mjs'], { cwd: root });
  const allowances = [600, 1200, 1800, 2400, 3000, 3600];
  for (const lang of ['en', 'de', 'es', 'fr', 'pt-br', 'ru']) {
    const prefix = lang === 'en' ? '' : lang + '/';
    const units = lang === 'en' ? '{minutes} person-minutes' : JSON.parse(read('i18n/' + lang + '/common.json'))['{minutes} person-minutes'];
    const number = new Intl.NumberFormat(lang, { useGrouping: 'always' });
    for (const page of ['', 'pricing/']) {
      const html = read('dist/' + prefix + page + 'index.html');
      const table = html.match(/<table class="price-comparison"[^>]*>([\s\S]*?)<\/table>/)?.[1];
      assert.ok(table, lang + ' ' + page);
      const rows = [...table.matchAll(/<tr><th scope="row">([\s\S]*?)<\/tr>/g)];
      assert.equal(rows.length, allowances.length);
      rows.forEach((row, i) => {
        assert.ok(row[1].includes('<small class="price-allowance">' + units.replace('{minutes}', number.format(allowances[i])) + '</small>'));
        assert.match(row[1], new RegExp('href="/checkout\\?tier=' + i + '&amp;plan=single'));
      });
    }
  }
});
