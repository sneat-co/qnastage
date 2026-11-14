// Build: copy public/ to dist/, then expand <!--@include name--> (partials/name.html)
// and <!--@prices--> / {{bands}} (prices.json) at build time. No dependencies.
import fs from 'node:fs';
import path from 'node:path';

const read = (f) => fs.readFileSync(f, 'utf8');
const bands = JSON.parse(read('prices.json'));
const priceList = '<dl class="price-list">' + bands.map((b, i) =>
  `<div class="price-row"><dt><small>${String(i + 1).padStart(2, '0')}</small>${b.label}</dt><dd>€${b.price}<span>/ show</span></dd></div>`).join('') + '</dl>';
const llmsBands = bands.map((b) => `${b.label.replace(/–/g, '-').replace(/^Up/, 'up')} €${b.price}`).join('; ');

fs.rmSync('dist', { recursive: true, force: true });
fs.cpSync('public', 'dist', { recursive: true });

const walk = (d) => fs.readdirSync(d, { withFileTypes: true }).flatMap((e) =>
  e.isDirectory() ? walk(path.join(d, e.name)) : [path.join(d, e.name)]);

for (const f of walk('dist')) {
  if (!/\.(html|txt)$/.test(f)) continue;
  const url = '/' + path.relative('dist', f).replace(/index\.html$/, '');
  const out = read(f)
    .replace(/<!--@include (\w+)-->/g, (_, name) => {
      const html = read(`partials/${name}.html`).replace(/\n$/, '');
      // mark the nav link to the current page
      return name === 'nav' ? html.replace(`<a href="${url}">`, `<a href="${url}" aria-current="page">`) : html;
    })
    .replace('<!--@prices-->', () => priceList)
    .replace('{{bands}}', () => llmsBands);
  fs.writeFileSync(f, out);
}
