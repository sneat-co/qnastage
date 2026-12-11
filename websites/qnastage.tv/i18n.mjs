// Translation engine for the qnastage.tv build. No dependencies.
//
// English HTML in public/ and partials/ is the one source of structure. A locale page
// is the English page with every visible string swapped for its translation from
// i18n/<locale>/*.json, where the KEY IS THE ENGLISH TEXT (gettext style), so the
// English source needs no markers. A "segment" is a run of text plus inline markup
// (<a>, <em>, <strong>, <br>, ...) between block-level tags; its translation must keep
// the same inline tags with the same attributes (order may change, <br> count may
// change). Attributes people read (alt, aria-label, title, placeholder, data-question,
// meta descriptions) and JSON-LD names, headlines, descriptions and answer text
// are keys too, and so are strings that scripts wrap in t('...').
//
// Edit English, rebuild: any changed or new string has no translation and fails the
// build; `node i18n.mjs todo` adds the new keys (empty) to each locale's files and
// drops keys no page uses any more.
import fs from 'node:fs';
import path from 'node:path';

export const SITE = 'https://askstage.tv';
// order = selector order. path: URL prefix and i18n/ folder; lang: <html lang>, hreflang.
export const LOCALES = [
  { path: '', lang: 'en', og: 'en_US', name: 'English', short: 'EN' },
  { path: 'es', lang: 'es', og: 'es_MX', name: 'Español', short: 'ES' },
  { path: 'de', lang: 'de', og: 'de_DE', name: 'Deutsch', short: 'DE' },
  { path: 'fr', lang: 'fr', og: 'fr_FR', name: 'Français', short: 'FR' },
  { path: 'pt-br', lang: 'pt-BR', og: 'pt_BR', name: 'Português (BR)', short: 'PT' },
  { path: 'ru', lang: 'ru', og: 'ru_RU', name: 'Русский', short: 'RU' },
];
// The app lives at /app/ on this origin. No locale prefix may ever be "app", and no
// rewrite ever touches /app or /app/*.
if (LOCALES.some((l) => /^app$/i.test(l.path))) throw new Error('i18n: a locale may not use the /app prefix');

const INLINE = new Set(['a', 'b', 'strong', 'em', 'i', 'small', 'span', 'br', 'wbr', 'code', 'abbr', 'sup', 'sub', 'mark', 's', 'u', 'kbd', 'q', 'time', 'cite']);
const VOID = new Set(['br', 'wbr', 'img', 'meta', 'link', 'input', 'source', 'hr', 'area', 'base', 'col', 'embed', 'param', 'track']);
// attributes whose value people read or hear
const ATTRS = ['alt', 'aria-label', 'title', 'placeholder', 'data-question', 'aria-roledescription'];
const META = new Set(['description', 'og:title', 'og:description', 'og:image:alt', 'twitter:title', 'twitter:description', 'twitter:image:alt']);
// text that stays as is in every language (product names, handles) or has no words
const KEEP = /^(?:AskStage\.TV|AskStage|CommittedMe|Sneat Co\.|@\w+|YouTube|Twitch)$/;
const hasWords = (s) => /\p{L}/u.test(s);
export const plain = (html) => html.replace(/<[^>]*>/g, '').replace(/&nbsp;/g, ' ').replace(/&[a-z]+;|&#\d+;/g, 'x').replace(/\s+/g, ' ').trim();
const translatable = (s) => hasWords(plain(s)) && !plain(s).split(' ').every((w) => KEEP.test(w) || !hasWords(w));
// <time datetime> text is never a key: the build writes the date with Intl (localDates in build.mjs)
const norm = (s) => s.replace(/\s+/g, ' ').trim().replace(/(<time\b[^>]*>)[^<]*(<\/time>)/g, '$1$2');

const TOKEN = /<!--[\s\S]*?-->|<(script|style)\b(?:[^>"']|"[^"]*"|'[^']*')*>[\s\S]*?<\/\1\s*>|<\/?[a-zA-Z][\w:-]*(?:[^>"']|"[^"]*"|'[^']*')*>|[^<]+|</g;

function tokenize(html) {
  const out = [];
  for (const m of html.matchAll(TOKEN)) {
    const raw = m[0];
    let t;
    if (raw.startsWith('<!--')) t = { kind: 'comment' };
    else if (m[1]) t = { kind: 'raw', name: m[1].toLowerCase() };
    else if (/^<\//.test(raw)) t = { kind: 'close', name: raw.slice(2).match(/^[\w:-]+/)[0].toLowerCase() };
    else if (/^<[a-zA-Z]/.test(raw)) {
      const name = raw.slice(1).match(/^[\w:-]+/)[0].toLowerCase();
      t = { kind: VOID.has(name) || /\/>$/.test(raw) ? 'void' : 'open', name };
    } else t = { kind: 'text' };
    t.raw = raw;
    out.push(t);
  }
  if (out.map((t) => t.raw).join('') !== html) throw new Error('i18n: tokenizer lost text');
  return out;
}

// Text a reader sees: text nodes only. Tags stay tokens, so this is not a
// replace that deletes `<...>`. One such pass can rebuild `<script`.
export function textContent(html) {
  return tokenize(String(html ?? '')).filter((t) => t.kind === 'text').map((t) => t.raw).join('');
}

// translate="no" (HTML standard) or data-i18n-skip (set by the build, e.g. on legal text)
const SKIP = /\s(?:translate="no"|data-i18n-skip)\b/;
const isInlineTag = (t) => (t.kind === 'open' || t.kind === 'close' || t.kind === 'void') && INLINE.has(t.name) && !SKIP.test(t.raw);

// match open/close tags inside a run: returns map index -> partner index
function pairs(run) {
  const stack = [], partner = new Map();
  run.forEach((t, i) => {
    if (t.kind === 'open') stack.push(i);
    else if (t.kind === 'close') {
      const j = stack.findLastIndex((k) => run[k].name === t.name);
      if (j >= 0) { partner.set(stack[j], i); partner.set(i, stack[j]); stack.splice(j); }
    }
  });
  return partner;
}

// split a run of text + inline tags into balanced segments with words in them
function segmentsOf(run) {
  let a = 0, b = run.length - 1;
  for (let changed = true; changed && a <= b;) {
    changed = false;
    const sub = run.slice(a, b + 1), p = pairs(sub);
    const first = run[a], last = run[b];
    const ws = (t) => t.kind === 'text' && !t.raw.trim();
    if (ws(first) || first.kind === 'void' || first.kind === 'close' || (first.kind === 'open' && !p.has(0))) { a++; changed = true; continue; }
    if (ws(last) || last.kind === 'void' || last.kind === 'open' || (last.kind === 'close' && !p.has(sub.length - 1))) { b--; changed = true; continue; }
    if (first.kind === 'open' && p.get(0) === sub.length - 1) { a++; b--; changed = true; }
  }
  if (a > b) return [];
  const sub = run.slice(a, b + 1), p = pairs(sub);
  const bad = sub.findIndex((t, i) => (t.kind === 'open' || t.kind === 'close') && !p.has(i));
  if (bad >= 0) return [...segmentsOf(sub.slice(0, bad)), ...segmentsOf(sub.slice(bad + 1))];
  const html = sub.map((t) => t.raw).join('');
  return translatable(html) ? [sub] : [];
}

// Walk a page: calls onSegment(tokens, parentName) for every text segment and
// onAttr(token) for every tag. Returns the token list (tokens may be edited in place).
function walk(html, onSegment) {
  const tokens = tokenize(html);
  const blocks = []; // open non-inline element names
  let run = [], skip = 0, skipName = '';
  const flush = () => { for (const seg of segmentsOf(run)) onSegment(seg, blocks.at(-1)?.name || '', blocks.at(-1)?.tok); run = []; };
  for (const t of tokens) {
    if (skip) { // inside translate="no"
      if (t.kind === 'open' && t.name === skipName) skip++;
      else if (t.kind === 'close' && t.name === skipName) skip--;
      continue;
    }
    if (t.kind === 'text' || isInlineTag(t)) {
      if (t.kind === 'open' && SKIP.test(t.raw)) { flush(); skip = 1; skipName = t.name; continue; }
      run.push(t);
      continue;
    }
    flush();
    if (t.kind === 'open' && SKIP.test(t.raw)) { skip = 1; skipName = t.name; continue; }
    if (t.kind === 'open') blocks.push({ name: t.name, tok: t });
    else if (t.kind === 'close') { const j = blocks.findLastIndex((b) => b.name === t.name); if (j >= 0) blocks.splice(j); }
  }
  flush();
  return tokens;
}

const attrRe = (name) => new RegExp(`(\\s${name}=")([^"]*)(")`, 'g');

// Every key a page needs, in document order: [{ key, where }]
export function keysOf(html) {
  const keys = [];
  const tokens = walk(html, (seg, parent) => keys.push({ key: norm(seg.map((t) => t.raw).join('')), where: parent }));
  for (const t of tokens) {
    if (t.kind !== 'open' && t.kind !== 'void') continue;
    if (t.name === 'meta') {
      const n = (t.raw.match(/\s(?:name|property)="([^"]*)"/) || [])[1];
      const c = (t.raw.match(/\scontent="([^"]*)"/) || [])[1];
      if (META.has(n) && c && translatable(c)) keys.push({ key: c, where: `meta ${n}` });
      continue;
    }
    for (const a of ATTRS) for (const m of t.raw.matchAll(attrRe(a))) if (translatable(m[2])) keys.push({ key: m[2], where: `@${a}` });
  }
  for (const t of tokens) if (t.kind === 'raw' && /application\/ld\+json/.test(t.raw)) {
    ldStrings(JSON.parse(t.raw.replace(/^<script[^>]*>|<\/script\s*>$/g, '')), (s) => keys.push({ key: s, where: 'json-ld' }));
  }
  return keys;
}

// strings in JSON-LD a reader sees; Organization/WebSite/ImageObject nodes are global
const LD_TEXT = new Set(['name', 'headline', 'description', 'alternativeHeadline', 'text']);
const LD_GLOBAL = new Set(['Organization', 'WebSite', 'ImageObject']);
function ldStrings(node, fn, edit) {
  if (Array.isArray(node)) return node.map((n) => ldStrings(n, fn, edit));
  if (!node || typeof node !== 'object') return node;
  if (LD_GLOBAL.has(node['@type'])) return node;
  const out = {};
  for (const [k, v] of Object.entries(node)) {
    if (typeof v === 'string' && LD_TEXT.has(k) && translatable(v)) out[k] = edit ? edit.text(v) : (fn(v), v);
    else if (typeof v === 'string' && edit && edit.url && ['url', 'item', 'mainEntityOfPage', '@id'].includes(k)) out[k] = edit.url(v);
    else if (k === 'inLanguage' && edit) out[k] = edit.lang;
    else out[k] = typeof v === 'object' ? ldStrings(v, fn, edit) : v;
  }
  return out;
}

// An SVG label sits in a figure of fixed width, so a translation longer than the English
// gets a proportionally smaller font-size (never below 70%). Cyrillic letters count a
// little wider than Latin ones.
const width = (s) => [...plain(s)].reduce((n, c) => n + (/[\u0400-\u04FF]/.test(c) ? 1.12 : /[A-ZÀ-Ý]/.test(c) ? 1.2 : 1), 0);
function fitSvgText(tok, en, tr) {
  const r = width(tr) / width(en);
  if (r <= 1.02) return;
  tok.raw = tok.raw.replace(/(\sfont-size=")([\d.]+)(")/, (_, a, size, z) => a + String(Math.round(Number(size) * Math.max(0.7, 1 / r) * 10) / 10) + z);
}

const tagList = (html) => (html.match(/<\/?[a-zA-Z][^>]*>/g) || []).filter((t) => !/^<\/?(br|wbr)\b/i.test(t)).map(norm).sort();

// Translate a page. t(key, where) returns the translation or undefined (missing).
// Returns { html, missing: [{key, where}], problems: [string] }.
export function translateHtml(html, t, { svgSlack = 1.6 } = {}) {
  const missing = [], problems = [];
  const get = (key, where) => {
    const v = t(key);
    if (v === undefined || v === '') { missing.push({ key, where }); return key; }
    return v;
  };
  const tokens = walk(html, (seg, parent, parentTok) => {
    const raw = seg.map((x) => x.raw).join('');
    const key = norm(raw);
    const v = get(key, parent);
    if (v === key) return;
    if (parent === 'text' && parentTok) fitSvgText(parentTok, key, v);
    if (tagList(v).join('|') !== tagList(key).join('|')) problems.push(`markup differs from English in ${JSON.stringify(key)} → ${JSON.stringify(v)}`);
    if ((parent === 'text' || parent === 'tspan') && plain(v).length > Math.max(plain(key).length * svgSlack, plain(key).length + 6))
      problems.push(`SVG label too long for its figure: ${JSON.stringify(key)} → ${JSON.stringify(v)}`);
    const lead = raw.match(/^\s*/)[0], trail = raw.match(/\s*$/)[0];
    seg[0].raw = lead + v + trail;
    for (const x of seg.slice(1)) x.raw = '';
  });
  for (const tok of tokens) {
    if (tok.kind !== 'open' && tok.kind !== 'void') continue;
    const fix = (v) => { if (/"/.test(v)) problems.push(`a translation used inside an attribute contains a double quote: ${v}`); return v; };
    if (tok.name === 'meta') {
      const n = (tok.raw.match(/\s(?:name|property)="([^"]*)"/) || [])[1];
      if (META.has(n)) tok.raw = tok.raw.replace(attrRe('content'), (all, a, c, z) => translatable(c) ? a + fix(get(c, `meta ${n}`)) + z : all);
      continue;
    }
    for (const a of ATTRS) tok.raw = tok.raw.replace(attrRe(a), (all, p, c, z) => translatable(c) ? p + fix(get(c, `@${a}`)) + z : all);
  }
  return { html: tokens.map((x) => x.raw).join(''), missing, problems, tokens };
}

// JSON-LD: translate reader-facing strings, localise page URLs and inLanguage
export function translateLd(html, t, url, lang) {
  return html.replace(/(<script type="application\/ld\+json">)([\s\S]*?)(<\/script>)/g, (_, a, json, z) =>
    a + JSON.stringify(ldStrings(JSON.parse(json), null, { text: (s) => t(s) ?? s, url, lang })).replace(/</g, '\\u003c') + z);
}

// Keys used by scripts: t('...') in public/assets/*.js and the analytics partial.
export function jsKeys(src) {
  return [...src.matchAll(/\bt\('((?:[^'\\]|\\.)*)'(?=\s*[,)])/g)].map((m) => m[1].replace(/\\'/g, "'").replace(/\\\\/g, '\\'));
}

// ---- tables ----------------------------------------------------------------
// i18n/<locale>/common.json: partials (nav, footer, dialog, analytics), scripts, build strings
// i18n/<locale>/<page>.json: one per page; "/" -> index, "/a/b/" -> a/b, "/404.html" -> 404
export const pageFile = (url) => url === '/' ? 'index' : url.replace(/^\//, '').replace(/\/$/, '').replace(/\.html$/, '');
export const loadTable = (dir, file) => {
  const f = path.join(dir, file + '.json');
  return fs.existsSync(f) ? JSON.parse(fs.readFileSync(f, 'utf8')) : {};
};
