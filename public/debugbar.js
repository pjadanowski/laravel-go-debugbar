/*!
 * laravel-go-debugbar toolbar.
 * Plain ES2020, no dependencies, no build step. Everything lives under
 * #lgdb-root; the only global is window.LaravelGoDebugbar.
 */
(function () {
  'use strict';

  if (window.LaravelGoDebugbar && window.LaravelGoDebugbar.__loaded) return;

  var ROOT_ID = 'lgdb-root';
  var LS_KEY = 'laravel-go-debugbar:v1';
  var VERSION = '0.2.0';
  var MAX_ENTRIES = 60;
  var MAX_CACHED = 40;
  var SLOW_QUERY_MS = 50;

  var TABS = [
    { id: 'request', label: 'Request', icon: 'request' },
    { id: 'timeline', label: 'Timeline', icon: 'timeline' },
    { id: 'queries', label: 'Queries', icon: 'database' },
    { id: 'logs', label: 'Logs', icon: 'logs' },
    { id: 'errors', label: 'Errors', icon: 'alert' },
    { id: 'inertia', label: 'Inertia', icon: 'inertia' },
    { id: 'session', label: 'Session', icon: 'key' },
    { id: 'user', label: 'User', icon: 'user' },
    { id: 'runtime', label: 'Runtime', icon: 'cpu' },
    { id: 'history', label: 'History', icon: 'history' },
  ];

  var KINDS = ['request', 'boot', 'middleware', 'routing', 'handler', 'render', 'response',
    'db', 'cache', 'http', 'redis', 'mail', 'queue', 'view', 'other'];
  // Request phases, in the order the summary lane lists them. "debugbar" is
  // the pseudo-phase for a kind "other" span named "debugbar" (our overhead).
  var PHASES = ['middleware', 'routing', 'handler', 'render', 'response', 'debugbar'];
  var THEMES = [
    { id: 'light', label: 'Light', icon: 'sun', title: 'Light theme for the whole toolbar' },
    { id: 'dark', label: 'Dark', icon: 'moon', title: 'Dark theme for the whole toolbar' },
    { id: 'auto', label: 'System', icon: 'monitor', title: 'Follow the system (prefers-color-scheme) and the page\'s own dark mode (html.dark)' },
  ];

  // ---------------------------------------------------------------- helpers

  function report(e) {
    try { console.warn('[debugbar]', e); } catch (_) { /* ignore */ }
  }

  function safe(fn) {
    return function () {
      try { return fn.apply(this, arguments); } catch (e) { report(e); }
    };
  }

  function isObj(v) { return v !== null && typeof v === 'object' && !Array.isArray(v); }
  function obj(v) { return isObj(v) ? v : {}; }
  function arr(v) { return Array.isArray(v) ? v : []; }
  function str(v) { return v == null ? '' : String(v); }
  function num(v) { return typeof v === 'number' && isFinite(v) ? v : null; }

  function append(el, kids) {
    for (var i = 0; i < kids.length; i++) {
      var c = kids[i];
      if (c == null || c === false) continue;
      if (Array.isArray(c)) append(el, c);
      else el.appendChild(c instanceof Node ? c : document.createTextNode(String(c)));
    }
    return el;
  }

  // h('div', {class: 'x', text: 'escaped', onclick: fn}, child, ...): every
  // string ends up in textContent or a text node, never in innerHTML.
  function h(tag, props) {
    var el = document.createElement(tag);
    if (props) {
      for (var k in props) {
        var v = props[k];
        if (v == null || v === false) continue;
        if (k === 'class') el.className = v;
        else if (k === 'text') el.textContent = String(v);
        else if (k.slice(0, 2) === 'on') el.addEventListener(k.slice(2), safe(v));
        else el.setAttribute(k, v === true ? '' : String(v));
      }
    }
    return append(el, Array.prototype.slice.call(arguments, 2));
  }

  var SVG_NS = 'http://www.w3.org/2000/svg';
  var ICONS = {
    chevron: ['M4 6l4 4 4-4'],
    close: ['M4 4l8 8', 'M12 4l-8 8'],
    minimize: ['M3 12h10'],
    theme: ['M8 2.5a5.5 5.5 0 1 0 0 11a5.5 5.5 0 1 0 0-11z', 'M8 2.5v11'],
    refresh: ['M13 8a5 5 0 1 1-1.5-3.6', 'M13 2.5V5h-2.5'],
    trash: ['M3 4.5h10', 'M6.5 4.5V3h3v1.5', 'M4.5 4.5l.7 8.5h5.6l.7-8.5'],
    copy: ['M5.5 5.5h7v7h-7z', 'M3.5 10.5v-7h7'],
    clock: ['M8 2.5a5.5 5.5 0 1 0 0 11a5.5 5.5 0 1 0 0-11z', 'M8 5v3.2l2 1.3'],
    memory: ['M3 5h10v6H3z', 'M5.5 5v6', 'M8 5v6', 'M10.5 5v6'],
    route: ['M4 12.5V8a3 3 0 0 1 3-3h5', 'M10 3l2 2-2 2'],
    search: ['M7 3a4 4 0 1 0 0 8a4 4 0 1 0 0-8z', 'M10 10l3 3'],
    request: ['M3 5.5h9.5', 'M10 3l2.5 2.5L10 8', 'M13 10.5H3.5', 'M6 8l-2.5 2.5L6 13'],
    timeline: ['M2.5 4h6', 'M5.5 8h8', 'M3.5 12h5'],
    database: ['M3 4c0-1.1 2.2-2 5-2s5 .9 5 2-2.2 2-5 2-5-.9-5-2z', 'M3 4v8c0 1.1 2.2 2 5 2s5-.9 5-2V4', 'M3 8c0 1.1 2.2 2 5 2s5-.9 5-2'],
    logs: ['M6 4h7.5', 'M6 8h7.5', 'M6 12h7.5', 'M2.5 4h.6', 'M2.5 8h.6', 'M2.5 12h.6'],
    alert: ['M8 2.3l6 10.7H2z', 'M8 6.6v2.9', 'M8 11.3v.1'],
    inertia: ['M3 4l4 4-4 4', 'M8.5 4l4 4-4 4'],
    key: ['M10.5 2.5a3 3 0 1 0 0 6a3 3 0 1 0 0-6z', 'M8.4 7.6L2.5 13.5', 'M4.3 11.7l1.6 1.6', 'M6 10l1.3 1.3'],
    user: ['M8 2.5a2.75 2.75 0 1 0 0 5.5a2.75 2.75 0 1 0 0-5.5z', 'M2.8 13.5c.6-2.4 2.7-4 5.2-4s4.6 1.6 5.2 4'],
    cpu: ['M4.5 4.5h7v7h-7z', 'M6.8 6.8h2.4v2.4H6.8z', 'M6.5 2v2.5', 'M9.5 2v2.5', 'M6.5 11.5V14', 'M9.5 11.5V14', 'M2 6.5h2.5', 'M2 9.5h2.5', 'M11.5 6.5H14', 'M11.5 9.5H14'],
    history: ['M2.8 8a5.2 5.2 0 1 0 1.5-3.7', 'M2.5 2.3v2.7h2.7', 'M8 5.2V8l2 1.3'],
    sun: ['M8 5.2a2.8 2.8 0 1 0 0 5.6a2.8 2.8 0 1 0 0-5.6z', 'M8 1.5v1.3', 'M8 13.2v1.3', 'M1.5 8h1.3', 'M13.2 8h1.3', 'M3.4 3.4l.9.9', 'M11.7 11.7l.9.9', 'M3.4 12.6l.9-.9', 'M11.7 4.3l.9-.9'],
    moon: ['M13 9.6A5.5 5.5 0 0 1 6.4 3a5.5 5.5 0 1 0 6.6 6.6z'],
    monitor: ['M2 3h12v8H2z', 'M6 14h4', 'M8 11v3'],
    gear: ['M8 5.8a2.2 2.2 0 1 0 0 4.4a2.2 2.2 0 1 0 0-4.4z', 'M8 1.8v1.6', 'M8 12.6v1.6', 'M1.8 8h1.6', 'M12.6 8h1.6', 'M3.6 3.6l1.15 1.15', 'M11.25 11.25l1.15 1.15', 'M3.6 12.4l1.15-1.15', 'M11.25 4.75l1.15-1.15'],
    power: ['M8 2v5', 'M4.6 4.2a5 5 0 1 0 6.8 0'],
  };

  function icon(name, cls) {
    var svg = document.createElementNS(SVG_NS, 'svg');
    svg.setAttribute('viewBox', '0 0 16 16');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('class', 'lgdb-icon' + (cls ? ' ' + cls : ''));
    (ICONS[name] || []).forEach(function (d) {
      var p = document.createElementNS(SVG_NS, 'path');
      p.setAttribute('d', d);
      svg.appendChild(p);
    });
    return svg;
  }

  function logo() {
    var svg = document.createElementNS(SVG_NS, 'svg');
    svg.setAttribute('viewBox', '0 0 20 20');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('class', 'lgdb-logo-svg');
    var parts = [
      ['rect', { x: 1, y: 1, width: 18, height: 18, rx: 5, class: 'lgdb-logo-bg' }],
      ['rect', { x: 4.5, y: 5, width: 7, height: 2.2, rx: 1.1, class: 'lgdb-logo-a' }],
      ['rect', { x: 7.5, y: 8.9, width: 8, height: 2.2, rx: 1.1, class: 'lgdb-logo-b' }],
      ['rect', { x: 5.5, y: 12.8, width: 5, height: 2.2, rx: 1.1, class: 'lgdb-logo-c' }],
    ];
    parts.forEach(function (p) {
      var el = document.createElementNS(SVG_NS, p[0]);
      for (var k in p[1]) el.setAttribute(k, String(p[1][k]));
      svg.appendChild(el);
    });
    return svg;
  }

  function pad(n, w) { n = String(n); while (n.length < (w || 2)) n = '0' + n; return n; }

  function fmtMs(v) {
    v = num(v);
    if (v == null) return '–';
    if (v === 0) return '0ms';
    if (v < 1) return v.toFixed(2) + 'ms';
    if (v < 100) return v.toFixed(1) + 'ms';
    if (v < 1000) return Math.round(v) + 'ms';
    return (v / 1000).toFixed(2) + 's';
  }

  function fmtBytes(b) {
    b = num(b);
    if (b == null) return '–';
    var neg = b < 0;
    b = Math.abs(b);
    var u = ['B', 'KB', 'MB', 'GB'];
    var i = 0;
    while (b >= 1024 && i < u.length - 1) { b /= 1024; i++; }
    return (neg ? '-' : '') + (i === 0 ? b : b.toFixed(b < 10 ? 2 : 1)) + ' ' + u[i];
  }

  function parseDate(iso) {
    if (!iso) return null;
    var d = new Date(iso);
    return isNaN(d.getTime()) ? null : d;
  }

  function fmtClock(iso) {
    var d = iso instanceof Date ? iso : parseDate(iso);
    if (!d) return '';
    return pad(d.getHours()) + ':' + pad(d.getMinutes()) + ':' + pad(d.getSeconds()) + '.' + pad(d.getMilliseconds(), 3);
  }

  function fmtAgo(iso) {
    var d = iso instanceof Date ? iso : parseDate(iso);
    if (!d) return '';
    var s = Math.round((Date.now() - d.getTime()) / 1000);
    if (s < 5) return 'just now';
    if (s < 60) return s + 's ago';
    if (s < 3600) return Math.floor(s / 60) + 'm ago';
    if (s < 86400) return Math.floor(s / 3600) + 'h ago';
    return d.toLocaleDateString();
  }

  function pathOf(url) {
    try {
      var u = new URL(url, location.href);
      return u.origin === location.origin ? u.pathname + u.search : u.href;
    } catch (_) { return str(url); }
  }

  function statusClass(s) {
    s = num(s);
    if (s == null || s === 0) return 'muted';
    if (s >= 500) return 'err';
    if (s >= 400) return 'warn';
    if (s >= 300) return 'redir';
    return 'ok';
  }

  function jsonStr(v, indent) {
    try {
      var s = JSON.stringify(v, null, indent);
      return s === undefined ? String(v) : s;
    } catch (_) { return String(v); }
  }

  function scalarText(v) {
    if (v == null) return 'null';
    if (typeof v === 'string') return v;
    if (typeof v === 'object') return jsonStr(v);
    return String(v);
  }

  function copyText(text, btn) {
    var done = function () {
      if (!btn) return;
      btn.classList.add('lgdb-copied');
      var old = btn.getAttribute('data-label');
      if (old != null) btn.lastChild.textContent = 'Copied';
      setTimeout(function () {
        btn.classList.remove('lgdb-copied');
        if (old != null) btn.lastChild.textContent = old;
      }, 1200);
    };
    var fallback = function () {
      try {
        var ta = h('textarea', { class: 'lgdb-offscreen', readonly: true });
        ta.value = text;
        root.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        ta.remove();
        done();
      } catch (e) { report(e); }
    };
    try {
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(done, fallback);
      } else fallback();
    } catch (_) { fallback(); }
  }

  function copyButton(getText, label) {
    var btn = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-ghost lgdb-copy', title: 'Copy to clipboard', 'data-label': label || null },
      icon('copy'), label ? h('span', { text: label }) : null);
    btn.addEventListener('click', safe(function (e) {
      e.stopPropagation();
      copyText(typeof getText === 'function' ? getText() : String(getText), btn);
    }));
    return btn;
  }

  // Highlights occurrences of q (lower-case) inside text.
  function marked(text, q) {
    text = str(text);
    if (!q) return document.createTextNode(text);
    var frag = document.createDocumentFragment();
    var low = text.toLowerCase();
    var pos = 0;
    var i;
    while ((i = low.indexOf(q, pos)) !== -1 && q) {
      if (i > pos) frag.appendChild(document.createTextNode(text.slice(pos, i)));
      frag.appendChild(h('mark', { class: 'lgdb-mark', text: text.slice(i, i + q.length) }));
      pos = i + q.length;
    }
    if (pos < text.length) frag.appendChild(document.createTextNode(text.slice(pos)));
    return frag;
  }

  // ------------------------------------------------------------------- SQL

  var SQL_KW = new Set(('select from where and or not in is null as on join left right inner outer cross full ' +
    'using group by order having limit offset insert into values update set delete distinct union all exists ' +
    'between like ilike case when then else end asc desc returning with create table alter drop index primary ' +
    'key foreign references default if replace ignore duplicate lock for share nowait skip locked true false ' +
    'begin commit rollback savepoint release interval natural lateral recursive window over partition rows ' +
    'range unbounded preceding following current row collate escape any some cast').split(' '));
  var SQL_FN = new Set('count sum avg min max coalesce ifnull nullif lower upper now concat json_extract date substr length round greatest least exists'.split(' '));

  var SQL_TOKEN = /('(?:[^'\\]|\\.|'')*'|"(?:[^"\\]|\\.)*"|`[^`]*`|\$\d+|\?|\b\d+(?:\.\d+)?\b|[A-Za-z_][A-Za-z0-9_]*|\s+|[^\sA-Za-z0-9_'"`?$]+|.)/g;

  function sqlNode(sql) {
    var code = h('code', { class: 'lgdb-sql' });
    var plain = '';
    var flush = function () {
      if (plain) { code.appendChild(document.createTextNode(plain)); plain = ''; }
    };
    var tok = str(sql).match(SQL_TOKEN) || [];
    for (var i = 0; i < tok.length; i++) {
      var t = tok[i];
      var c = t.charAt(0);
      var cls = null;
      if (c === "'") cls = 'str';
      else if (c === '`' || c === '"') cls = 'ident';
      else if (t === '?' || (c === '$' && t.length > 1)) cls = 'ph';
      else if (/^\d/.test(t)) cls = 'num';
      else if (/^[A-Za-z_]/.test(t)) {
        var low = t.toLowerCase();
        if (SQL_KW.has(low)) cls = 'kw';
        else if (SQL_FN.has(low) && tok[i + 1] === '(') cls = 'fn';
      }
      if (cls) { flush(); code.appendChild(h('span', { class: 'lgdb-sql-' + cls, text: t })); }
      else plain += t;
    }
    flush();
    return code;
  }

  function sqlLiteral(v) {
    if (v == null) return 'NULL';
    if (typeof v === 'boolean') return v ? 'TRUE' : 'FALSE';
    if (typeof v === 'number') return String(v);
    if (typeof v === 'object') v = jsonStr(v);
    return "'" + String(v).replace(/'/g, "''") + "'";
  }

  // Replaces ? (in order) and $n placeholders, skipping quoted strings and
  // identifiers. Returns the SQL unchanged when bindings are unknown.
  function interpolate(sql, bindings) {
    sql = str(sql);
    if (!Array.isArray(bindings) || !bindings.length) return sql;
    var i = 0;
    return sql.replace(/('(?:[^'\\]|\\.|'')*'|"(?:[^"\\]|\\.)*"|`[^`]*`)|\$(\d+)|\?/g, function (m, quoted, n) {
      if (quoted) return m;
      if (n) {
        var k = parseInt(n, 10) - 1;
        return k >= 0 && k < bindings.length ? sqlLiteral(bindings[k]) : m;
      }
      return i < bindings.length ? sqlLiteral(bindings[i++]) : m;
    });
  }

  function sqlShape(sql) {
    return str(sql)
      .replace(/'(?:[^'\\]|\\.|'')*'/g, '?')
      .replace(/\$\d+/g, '?')
      .replace(/\b\d+(?:\.\d+)?\b/g, '?')
      .replace(/\(\s*\?(?:\s*,\s*\?)*\s*\)/g, '(?)')
      .replace(/\s+/g, ' ')
      .trim()
      .toLowerCase();
  }

  // ------------------------------------------------------------- JSON tree

  // Builds a lazily expanded tree. opts: {expand: depth, search: string}.
  function jsonTree(data, opts) {
    opts = opts || {};
    var q = str(opts.search).trim().toLowerCase();
    var expandDepth = opts.expand == null ? 1 : opts.expand;
    var budget = { left: opts.budget || 4000 };
    var hits = null;      // paths whose subtree contains a match
    var selfHits = null;  // paths whose key or value matches
    var scanned = 0;

    function scan(v, path, key) {
      if (++scanned > 200000) return false;
      var self = key != null && String(key).toLowerCase().indexOf(q) !== -1;
      var any = false;
      if (v !== null && typeof v === 'object') {
        var keys = Object.keys(v);
        for (var i = 0; i < keys.length; i++) {
          var k = Array.isArray(v) ? i : keys[i];
          if (scan(v[keys[i]], childPath(path, k, Array.isArray(v)), Array.isArray(v) ? null : k)) any = true;
        }
      } else if (scalarText(v).toLowerCase().indexOf(q) !== -1) self = true;
      if (self) selfHits.add(path);
      if (self || any) hits.add(path);
      return self || any;
    }

    if (q) { hits = new Set(); selfHits = new Set(); scan(data, '$', null); }

    var tree = h('div', { class: 'lgdb-tree' });
    if (q && !hits.has('$')) {
      tree.appendChild(h('div', { class: 'lgdb-empty-inline', text: 'No match for "' + opts.search + '".' }));
      return tree;
    }
    tree.appendChild(node(null, data, '$', 0, false));
    return tree;

    function childPath(path, k, isArr) {
      return isArr ? path + '[' + k + ']' : path + (/^[A-Za-z_$][\w$]*$/.test(k) ? '.' + k : '[' + JSON.stringify(k) + ']');
    }

    function scalar(v) {
      var t = v === null ? 'null' : typeof v;
      var text = t === 'string' ? JSON.stringify(v) : String(v);
      var el = h('span', { class: 'lgdb-jv lgdb-jv-' + t });
      if (t === 'string' && text.length > 400) {
        var full = text;
        el.appendChild(marked(text.slice(0, 400), q));
        var more = h('button', { type: 'button', class: 'lgdb-more', text: '… +' + (full.length - 400) + ' chars' });
        more.addEventListener('click', safe(function (e) {
          e.stopPropagation();
          el.textContent = '';
          el.appendChild(marked(full, q));
        }));
        el.appendChild(more);
      } else el.appendChild(marked(text, q));
      return el;
    }

    function keyEl(key, isIndex) {
      if (key == null) return null;
      return [h('span', { class: isIndex ? 'lgdb-jk lgdb-jk-idx' : 'lgdb-jk' }, marked(String(key), isIndex ? '' : q)), h('span', { class: 'lgdb-jp', text: ':' })];
    }

    function node(key, v, path, depth, isIndex) {
      budget.left--;
      if (v === null || typeof v !== 'object') {
        return h('div', { class: 'lgdb-tn', title: path }, keyEl(key, isIndex), scalar(v));
      }
      var isArr = Array.isArray(v);
      var keys = Object.keys(v);
      var forcedAll = !q || selfHits.has(path);
      // While searching, open every branch that leads to a deeper match.
      var open = depth < expandDepth;
      if (q && keys.some(function (k, i) { return hits.has(childPath(path, isArr ? i : k, isArr)); })) open = true;

      var wrap = h('div', { class: 'lgdb-tn lgdb-tn-branch' });
      var toggle = h('button', { type: 'button', class: 'lgdb-tt', 'aria-expanded': open ? 'true' : 'false', title: path });
      var preview = h('span', { class: 'lgdb-jprev', text: isArr ? '[…]' : '{…}' });
      if (!keys.length) preview.textContent = isArr ? '[]' : '{}';
      var hint = h('span', { class: 'lgdb-jhint', text: isArr ? (keys.length === 1 ? '1 item' : keys.length + ' items') : (keys.length === 1 ? '1 key' : keys.length + ' keys') });
      append(toggle, [keys.length ? h('span', { class: 'lgdb-caret' }) : h('span', { class: 'lgdb-caret-none' }), keyEl(key, isIndex), preview, keys.length ? hint : null]);
      wrap.appendChild(toggle);
      var kids = null;
      var shown = 0;

      function renderMore(container) {
        var LIMIT = 100;
        var end = Math.min(keys.length, shown + LIMIT);
        for (; shown < end; shown++) {
          var k = keys[shown];
          var ck = isArr ? shown : k;
          var cp = childPath(path, ck, isArr);
          if (!forcedAll && !hits.has(cp)) continue;
          if (budget.left <= 0) {
            container.appendChild(h('div', { class: 'lgdb-empty-inline', text: '… output truncated, narrow the search' }));
            shown = keys.length;
            return;
          }
          container.appendChild(node(ck, v[k], cp, depth + 1, isArr));
        }
        if (shown < keys.length) {
          var btn = h('button', { type: 'button', class: 'lgdb-more', text: 'show ' + Math.min(LIMIT, keys.length - shown) + ' more of ' + (keys.length - shown) });
          btn.addEventListener('click', safe(function () { btn.remove(); renderMore(container); }));
          container.appendChild(btn);
        }
      }

      function setOpen(o) {
        open = o;
        toggle.setAttribute('aria-expanded', o ? 'true' : 'false');
        if (o && !kids) {
          kids = h('div', { class: 'lgdb-tkids' });
          renderMore(kids);
          wrap.appendChild(kids);
        }
        if (kids) kids.hidden = !o;
      }

      if (keys.length) {
        toggle.addEventListener('click', safe(function () { setOpen(!open); }));
        if (open) setOpen(true);
      }
      return wrap;
    }
  }

  // ------------------------------------------------------------------ state

  var script = document.currentScript ||
    document.querySelector('script[data-base][src*="debugbar"]') ||
    document.querySelector('script[src*="/vendor/debugbar/debugbar.js"]');
  var cfg = {
    id: script ? str(script.getAttribute('data-id')) : '',
    base: (script && script.getAttribute('data-base')) || '/_debugbar',
  };
  cfg.base = cfg.base.replace(/\/+$/, '');

  var defaults = { open: false, tab: 'request', height: 340, collapsed: false, theme: 'auto' };
  var st = (function () {
    try {
      var saved = JSON.parse(localStorage.getItem(LS_KEY) || '{}');
      return Object.assign({}, defaults, isObj(saved) ? saved : {});
    } catch (_) { return Object.assign({}, defaults); }
  })();
  if (!TABS.some(function (t) { return t.id === st.tab; })) st.tab = 'request';
  st.height = num(st.height) || defaults.height;

  function persist() {
    try {
      localStorage.setItem(LS_KEY, JSON.stringify({ open: st.open, tab: st.tab, height: st.height, collapsed: st.collapsed, theme: st.theme }));
    } catch (_) { /* private mode, quota */ }
  }

  var ui = {
    querySearch: '', queryFilter: 'all', querySort: 'order', queryOpen: new Set(),
    logSearch: '', logLevels: new Set(),
    propsSearch: '', propsExpand: 1,
    historyAuto: false, historyRows: null, historyErr: '', historyLoading: false, historyClearArm: false,
    switcherOpen: false, settingsOpen: false, tlCollapsed: new Set(), tlExpanded: new Set(),
  };

  var entries = []; // request switcher: newest last
  var shownId = '';
  var records = new Map(); // id -> {state, rec, err, promise}

  // ------------------------------------------------------------------- API

  var origFetch = window.fetch ? window.fetch.bind(window) : null;

  function apiFetch(path, init) {
    if (!origFetch) return Promise.reject(new Error('fetch unavailable'));
    init = Object.assign({ credentials: 'same-origin', cache: 'no-store', headers: { Accept: 'application/json' } }, init || {});
    var ctrl = typeof AbortController === 'function' ? new AbortController() : null;
    var timer = null;
    if (ctrl) {
      init.signal = ctrl.signal;
      timer = setTimeout(function () { ctrl.abort(); }, 20000);
    }
    return origFetch(cfg.base + path, init).finally(function () { if (timer) clearTimeout(timer); });
  }

  function loadRecord(id) {
    var e = records.get(id);
    if (e && (e.state === 'loading' || e.state === 'ok' || e.state === 'missing')) return e.promise;
    e = { state: 'loading', rec: null, err: '' };
    records.set(id, e);
    e.promise = apiFetch('/requests/' + encodeURIComponent(id))
      .then(function (res) {
        if (res.status === 404) { e.state = 'missing'; return e; }
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.json().then(function (data) {
          e.rec = normRecord(data, id);
          e.state = 'ok';
          updateEntryFromRecord(e.rec);
          return e;
        });
      })
      .catch(function (err) {
        e.state = 'error';
        e.err = err && err.name === 'AbortError' ? 'The debugbar API did not answer in time.' : str(err && err.message || err);
        return e;
      });
    trimCache();
    return e.promise;
  }

  function trimCache() {
    if (records.size <= MAX_CACHED) return;
    var keep = new Set(entries.map(function (x) { return x.id; }));
    keep.add(shownId);
    records.forEach(function (_, id) {
      if (records.size > MAX_CACHED && !keep.has(id)) records.delete(id);
    });
  }

  function normRecord(r, id) {
    r = obj(r);
    var o = Object.assign({}, r);
    o.id = str(r.id || id);
    o.method = str(r.method || 'GET').toUpperCase();
    o.path = str(r.path);
    o.request = obj(r.request);
    o.response = obj(r.response);
    // The Summary's "route" is a string; the Record's is an object.
    if (isObj(r.route)) o.route = r.route;
    else o.route = { name: str(r.route) };
    o.route.middleware = arr(o.route.middleware);
    o.queries = arr(r.queries).filter(isObj);
    o.n_plus_one = arr(r.n_plus_one).filter(isObj);
    o.timeline = arr(r.timeline).filter(isObj);
    o.logs = arr(r.logs).filter(isObj);
    o.errors = arr(r.errors).filter(isObj);
    o.session = isObj(r.session) ? r.session : null;
    o.user = isObj(r.user) ? r.user : null;
    o.inertia = isObj(r.inertia) ? r.inertia : null;
    o.runtime = obj(r.runtime);
    o.boot = isObj(r.boot) ? r.boot : null;
    if (!o.boot) {
      var bootSpan = o.timeline.filter(isBootSpan)[0];
      if (bootSpan) o.boot = { ready_ms: num(bootSpan.duration_ms), first_request: true };
    }
    if (!o.path && o.request.url) o.path = pathOf(o.request.url);
    o.queryCount = num(r.queries) != null ? r.queries : o.queries.length;
    if (Array.isArray(r.queries)) o.queryCount = r.queries.length;
    o.queryMs = num(r.query_ms);
    if (o.queryMs == null) o.queryMs = o.queries.reduce(function (s, q) { return s + (num(q.duration_ms) || 0); }, 0);
    o.errorCount = Array.isArray(r.errors) ? o.errors.length : (num(r.errors) || 0);
    o.logCount = Array.isArray(r.logs) ? o.logs.length : (num(r.logs) || 0);
    o.memory = num(r.memory_bytes) != null ? r.memory_bytes : num(o.runtime.memory_bytes);
    o.dupCount = o.queries.filter(function (q) { return q.duplicate_of != null; }).length;
    return o;
  }

  // --------------------------------------------------------------- entries

  function findEntry(id) {
    for (var i = 0; i < entries.length; i++) if (entries[i].id === id) return entries[i];
    return null;
  }

  function addEntry(info) {
    var e = findEntry(info.id);
    if (e) {
      Object.keys(info).forEach(function (k) { if (info[k] != null && info[k] !== '') e[k] = info[k]; });
      return e;
    }
    e = Object.assign({ method: '', path: '', status: null, source: 'xhr', at: new Date(), seen: false }, info);
    entries.push(e);
    while (entries.length > MAX_ENTRIES) {
      var idx = entries.findIndex(function (x) { return x.source !== 'page' && x.id !== shownId; });
      if (idx < 0) break;
      entries.splice(idx, 1);
    }
    return e;
  }

  function updateEntryFromRecord(rec) {
    var e = findEntry(rec.id);
    if (!e) return;
    e.method = rec.method || e.method;
    e.path = rec.path || e.path;
    if (num(rec.status) != null) e.status = rec.status;
    e.duration = num(rec.duration_ms);
    e.errors = rec.errorCount;
    e.queries = rec.queryCount;
  }

  function unseenCount() {
    return entries.filter(function (e) { return !e.seen; }).length;
  }

  function show(id, source) {
    id = str(id);
    if (!id) return;
    var e = addEntry({ id: id, source: source || (findEntry(id) ? undefined : 'history') });
    e.seen = true;
    shownId = id;
    render();
    loadRecord(id).then(safe(function () {
      if (shownId === id) render();
    }));
  }

  function current() {
    var e = records.get(shownId);
    return e || { state: shownId ? 'loading' : 'none' };
  }

  // ----------------------------------------------- fetch / XHR interception

  function headerFrom(headers, name) {
    if (!headers) return null;
    try {
      if (typeof Headers === 'function' && headers instanceof Headers) return headers.get(name);
      if (Array.isArray(headers)) {
        for (var i = 0; i < headers.length; i++) {
          if (headers[i] && String(headers[i][0]).toLowerCase() === name.toLowerCase()) return headers[i][1];
        }
        return null;
      }
      if (typeof headers === 'object') {
        for (var k in headers) if (k.toLowerCase() === name.toLowerCase()) return headers[k];
      }
    } catch (_) { /* ignore */ }
    return null;
  }

  function isOwnUrl(url) {
    var p = pathOf(url);
    return p.indexOf(cfg.base + '/') === 0 || p.indexOf('/vendor/debugbar/') === 0;
  }

  // meta: {method, url, status, id, inertiaReq, inertiaRes, partial, prefetch}
  function onTracked(meta) {
    if (!meta.id || isOwnUrl(meta.url)) return;
    var inertia = !!(meta.inertiaReq || meta.inertiaRes);
    var navigation = inertia && !meta.partial && !meta.prefetch && meta.status !== 409;
    var source = inertia ? (meta.partial ? 'partial' : meta.prefetch ? 'prefetch' : 'inertia') : 'xhr';
    var e = addEntry({
      id: meta.id,
      method: str(meta.method || 'GET').toUpperCase(),
      path: pathOf(meta.url),
      status: num(meta.status),
      source: source,
      at: new Date(),
    });
    if (navigation) {
      show(meta.id, source);
    } else {
      if (e.id === shownId) e.seen = true;
      renderBar();
      if (ui.switcherOpen) renderSwitcher();
    }
  }

  function wrapFetch() {
    if (!window.fetch || window.fetch.__lgdb) return;
    var inner = window.fetch;
    var wrapped = function (input, init) {
      var p = inner.apply(this, arguments);
      try {
        var req = typeof Request === 'function' && input instanceof Request ? input : null;
        var headers = (init && init.headers) || (req && req.headers);
        var meta = {
          method: (init && init.method) || (req && req.method) || 'GET',
          url: req ? req.url : str(input && input.href ? input.href : input),
          inertiaReq: !!headerFrom(headers, 'X-Inertia'),
          partial: !!(headerFrom(headers, 'X-Inertia-Partial-Data') || headerFrom(headers, 'X-Inertia-Partial-Component')),
          prefetch: str(headerFrom(headers, 'Purpose')).toLowerCase() === 'prefetch',
        };
        if (p && typeof p.then === 'function') {
          p.then(function (res) {
            try {
              if (!res || !res.headers) return;
              meta.id = res.headers.get('X-Debugbar-Id');
              if (!meta.id) return;
              meta.status = res.status;
              meta.inertiaRes = res.headers.get('X-Inertia') === 'true';
              if (res.url) meta.url = res.url;
              safe(onTracked)(meta);
            } catch (e) { report(e); }
          }, function () { /* the caller handles its own errors */ });
        }
      } catch (e) { report(e); }
      return p;
    };
    try { Object.defineProperty(wrapped, '__lgdb', { value: true }); } catch (_) { /* ignore */ }
    try { Object.defineProperty(wrapped, 'name', { value: 'fetch' }); } catch (_) { /* ignore */ }
    window.fetch = wrapped;
  }

  function parseRawHeaders(raw) {
    var out = {};
    str(raw).split(/\r?\n/).forEach(function (line) {
      var i = line.indexOf(':');
      if (i > 0) out[line.slice(0, i).trim().toLowerCase()] = line.slice(i + 1).trim();
    });
    return out;
  }

  function wrapXHR() {
    if (typeof XMLHttpRequest !== 'function') return;
    var P = XMLHttpRequest.prototype;
    if (P.open.__lgdb) return;
    var metaOf = new WeakMap();
    var open = P.open, send = P.send, setHeader = P.setRequestHeader;

    P.open = function (method, url) {
      try { metaOf.set(this, { method: str(method), url: str(url), hooked: false }); } catch (_) { /* ignore */ }
      return open.apply(this, arguments);
    };
    P.setRequestHeader = function (name, value) {
      try {
        var m = metaOf.get(this);
        var n = str(name).toLowerCase();
        if (m) {
          if (n === 'x-inertia') m.inertiaReq = true;
          else if (n === 'x-inertia-partial-data' || n === 'x-inertia-partial-component') m.partial = true;
          else if (n === 'purpose' && str(value).toLowerCase() === 'prefetch') m.prefetch = true;
        }
      } catch (_) { /* ignore */ }
      return setHeader.apply(this, arguments);
    };
    P.send = function () {
      try {
        var xhr = this;
        var m = metaOf.get(xhr);
        if (m && !m.hooked) {
          m.hooked = true;
          xhr.addEventListener('readystatechange', function () {
            try {
              if (xhr.readyState !== 4 || !xhr.status) return;
              // getAllResponseHeaders never logs "unsafe header" warnings.
              var hs = parseRawHeaders(xhr.getAllResponseHeaders());
              if (!hs['x-debugbar-id']) return;
              onTracked({
                id: hs['x-debugbar-id'], method: m.method, url: xhr.responseURL || m.url, status: xhr.status,
                inertiaReq: m.inertiaReq, inertiaRes: hs['x-inertia'] === 'true', partial: m.partial, prefetch: m.prefetch,
              });
            } catch (e) { report(e); }
          });
        }
      } catch (e) { report(e); }
      return send.apply(this, arguments);
    };
    try { Object.defineProperty(P.open, '__lgdb', { value: true }); } catch (_) { /* ignore */ }
  }

  // ------------------------------------------------------------------- DOM

  var root, panelEl, panelHead, panelBody, barEl, launcherEl, tooltipEl, switcherEl, settingsEl;
  var wasOpen = false;
  var reduceMotion = false;
  try { reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches; } catch (_) { /* ignore */ }

  function build() {
    root = h('div', { id: ROOT_ID, class: 'lgdb', 'data-theme': 'auto', role: 'region', 'aria-label': 'Debugbar' });
    panelEl = h('div', { class: 'lgdb-panel' });
    var resizer = h('div', { class: 'lgdb-resizer', title: 'Drag to resize, double-click to toggle size' }, h('span', { class: 'lgdb-grip' }));
    panelHead = h('div', { class: 'lgdb-panel-head' });
    panelBody = h('div', { class: 'lgdb-panel-body' });
    append(panelEl, [resizer, panelHead, panelBody]);
    barEl = h('div', { class: 'lgdb-bar' });
    launcherEl = h('button', { type: 'button', class: 'lgdb-launcher', title: 'Show debugbar' });
    tooltipEl = h('div', { class: 'lgdb-tooltip', hidden: true });
    switcherEl = h('div', { class: 'lgdb-switcher', hidden: true });
    settingsEl = h('div', { class: 'lgdb-settings', hidden: true, role: 'dialog', 'aria-label': 'Debugbar settings' });
    append(root, [panelEl, barEl, switcherEl, settingsEl, launcherEl, tooltipEl]);
    launcherEl.addEventListener('click', safe(function () { st.collapsed = false; persist(); render(); }));

    setupResize(resizer);
    document.addEventListener('keydown', safe(onKey), true);
    document.addEventListener('mousedown', safe(function (e) {
      if (ui.switcherOpen && !switcherEl.contains(e.target) && !e.target.closest('.lgdb-switch-btn')) {
        ui.switcherOpen = false;
        renderSwitcher();
      }
      if (ui.settingsOpen && !settingsEl.contains(e.target) && !e.target.closest('.lgdb-gear')) {
        ui.settingsOpen = false;
        renderSettings();
        renderBar();
      }
    }), true);
    document.body.appendChild(root);
  }

  function onKey(e) {
    if (e.key !== 'Escape' || e.defaultPrevented) return;
    var t = e.target;
    var inside = t && root.contains(t);
    var editable = t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName));
    if (!inside && editable) return; // the host page owns its own inputs
    if (ui.switcherOpen) { ui.switcherOpen = false; renderSwitcher(); return; }
    if (ui.settingsOpen) { ui.settingsOpen = false; renderSettings(); renderBar(); return; }
    if (st.open) { st.open = false; persist(); render(); }
  }

  function setupResize(handle) {
    var startY = 0, startH = 0, active = false;
    handle.addEventListener('pointerdown', safe(function (e) {
      if (e.button !== 0) return;
      active = true;
      startY = e.clientY;
      startH = panelEl.getBoundingClientRect().height;
      handle.setPointerCapture(e.pointerId);
      root.classList.add('lgdb-resizing');
      e.preventDefault();
    }));
    handle.addEventListener('pointermove', safe(function (e) {
      if (!active) return;
      st.height = clampHeight(startH + (startY - e.clientY));
      panelEl.style.height = st.height + 'px';
    }));
    var end = safe(function () {
      if (!active) return;
      active = false;
      root.classList.remove('lgdb-resizing');
      persist();
    });
    handle.addEventListener('pointerup', end);
    handle.addEventListener('pointercancel', end);
    handle.addEventListener('dblclick', safe(function () {
      st.height = clampHeight(st.height < window.innerHeight * 0.6 ? window.innerHeight * 0.75 : defaults.height);
      panelEl.style.height = st.height + 'px';
      persist();
    }));
  }

  function clampHeight(v) {
    return Math.round(Math.max(120, Math.min(v, window.innerHeight - 70)));
  }

  // In auto mode a host that toggles dark mode itself (html.dark or
  // html[data-theme=dark], as Tailwind apps do) wins over the OS setting.
  function hostTheme() {
    try {
      var de = document.documentElement;
      if (de.classList.contains('dark') || de.getAttribute('data-theme') === 'dark') return 'dark';
    } catch (_) { /* ignore */ }
    return 'auto';
  }

  function applyTheme() {
    root.setAttribute('data-theme', st.theme === 'auto' ? hostTheme() : st.theme);
  }

  function render() {
    applyTheme();
    root.classList.toggle('lgdb-collapsed', !!st.collapsed);
    var open = !!st.open && !st.collapsed;
    root.classList.toggle('lgdb-open', open);
    if (!reduceMotion && open !== wasOpen) {
      var cls = open ? 'lgdb-opening' : 'lgdb-closing';
      root.classList.remove('lgdb-opening', 'lgdb-closing');
      if (open || !st.collapsed) {
        root.classList.add(cls);
        setTimeout(function () { root.classList.remove(cls); }, 200);
      }
    }
    wasOpen = open;
    renderLauncher();
    renderBar();
    renderPanel();
    renderSwitcher();
    renderSettings();
  }

  // Theme switcher: a radiogroup of Light / Dark / System. It updates every
  // copy in place (header strip and settings popover) so focus is kept.
  function setTheme(id) {
    st.theme = id;
    persist();
    applyTheme();
    root.querySelectorAll('.lgdb-theme-opt').forEach(function (b) {
      var on = b.getAttribute('data-value') === id;
      b.setAttribute('aria-checked', on ? 'true' : 'false');
      b.tabIndex = on ? 0 : -1;
    });
  }

  function themeControl(withLabels) {
    var group = h('div', { class: 'lgdb-theme-seg' + (withLabels ? ' lgdb-theme-seg-lg' : ''), role: 'radiogroup', 'aria-label': 'Toolbar theme' });
    THEMES.forEach(function (t, i) {
      var on = st.theme === t.id;
      var b = h('button', { type: 'button', role: 'radio', class: 'lgdb-theme-opt', 'data-value': t.id, 'aria-checked': on ? 'true' : 'false', tabindex: on ? '0' : '-1', title: t.title },
        icon(t.icon), h('span', { class: 'lgdb-theme-label', text: t.label }));
      b.addEventListener('click', safe(function () { setTheme(t.id); }));
      b.addEventListener('keydown', safe(function (e) {
        var d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
        if (!d) return;
        e.preventDefault();
        var next = THEMES[(i + d + THEMES.length) % THEMES.length];
        setTheme(next.id);
        var nb = group.querySelector('[data-value="' + next.id + '"]');
        if (nb) nb.focus();
      }));
      group.appendChild(b);
    });
    return group;
  }

  function renderSettings() {
    settingsEl.hidden = !ui.settingsOpen || st.collapsed;
    if (settingsEl.hidden) return;
    settingsEl.textContent = '';
    var reset = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-ghost', text: 'Reset panel height' });
    reset.addEventListener('click', safe(function () { st.height = defaults.height; persist(); render(); }));
    append(settingsEl, [
      h('div', { class: 'lgdb-set-head' }, icon('gear'), h('span', { text: 'Settings' })),
      h('div', { class: 'lgdb-set-row' },
        h('div', { class: 'lgdb-set-label' }, h('strong', { text: 'Theme' }),
          h('span', { text: 'System follows your OS and the page\'s own dark mode.' })),
        themeControl(true)),
      h('div', { class: 'lgdb-set-row' },
        h('div', { class: 'lgdb-set-label' }, h('strong', { text: 'Panel' }),
          h('span', { text: 'Drag the top edge to resize; double-click it to toggle a tall panel. Esc closes.' })),
        reset),
    ]);
  }

  function renderLauncher() {
    launcherEl.textContent = '';
    var c = current();
    var rec = c.rec;
    var e = findEntry(shownId);
    var status = rec ? rec.status : e && e.status;
    append(launcherEl, [logo(), h('span', { class: 'lgdb-dot lgdb-s-' + statusClass(status) })]);
    if (rec && rec.errorCount) launcherEl.appendChild(h('span', { class: 'lgdb-badge lgdb-badge-err lgdb-launcher-badge', text: rec.errorCount }));
  }

  function tabBadge(tab, rec, entry) {
    if (tab === 'request') {
      var s = rec ? rec.status : entry && entry.status;
      return s != null ? h('span', { class: 'lgdb-badge lgdb-s-' + statusClass(s), text: s }) : null;
    }
    if (!rec) return null;
    switch (tab) {
      case 'timeline':
        return num(rec.duration_ms) != null ? h('span', { class: 'lgdb-badge', text: fmtMs(rec.duration_ms) }) : null;
      case 'queries': {
        var warn = rec.n_plus_one.length || rec.dupCount;
        return h('span', { class: 'lgdb-badge' + (warn ? ' lgdb-badge-warn' : ''), title: warn ? 'Duplicates or N+1 detected' : null, text: rec.queryCount });
      }
      case 'logs': {
        if (!rec.logCount) return null;
        var lv = rec.logs.reduce(function (m, l) { return Math.max(m, levelRank(l.level)); }, 0);
        return h('span', { class: 'lgdb-badge' + (lv >= 3 ? ' lgdb-badge-err' : lv === 2 ? ' lgdb-badge-warn' : ''), text: rec.logCount });
      }
      case 'errors':
        return rec.errorCount ? h('span', { class: 'lgdb-badge lgdb-badge-err', text: rec.errorCount }) : null;
      case 'session':
        return rec.session ? h('span', { class: 'lgdb-badge', text: Object.keys(rec.session).length }) : null;
      default:
        return null;
    }
  }

  function visibleTabs(rec) {
    return TABS.filter(function (t) { return t.id !== 'inertia' || (rec && rec.inertia) || st.tab === 'inertia'; });
  }

  function renderBar() {
    barEl.textContent = '';
    var c = current();
    var rec = c.rec;
    var entry = findEntry(shownId);

    var brand = h('button', { type: 'button', class: 'lgdb-brand', title: st.open ? 'Close panel' : 'Open panel' }, logo());
    brand.addEventListener('click', safe(function () { st.open = !st.open; persist(); render(); }));

    var tabs = h('div', { class: 'lgdb-tabs', role: 'tablist' });
    visibleTabs(rec).forEach(function (t) {
      var active = st.open && st.tab === t.id;
      var dim = rec && ((t.id === 'errors' && !rec.errorCount) || (t.id === 'logs' && !rec.logCount) ||
        (t.id === 'user' && !rec.user) || (t.id === 'session' && !rec.session) || (t.id === 'inertia' && !rec.inertia));
      var b = h('button', {
        type: 'button', role: 'tab', 'aria-selected': active ? 'true' : 'false',
        class: 'lgdb-tab' + (active ? ' lgdb-active' : '') + (dim ? ' lgdb-dim' : ''), 'data-tab': t.id, title: t.label,
      }, icon(t.icon, 'lgdb-tab-icon'), h('span', { class: 'lgdb-tab-label', text: t.label }), tabBadge(t.id, rec, entry));
      b.addEventListener('click', safe(function () {
        if (st.open && st.tab === t.id) st.open = false;
        else { st.open = true; st.tab = t.id; }
        persist();
        render();
      }));
      tabs.appendChild(b);
    });

    var right = h('div', { class: 'lgdb-bar-right' });

    // request switcher
    var unseen = unseenCount();
    var sw = h('button', { type: 'button', class: 'lgdb-switch-btn' + (ui.switcherOpen ? ' lgdb-active' : ''), title: 'Requests captured on this page' });
    if (entry || rec) {
      var method = rec ? rec.method : entry.method;
      var path = rec ? rec.path : entry.path;
      var status = rec ? rec.status : entry.status;
      append(sw, [
        entry ? h('span', { class: 'lgdb-src lgdb-src-' + entry.source, text: srcLabel(entry.source) }) : null,
        h('span', { class: 'lgdb-method', text: method || '…' }),
        h('span', { class: 'lgdb-sw-path', text: path || shownId }),
        status != null ? h('span', { class: 'lgdb-status lgdb-s-' + statusClass(status), text: status }) : null,
      ]);
    } else {
      sw.appendChild(h('span', { class: 'lgdb-sw-path', text: 'No request' }));
    }
    if (unseen) sw.appendChild(h('span', { class: 'lgdb-badge lgdb-badge-new', title: unseen + ' new request(s)', text: '+' + unseen }));
    sw.appendChild(icon('chevron', 'lgdb-chev'));
    sw.addEventListener('click', safe(function () { ui.switcherOpen = !ui.switcherOpen; ui.settingsOpen = false; renderSettings(); renderSwitcher(); renderBar(); }));
    right.appendChild(sw);

    if (c.state === 'loading') right.appendChild(h('span', { class: 'lgdb-stat lgdb-muted' }, h('span', { class: 'lgdb-spinner' }), 'loading'));
    else if (c.state === 'missing') right.appendChild(h('span', { class: 'lgdb-stat lgdb-muted', title: 'This request is no longer kept in memory', text: 'expired' }));
    else if (c.state === 'error') right.appendChild(h('span', { class: 'lgdb-stat lgdb-text-err', title: c.err, text: 'API error' }));
    if (rec) {
      right.appendChild(h('span', { class: 'lgdb-stat', title: 'Request duration' }, icon('clock'), fmtMs(rec.duration_ms)));
      if (rec.memory != null) right.appendChild(h('span', { class: 'lgdb-stat lgdb-hide-sm', title: 'Memory allocated during the request' }, icon('memory'), fmtBytes(rec.memory)));
      var rname = rec.route.name || rec.route.pattern;
      if (rname) right.appendChild(h('span', { class: 'lgdb-stat lgdb-route lgdb-hide-md', title: 'Route: ' + rname }, icon('route'), h('span', { text: rname })));
    }

    var themeBtn = h('button', { type: 'button', class: 'lgdb-iconbtn lgdb-gear' + (ui.settingsOpen ? ' lgdb-active' : ''), title: 'Settings: theme (Light / Dark / System), panel', 'aria-haspopup': 'dialog', 'aria-expanded': ui.settingsOpen ? 'true' : 'false' }, icon('gear'));
    themeBtn.addEventListener('click', safe(function () {
      ui.settingsOpen = !ui.settingsOpen;
      ui.switcherOpen = false;
      renderSwitcher();
      renderSettings();
      renderBar();
      if (ui.settingsOpen) {
        var first = settingsEl.querySelector('.lgdb-theme-opt[aria-checked="true"]');
        if (first) first.focus();
      }
    }));
    var minBtn = h('button', { type: 'button', class: 'lgdb-iconbtn', title: 'Minimize debugbar' }, icon('minimize'));
    minBtn.addEventListener('click', safe(function () { st.collapsed = true; ui.switcherOpen = false; persist(); render(); }));
    var actions = h('div', { class: 'lgdb-actions' }, themeBtn, minBtn);
    if (st.open) {
      var closeBtn = h('button', { type: 'button', class: 'lgdb-iconbtn', title: 'Close panel (Esc)' }, icon('close'));
      closeBtn.addEventListener('click', safe(function () { st.open = false; persist(); render(); }));
      actions.appendChild(closeBtn);
    }

    append(barEl, [brand, tabs, right, actions]);
  }

  function srcLabel(s) {
    return { page: 'page', inertia: 'inertia', partial: 'partial', prefetch: 'prefetch', xhr: 'xhr', history: 'hist' }[s] || str(s);
  }

  function renderSwitcher() {
    switcherEl.hidden = !ui.switcherOpen || st.collapsed;
    if (switcherEl.hidden) return;
    switcherEl.textContent = '';
    var head = h('div', { class: 'lgdb-sw-head' },
      h('span', { text: 'Requests on this page' }),
      h('span', { class: 'lgdb-muted', text: entries.length + '' }));
    var histBtn = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-ghost', text: 'All history' });
    histBtn.addEventListener('click', safe(function () {
      ui.switcherOpen = false; st.open = true; st.tab = 'history'; persist(); render();
    }));
    head.appendChild(histBtn);
    var list = h('div', { class: 'lgdb-sw-list' });
    entries.slice().reverse().forEach(function (e) {
      var row = h('button', { type: 'button', class: 'lgdb-sw-row' + (e.id === shownId ? ' lgdb-active' : '') + (!e.seen ? ' lgdb-unseen' : ''), title: e.id },
        h('span', { class: 'lgdb-src lgdb-src-' + e.source, text: srcLabel(e.source) }),
        h('span', { class: 'lgdb-method', text: e.method || '…' }),
        h('span', { class: 'lgdb-sw-path', text: e.path || e.id }),
        e.status != null ? h('span', { class: 'lgdb-status lgdb-s-' + statusClass(e.status), text: e.status }) : h('span'),
        h('span', { class: 'lgdb-muted lgdb-sw-dur', text: e.duration != null ? fmtMs(e.duration) : '' }),
        h('span', { class: 'lgdb-muted lgdb-sw-time', text: fmtClock(e.at) }));
      row.addEventListener('click', safe(function () {
        ui.switcherOpen = false;
        show(e.id);
      }));
      list.appendChild(row);
    });
    if (!entries.length) list.appendChild(h('div', { class: 'lgdb-empty', text: 'Nothing captured yet.' }));
    append(switcherEl, [head, list]);
  }

  // ---------------------------------------------------------------- panels

  function renderPanel() {
    stopHistoryPoll();
    if (!st.open || st.collapsed) return; // content stays for the close animation
    renderPanelHead();
    panelEl.style.height = clampHeight(st.height) + 'px';
    var prevTab = panelBody.getAttribute('data-tab');
    var prevId = panelBody.getAttribute('data-id');
    var scroll = prevTab === st.tab && prevId === shownId ? panelBody.scrollTop : 0;
    panelBody.textContent = '';
    panelBody.setAttribute('data-tab', st.tab);
    panelBody.setAttribute('data-id', shownId);
    var content;
    try {
      content = st.tab === 'history' ? panelHistory() : panelForRecord(st.tab);
    } catch (e) {
      report(e);
      content = h('div', { class: 'lgdb-empty lgdb-text-err', text: 'Could not render this panel: ' + str(e && e.message) });
    }
    if (prevTab !== st.tab || prevId !== shownId) content.classList.add('lgdb-fade-in');
    panelBody.appendChild(content);
    panelBody.scrollTop = scroll;
  }

  function renderPanelHead() {
    panelHead.textContent = '';
    var c = current();
    var rec = c.rec;
    var e = findEntry(shownId);
    if (!rec && !e) { panelHead.appendChild(h('span', { class: 'lgdb-muted', text: 'No request selected' })); return; }
    var method = rec ? rec.method : e.method;
    var path = rec ? rec.path : e.path;
    var status = rec ? rec.status : e.status;
    var when = rec && rec.time ? parseDate(rec.time) : e && e.at;
    var ph = h('div', { class: 'lgdb-ph-main' },
      e ? h('span', { class: 'lgdb-src lgdb-src-' + e.source, text: srcLabel(e.source) }) : null,
      h('span', { class: 'lgdb-pill lgdb-pill-method', text: method || '…' }),
      h('span', { class: 'lgdb-ph-path', title: path, text: path || shownId }),
      status != null ? h('span', { class: 'lgdb-pill lgdb-s-' + statusClass(status), text: status }) : null);
    var meta = h('div', { class: 'lgdb-ph-meta' });
    if (rec) {
      if (rec.kind) meta.appendChild(h('span', { class: 'lgdb-ph-item', text: str(rec.kind) }));
      meta.appendChild(h('span', { class: 'lgdb-ph-item' }, icon('clock'), fmtMs(rec.duration_ms)));
      meta.appendChild(h('span', { class: 'lgdb-ph-item' }, icon('database'), rec.queryCount + ' · ' + fmtMs(rec.queryMs)));
      if (rec.memory != null) meta.appendChild(h('span', { class: 'lgdb-ph-item lgdb-hide-sm' }, icon('memory'), fmtBytes(rec.memory)));
    } else if (c.state === 'loading') {
      meta.appendChild(h('span', { class: 'lgdb-ph-item' }, h('span', { class: 'lgdb-spinner' }), 'loading'));
    } else if (c.state === 'missing') {
      meta.appendChild(h('span', { class: 'lgdb-ph-item', text: 'expired' }));
    }
    if (when) meta.appendChild(h('span', { class: 'lgdb-ph-item', title: fmtClock(when), text: fmtAgo(when) }));
    if (rec && rec.boot) meta.appendChild(bootChip(rec.boot));
    append(panelHead, [ph, meta, themeControl(true)]);
  }

  function fmtUptime(sec) {
    sec = num(sec);
    if (sec == null) return '';
    if (sec < 60) return Math.round(sec) + 's';
    if (sec < 3600) return Math.floor(sec / 60) + 'm';
    if (sec < 86400) return Math.floor(sec / 3600) + 'h ' + Math.floor((sec % 3600) / 60) + 'm';
    return Math.floor(sec / 86400) + 'd ' + Math.floor((sec % 86400) / 3600) + 'h';
  }

  function bootChip(b) {
    var parts = [];
    if (num(b.ready_ms) != null) parts.push('booted ' + fmtMs(b.ready_ms));
    if (num(b.uptime_s) != null) parts.push('up ' + fmtUptime(b.uptime_s));
    if (!parts.length) return null;
    var started = parseDate(b.started_at);
    var title = 'Application boot (once per process)' + (started ? '\nStarted at ' + started.toLocaleString() : '') +
      (b.first_request ? '\nThis is the first request after the process started.' : '');
    return h('span', { class: 'lgdb-ph-item lgdb-boot-chip' + (b.first_request ? ' lgdb-boot-first' : ''), title: title },
      icon('power'), parts.join(' · '), b.first_request ? h('span', { class: 'lgdb-boot-first-tag', text: 'first request' }) : null);
  }

  function panelForRecord(tab) {
    var c = current();
    if (c.state === 'none') return emptyState('No request selected.', 'Pick one from History.', true);
    if (c.state === 'loading') return h('div', { class: 'lgdb-empty' }, h('span', { class: 'lgdb-spinner' }), ' Loading request data…');
    if (c.state === 'missing') return emptyState('This request is no longer in the debugbar history.', 'Only the most recent requests are kept in memory (DEBUGBAR_HISTORY), or the history was cleared or the app restarted.', true);
    if (c.state === 'error') {
      var retry = h('button', { type: 'button', class: 'lgdb-btn', text: 'Retry' });
      retry.addEventListener('click', safe(function () { records.delete(shownId); show(shownId); }));
      return h('div', { class: 'lgdb-empty' }, h('div', { class: 'lgdb-text-err', text: 'Could not load request data: ' + c.err }), retry);
    }
    var rec = c.rec;
    switch (tab) {
      case 'request': return panelRequest(rec);
      case 'timeline': return panelTimeline(rec);
      case 'queries': return panelQueries(rec);
      case 'logs': return panelLogs(rec);
      case 'errors': return panelErrors(rec);
      case 'inertia': return panelInertia(rec);
      case 'session': return panelSession(rec);
      case 'user': return panelUser(rec);
      case 'runtime': return panelRuntime(rec);
      default: return h('div');
    }
  }

  function emptyState(title, sub, withHistory) {
    var el = h('div', { class: 'lgdb-empty' }, h('div', { class: 'lgdb-empty-title', text: title }), sub ? h('div', { class: 'lgdb-muted', text: sub }) : null);
    if (withHistory) {
      var b = h('button', { type: 'button', class: 'lgdb-btn', text: 'Open history' });
      b.addEventListener('click', safe(function () { st.tab = 'history'; st.open = true; persist(); render(); }));
      el.appendChild(b);
    }
    return el;
  }

  function section(title, body, extra) {
    return h('section', { class: 'lgdb-section' },
      h('div', { class: 'lgdb-section-head' }, h('h3', { class: 'lgdb-h3', text: title }), extra || null),
      body);
  }

  function kvTable(o, emptyText) {
    if (!isObj(o) || !Object.keys(o).length) return h('div', { class: 'lgdb-empty-inline', text: emptyText || 'empty' });
    var t = h('table', { class: 'lgdb-kv' });
    var tb = h('tbody');
    Object.keys(o).sort(function (a, b) { return a.toLowerCase() < b.toLowerCase() ? -1 : 1; }).forEach(function (k) {
      tb.appendChild(h('tr', null, h('th', { text: k }), h('td', null, valueView(o[k]))));
    });
    t.appendChild(tb);
    return t;
  }

  function valueView(v) {
    if (Array.isArray(v) && v.every(function (x) { return x === null || typeof x !== 'object'; })) {
      if (!v.length) return h('span', { class: 'lgdb-muted', text: '[]' });
      if (v.length === 1) return h('span', { class: 'lgdb-val', text: scalarText(v[0]) });
      return h('div', { class: 'lgdb-multi' }, v.map(function (x) { return h('div', { class: 'lgdb-val', text: scalarText(x) }); }));
    }
    if (v !== null && typeof v === 'object') return jsonTree(v, { expand: 1 });
    if (v === null) return h('span', { class: 'lgdb-jv lgdb-jv-null', text: 'null' });
    if (typeof v === 'string' && v === '***') return h('span', { class: 'lgdb-masked', text: '***', title: 'masked' });
    return h('span', { class: 'lgdb-val lgdb-jv-' + typeof v, text: String(v) });
  }

  function infoGrid(items) {
    var g = h('dl', { class: 'lgdb-info' });
    items.forEach(function (it) {
      if (!it || it[1] == null || it[1] === '') return;
      g.appendChild(h('div', { class: 'lgdb-info-item' }, h('dt', { text: it[0] }), h('dd', { class: it[2] || null }, it[1] instanceof Node ? it[1] : String(it[1]))));
    });
    return g;
  }

  // Request
  function panelRequest(r) {
    var req = r.request, res = r.response, route = r.route;
    var url = str(req.url) || r.path;
    var head = h('div', { class: 'lgdb-req-head' },
      h('span', { class: 'lgdb-method lgdb-method-lg', text: r.method }),
      num(r.status) != null ? h('span', { class: 'lgdb-status lgdb-status-lg lgdb-s-' + statusClass(r.status), text: r.status }) : null,
      h('code', { class: 'lgdb-url', text: url }),
      copyButton(url));
    var wrap = h('div', { class: 'lgdb-pad' }, head);

    if (res.redirect) {
      wrap.appendChild(h('div', { class: 'lgdb-callout lgdb-callout-info' }, h('strong', { text: 'Redirect → ' }), h('code', { text: str(res.redirect) })));
    }
    if (r.errorCount) {
      var go = h('button', { type: 'button', class: 'lgdb-linkbtn', text: r.errorCount + (r.errorCount === 1 ? ' error' : ' errors') + ' recorded' });
      go.addEventListener('click', safe(function () { st.tab = 'errors'; persist(); render(); }));
      wrap.appendChild(h('div', { class: 'lgdb-callout lgdb-callout-err' }, go, h('span', { text: ' — ' + str(r.errors[0] && r.errors[0].message) })));
    }

    wrap.appendChild(infoGrid([
      ['Duration', fmtMs(r.duration_ms)],
      ['Kind', r.kind],
      ['Time', r.time ? fmtClock(r.time) : '', null],
      ['Route', route.name],
      ['Pattern', route.pattern, 'lgdb-mono'],
      ['Handler', route.handler, 'lgdb-mono'],
      ['Client IP', req.ip, 'lgdb-mono'],
      ['Response size', num(res.size_bytes) != null ? fmtBytes(res.size_bytes) : ''],
      ['Queries', r.queryCount + ' · ' + fmtMs(r.queryMs)],
      ['Memory', r.memory != null ? fmtBytes(r.memory) : ''],
      ['Request ID', h('span', { class: 'lgdb-mono', text: r.id })],
    ]));
    if (route.middleware.length) {
      wrap.appendChild(h('div', { class: 'lgdb-chips' }, h('span', { class: 'lgdb-chips-label', text: 'Middleware' }),
        route.middleware.map(function (m) { return h('span', { class: 'lgdb-chip', text: str(m) }); })));
    }

    var grid = h('div', { class: 'lgdb-grid2' });
    if (isObj(req.query) && Object.keys(req.query).length) grid.appendChild(section('Query string', kvTable(req.query)));
    if (isObj(req.form) && Object.keys(req.form).length) grid.appendChild(section('Form data', kvTable(req.form)));
    if (req.json != null) grid.appendChild(section('JSON body', h('div', { class: 'lgdb-box' }, jsonTree(req.json, { expand: 2 })), copyButton(function () { return jsonStr(req.json, 2); })));
    grid.appendChild(section('Request headers', kvTable(req.headers, 'no headers')));
    grid.appendChild(section('Response headers', kvTable(res.headers, 'no headers')));
    wrap.appendChild(grid);
    return wrap;
  }

  // Timeline
  function isBootSpan(s) {
    return !!s && (s.kind === 'boot' || (isObj(s.attrs) && String(s.attrs.before_request) === 'true'));
  }

  function phaseOf(s) {
    if (PHASES.indexOf(s.kind) >= 0 && s.kind !== 'debugbar') return s.kind;
    if (s.kind === 'other' && /^debugbar\b/i.test(s.name)) return 'debugbar';
    return '';
  }

  var PHASE_LABEL = { middleware: 'Middleware', routing: 'Routing', handler: 'Handler', render: 'Render', response: 'Response', debugbar: 'Debugbar', request: 'Unattributed' };

  function panelTimeline(r) {
    var all = r.timeline.map(function (s) {
      return {
        name: str(s.name) || '(unnamed)', kind: KINDS.indexOf(s.kind) >= 0 ? s.kind : 'other',
        start: num(s.start_ms) || 0, dur: Math.max(0, num(s.duration_ms) || 0), depth: Math.max(0, num(s.depth) || 0), attrs: s.attrs,
      };
    });
    var boot = all.filter(isBootSpan)[0] || null;
    var spans = all.filter(function (s) { return !isBootSpan(s); });
    var synthesized = false;
    if (!spans.some(function (s) { return s.kind === 'db'; })) {
      r.queries.forEach(function (q, i) {
        if (num(q.start_ms) == null) return;
        synthesized = true;
        spans.push({ name: str(q.sql), kind: 'db', start: q.start_ms, dur: num(q.duration_ms) || 0, depth: 1, attrs: { query: '#' + (i + 1), connection: q.connection, source: q.source } });
      });
    }
    if (!spans.some(function (s) { return s.kind === 'request'; }) && num(r.duration_ms) != null) {
      spans.push({ name: r.method + ' ' + r.path, kind: 'request', start: 0, dur: r.duration_ms, depth: 0, attrs: null });
    }
    if (!spans.length && !boot) return emptyState('No timeline data for this request.');
    spans.sort(function (a, b) { return a.start - b.start || a.depth - b.depth || b.dur - a.dur; });
    spans.forEach(function (s, i) {
      s.phase = phaseOf(s);
      s.structural = !!s.phase || s.kind === 'request';
      s.key = s.kind + '|' + s.name + '|' + s.start.toFixed(3) + '|' + i;
      s.children = [];
    });
    var total = Math.max(num(r.duration_ms) || 0, spans.reduce(function (m, s) { return Math.max(m, s.start + s.dur); }, 0)) || 1;

    // Tree: a phase nests under the deepest enclosing phase with a smaller
    // depth; any other span (db, cache, http...) nests under the deepest
    // span that encloses it in time, so it lands in the phase it ran in even
    // when its own depth is relative to something else.
    var EPS = 0.01;
    var roots = [];
    spans.forEach(function (s, i) {
      var best = null;
      for (var j = 0; j < i; j++) {
        var p = spans[j];
        if (p.start > s.start + EPS || p.start + p.dur < s.start + s.dur - EPS) continue;
        if (s.structural ? !(p.structural && p.depth < s.depth) : !(p.structural || p.depth < s.depth)) continue;
        if (!best || p.depth > best.depth || (p.depth === best.depth && p.start >= best.start)) best = p;
      }
      s.parent = best;
      if (best) best.children.push(s); else roots.push(s);
    });

    roots = groupMiddleware(roots);

    var wrap = h('div', { class: 'lgdb-pad lgdb-tlwrap' });
    if (boot) wrap.appendChild(bootLane(boot, r.boot));

    var phaseSpans = spans.filter(function (s) { return s.phase; });
    if (phaseSpans.length) wrap.appendChild(phaseLane(spans, total, num(r.duration_ms) || total));

    // legend for span kinds (phases have their own summary above)
    var perKind = {};
    spans.forEach(function (s) {
      if (s.structural) return;
      var k = perKind[s.kind] || (perKind[s.kind] = { n: 0, ms: 0 });
      k.n++; k.ms += s.dur;
    });
    var expandAll = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-ghost', text: 'Expand all' });
    expandAll.addEventListener('click', safe(function () {
      ui.tlCollapsed = new Set();
      ui.tlExpanded = new Set();
      (function walk(list) { list.forEach(function (x) { if (x.synthetic) ui.tlExpanded.add(x.key); walk(x.children); }); })(roots);
      renderRows();
    }));
    var collapseAll = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-ghost', text: 'Collapse phases' });
    collapseAll.addEventListener('click', safe(function () {
      ui.tlCollapsed = new Set(spans.filter(function (s) { return s.children.length && s.kind !== 'request' && !s.children.some(function (c) { return c.phase; }); }).map(function (s) { return s.key; }));
      ui.tlExpanded = new Set();
      renderRows();
    }));
    wrap.appendChild(h('div', { class: 'lgdb-legend' },
      h('span', { class: 'lgdb-legend-total' }, 'Request ', h('strong', { text: fmtMs(num(r.duration_ms) || total) })),
      KINDS.filter(function (k) { return perKind[k]; }).map(function (k) {
        return h('span', { class: 'lgdb-legend-item' }, h('span', { class: 'lgdb-kdot lgdb-k-' + k }), k + ' ', h('span', { class: 'lgdb-muted', text: perKind[k].n + ' · ' + fmtMs(perKind[k].ms) }));
      }),
      synthesized ? h('span', { class: 'lgdb-muted', text: '(db rows from query log)' }) : null,
      h('span', { class: 'lgdb-grow' }),
      spans.some(function (s) { return s.children.length; }) ? [expandAll, collapseAll] : null));

    var axis = h('div', { class: 'lgdb-tl-axis' }, h('div', { class: 'lgdb-tl-label', text: 'Waterfall' }),
      h('div', { class: 'lgdb-tl-track' }, [0, 0.25, 0.5, 0.75, 1].map(function (f) {
        var t = h('span', { class: 'lgdb-tl-tick', text: fmtMs(total * f) });
        t.style.left = (f * 100) + '%';
        return t;
      })));
    var rows = h('div', { class: 'lgdb-tl-rows' });
    wrap.appendChild(h('div', { class: 'lgdb-tl' }, axis, rows));

    function renderRows() {
      rows.textContent = '';
      var count = 0;
      (function walk(list, level) {
        list.forEach(function (s) {
          if (count >= 800) return;
          count++;
          rows.appendChild(timelineRow(s, level, total, renderRows));
          if (s.children.length && !isCollapsed(s)) walk(s.children, level + 1);
        });
      })(roots, 0);
      if (spans.length > 800 && count >= 800) rows.appendChild(h('div', { class: 'lgdb-empty-inline', text: 'More spans not shown' }));
    }
    renderRows();
    return wrap;
  }

  function isCollapsed(s) {
    return s.synthetic ? !ui.tlExpanded.has(s.key) : ui.tlCollapsed.has(s.key);
  }

  // A chain of nested middleware (16 levels on a real app) becomes one
  // "Middleware ×N" group, collapsed by default, whose rows are listed flat.
  // The phases running inside the chain (routing, handler, render...) are
  // hoisted next to the group so they stay at a readable indentation;
  // queries a middleware ran itself stay under that middleware.
  function groupMiddleware(list) {
    var out = [];
    list.forEach(function (n) {
      if (n.kind === 'middleware' && !n.synthetic) {
        var chain = [];
        var hoisted = [];
        (function collect(m) {
          chain.push(m);
          m.children.forEach(function (c) {
            if (c.kind === 'middleware') collect(c);
            else if (c.phase) hoisted.push(c);
          });
          m.children = m.children.filter(function (c) { return !c.phase; });
        })(n);
        if (chain.length > 1) {
          var g = {
            synthetic: true, kind: 'middleware', phase: 'middleware', structural: true,
            name: 'Middleware ×' + chain.length, start: n.start, dur: n.dur, depth: n.depth,
            attrs: { chain: chain.map(function (m) { return m.name; }).join(' › ') },
            key: 'mwchain|' + n.name + '|' + n.start.toFixed(3), children: chain,
          };
          out.push(g);
        } else {
          out.push(n);
        }
        hoisted.sort(function (a, b) { return a.start - b.start; });
        hoisted.forEach(function (x) { x.children = groupMiddleware(x.children); out.push(x); });
        return;
      }
      n.children = groupMiddleware(n.children);
      out.push(n);
    });
    return out;
  }

  function descendantSummary(s) {
    var counts = {};
    (function walk(list) {
      list.forEach(function (c) { counts[c.kind] = (counts[c.kind] || 0) + 1; walk(c.children); });
    })(s.children);
    return Object.keys(counts).map(function (k) { return counts[k] + ' ' + k; }).join(' · ');
  }

  function timelineRow(s, level, total, rerender) {
    var left = (s.start / total) * 100;
    var width = Math.max((s.dur / total) * 100, 0.25);
    var group = s.children.length > 0;
    var collapsed = group && isCollapsed(s);
    var label = h('div', { class: 'lgdb-tl-label' },
      group ? h('span', { class: 'lgdb-tl-caret' + (collapsed ? '' : ' lgdb-open') }) : h('span', { class: 'lgdb-tl-caret-none' }),
      h('span', { class: 'lgdb-kdot lgdb-k-' + s.kind }),
      h('span', { class: 'lgdb-tl-name', text: s.name }),
      collapsed ? h('span', { class: 'lgdb-tl-count', text: descendantSummary(s) }) : null);
    label.style.paddingLeft = (8 + Math.min(level, 10) * 12) + 'px';
    var bar = h('div', { class: 'lgdb-tl-bar lgdb-k-' + s.kind + (s.phase ? ' lgdb-tl-phase' : '') });
    bar.style.left = Math.min(left, 99.75) + '%';
    bar.style.width = Math.min(width, 100 - Math.min(left, 99.75)) + '%';
    var durLabel = h('span', { class: 'lgdb-tl-dur', text: fmtMs(s.dur) });
    if (left + width > 82) durLabel.style.right = (100 - left) + '%';
    else durLabel.style.left = (left + width) + '%';
    var track = h('div', { class: 'lgdb-tl-track' }, h('div', { class: 'lgdb-tl-grid' }), bar, durLabel);
    var row = h('div', { class: 'lgdb-tl-row' + (group ? ' lgdb-tl-group' : '') + (s.phase ? ' lgdb-tl-row-phase' : '') + (s.synthetic ? ' lgdb-tl-row-chain' : '') + (s.kind === 'request' ? ' lgdb-tl-row-request' : ''),
      role: group ? 'button' : null, tabindex: group ? '0' : null, 'aria-expanded': group ? (collapsed ? 'false' : 'true') : null }, label, track);
    if (group) {
      var toggle = safe(function () {
        var set = s.synthetic ? ui.tlExpanded : ui.tlCollapsed;
        if (set.has(s.key)) set.delete(s.key); else set.add(s.key);
        hideTip();
        rerender();
      });
      row.addEventListener('click', toggle);
      row.addEventListener('keydown', function (e) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggle(); } });
    }
    row.addEventListener('mousemove', safe(function (e) { showTip(e, timelineTip(s)); }));
    row.addEventListener('mouseleave', safe(hideTip));
    return row;
  }

  // The phase summary: for every instant of the request, the innermost
  // phase that was running; consecutive instants of one phase merge into a
  // segment, so the lane reads left to right like Laravel Debugbar's.
  function phaseLane(spans, total, reqDur) {
    var phases = spans.filter(function (s) { return s.phase; });
    var cuts = [0, total];
    phases.forEach(function (p) { cuts.push(Math.max(0, Math.min(total, p.start)), Math.max(0, Math.min(total, p.start + p.dur))); });
    cuts = Array.from(new Set(cuts)).sort(function (a, b) { return a - b; });
    var segs = [];
    for (var i = 0; i < cuts.length - 1; i++) {
      var a = cuts[i], b = cuts[i + 1];
      if (b - a <= 1e-6) continue;
      var mid = (a + b) / 2;
      var best = null;
      phases.forEach(function (p) {
        if (p.start <= mid && p.start + p.dur >= mid && (!best || p.depth > best.depth || (p.depth === best.depth && p.start >= best.start))) best = p;
      });
      var key = best ? best.phase : 'request';
      var last = segs[segs.length - 1];
      if (last && last.key === key && Math.abs(last.end - a) < 1e-6) last.end = b;
      else segs.push({ key: key, start: a, end: b, span: best });
    }
    // Self time per phase inside the request; anything past the request end
    // (the debugbar's own work after the response) is reported separately.
    var sums = {};
    var after = 0;
    segs.forEach(function (sg) {
      var inReq = Math.max(0, Math.min(sg.end, reqDur) - sg.start);
      var out = (sg.end - sg.start) - inReq;
      if (inReq > 0) sums[sg.key] = (sums[sg.key] || 0) + inReq;
      if (out > 0) after += out;
    });
    var afterBy = {};
    segs.forEach(function (sg) {
      var out = (sg.end - sg.start) - Math.max(0, Math.min(sg.end, reqDur) - sg.start);
      if (out > 0) afterBy[sg.key] = (afterBy[sg.key] || 0) + out;
    });

    var lane = h('div', { class: 'lgdb-phase-lane' });
    segs.forEach(function (sg) {
      var ms = sg.end - sg.start;
      var pct = (ms / total) * 100;
      var el = h('div', { class: 'lgdb-phase-seg lgdb-k-' + (sg.key === 'request' ? 'request' : sg.key === 'debugbar' ? 'other' : sg.key) + (sg.key === 'request' ? ' lgdb-phase-gap' : '') });
      el.style.left = (sg.start / total) * 100 + '%';
      el.style.width = pct + '%';
      if (pct > 9) el.appendChild(h('span', { class: 'lgdb-phase-seg-label', text: PHASE_LABEL[sg.key] + ' ' + fmtMs(ms) }));
      else if (pct > 4) el.appendChild(h('span', { class: 'lgdb-phase-seg-label', text: fmtMs(ms) }));
      el.addEventListener('mousemove', safe(function (e) {
        showTip(e, h('div', null,
          h('div', { class: 'lgdb-tip-title', text: PHASE_LABEL[sg.key] + (sg.span && sg.span.phase === 'middleware' ? ' — ' + sg.span.name : '') }),
          h('div', { class: 'lgdb-tip-meta', text: fmtMs(ms) + ' · ' + pct.toFixed(1) + '% · ' + fmtMs(sg.start) + ' → ' + fmtMs(sg.end) })));
      }));
      el.addEventListener('mouseleave', safe(hideTip));
      lane.appendChild(el);
    });
    if (total > reqDur + 1e-6) {
      var mark = h('div', { class: 'lgdb-phase-end', title: 'Response sent (' + fmtMs(reqDur) + ')' });
      mark.style.left = (reqDur / total) * 100 + '%';
      lane.appendChild(mark);
    }
    var pct = function (ms) { var v = (ms / reqDur) * 100; return v > 0 && v < 1 ? '<1%' : Math.round(v) + '%'; };
    var order = PHASES.concat(['request']).filter(function (k) { return sums[k] > 0; });
    var items = order.map(function (k) {
      return h('span', { class: 'lgdb-phase-item' },
        h('span', { class: 'lgdb-kdot lgdb-k-' + (k === 'debugbar' ? 'other' : k) + (k === 'request' ? ' lgdb-phase-gap' : '') }),
        h('span', { class: 'lgdb-phase-name', text: PHASE_LABEL[k] }),
        h('strong', { text: fmtMs(sums[k]) }),
        h('span', { class: 'lgdb-muted', text: pct(sums[k]) }));
    });
    Object.keys(afterBy).forEach(function (k) {
      items.push(h('span', { class: 'lgdb-phase-item lgdb-phase-after', title: 'After the response was sent; not part of the request duration' },
        h('span', { class: 'lgdb-kdot lgdb-k-' + (k === 'debugbar' ? 'other' : k === 'request' ? 'request' : k) }),
        h('span', { class: 'lgdb-phase-name', text: PHASE_LABEL[k] + ' (after response)' }),
        h('strong', { text: '+' + fmtMs(afterBy[k]) })));
    });
    return h('div', { class: 'lgdb-phases' },
      h('div', { class: 'lgdb-phases-head' }, h('h3', { class: 'lgdb-h3', text: 'Request phases' }),
        h('span', { class: 'lgdb-muted', text: fmtMs(reqDur) + ' request · self time of the innermost phase' + (after > 0 ? ' · +' + fmtMs(after) + ' after the response' : '') })),
      lane, h('div', { class: 'lgdb-phase-legend' }, items));
  }

  function bootLane(span, info) {
    info = info || {};
    var started = parseDate(info.started_at);
    var meta = [];
    if (started) meta.push('started ' + fmtClock(started));
    if (num(info.uptime_s) != null) meta.push('up ' + fmtUptime(info.uptime_s));
    var bar = h('div', { class: 'lgdb-boot-bar lgdb-k-boot' }, h('span', { class: 'lgdb-boot-bar-label', text: fmtMs(span.dur) }));
    var el = h('div', { class: 'lgdb-boot' },
      h('div', { class: 'lgdb-boot-head' },
        icon('power'),
        h('strong', { text: 'Application boot' }),
        h('span', { class: 'lgdb-muted', text: '(once per process)' }),
        h('span', { class: 'lgdb-boot-ms', text: fmtMs(span.dur) }),
        h('span', { class: 'lgdb-grow' }),
        h('span', { class: 'lgdb-muted', text: meta.join(' · ') })),
      h('div', { class: 'lgdb-boot-track' }, bar),
      h('div', { class: 'lgdb-boot-note', text: 'Happened before this request (process start → ready); not part of the request timeline below.' }));
    el.addEventListener('mousemove', safe(function (e) { showTip(e, timelineTip(span)); }));
    el.addEventListener('mouseleave', safe(hideTip));
    return el;
  }

  function timelineTip(s) {
    var el = h('div', null,
      h('div', { class: 'lgdb-tip-title' }, h('span', { class: 'lgdb-kdot lgdb-k-' + s.kind }), h('span', { text: s.name.length > 300 ? s.name.slice(0, 300) + '…' : s.name })),
      h('div', { class: 'lgdb-tip-meta', text: s.kind + ' · start ' + fmtMs(s.start) + ' · ' + fmtMs(s.dur) }));
    if (isObj(s.attrs)) {
      var t = h('table', { class: 'lgdb-tip-attrs' });
      Object.keys(s.attrs).slice(0, 20).forEach(function (k) {
        if (s.attrs[k] == null || s.attrs[k] === '') return;
        var v = scalarText(s.attrs[k]);
        t.appendChild(h('tr', null, h('th', { text: k }), h('td', { text: v.length > 200 ? v.slice(0, 200) + '…' : v })));
      });
      el.appendChild(t);
    }
    return el;
  }

  function showTip(e, content) {
    tooltipEl.textContent = '';
    tooltipEl.appendChild(content);
    tooltipEl.hidden = false;
    var w = tooltipEl.offsetWidth, ht = tooltipEl.offsetHeight;
    var x = Math.min(e.clientX + 14, window.innerWidth - w - 8);
    var y = e.clientY - ht - 12;
    if (y < 8) y = e.clientY + 16;
    tooltipEl.style.left = Math.max(8, x) + 'px';
    tooltipEl.style.top = y + 'px';
  }

  function hideTip() { tooltipEl.hidden = true; }

  // Queries
  function panelQueries(r) {
    var qs = r.queries;
    if (!qs.length) {
      return emptyState(r.queryCount ? r.queryCount + ' queries were counted but no details were recorded.' : 'No queries were run for this request.');
    }
    var shapes = new Map();
    r.n_plus_one.forEach(function (g, i) { shapes.set((g.connection == null ? '' : str(g.connection) + '\u0000') + sqlShape(g.sql), i); });
    var dupTargets = new Map(); // first index -> number of duplicates
    qs.forEach(function (q) {
      var d = num(q.duplicate_of);
      if (d != null) dupTargets.set(d, (dupTargets.get(d) || 0) + 1);
    });
    var maxMs = qs.reduce(function (m, q) { return Math.max(m, num(q.duration_ms) || 0); }, 0) || 1;
    var items = qs.map(function (q, i) {
      var shape = sqlShape(q.sql);
      var nplus = shapes.get(str(q.connection) + '\u0000' + shape);
      if (nplus == null) nplus = shapes.has(shape) ? shapes.get(shape) : -1;
      var hasBindings = Array.isArray(q.bindings);
      return { q: q, i: i, nplus: nplus, full: hasBindings ? interpolate(q.sql, q.bindings) : str(q.sql), hasBindings: hasBindings };
    });

    var conns = {};
    qs.forEach(function (q) { var c = str(q.connection) || 'default'; conns[c] = (conns[c] || 0) + 1; });
    var slow = qs.filter(function (q) { return (num(q.duration_ms) || 0) >= SLOW_QUERY_MS; }).length;
    var noBindings = items.filter(function (it) { return !it.hasBindings && /\?|\$\d/.test(str(it.q.sql)); }).length;

    var summary = h('div', { class: 'lgdb-qsum' },
      stat(qs.length, qs.length === 1 ? 'query' : 'queries'),
      stat(fmtMs(r.queryMs), 'total time'),
      num(r.duration_ms) ? stat(Math.round((r.queryMs / r.duration_ms) * 100) + '%', 'of request') : null,
      stat(r.dupCount, r.dupCount === 1 ? 'duplicate' : 'duplicates', r.dupCount ? 'warn' : ''),
      stat(r.n_plus_one.length, 'N+1 ' + (r.n_plus_one.length === 1 ? 'pattern' : 'patterns'), r.n_plus_one.length ? 'err' : ''),
      slow ? stat(slow, 'slow (≥' + SLOW_QUERY_MS + 'ms)', 'warn') : null,
      noBindings ? h('span', { class: 'lgdb-qsum-note', title: 'The driver did not report bound values, so placeholders are shown as-is.', text: noBindings === items.length ? 'bindings not captured' : noBindings + ' without bindings' }) : null,
      h('span', { class: 'lgdb-qsum-conns' }, Object.keys(conns).map(function (c) { return h('span', { class: 'lgdb-chip', text: c + ' × ' + conns[c] }); })));

    var wrap = h('div', { class: 'lgdb-pad' }, summary);

    if (r.n_plus_one.length) {
      var box = h('div', { class: 'lgdb-nplus' }, h('div', { class: 'lgdb-nplus-head' },
        h('strong', { text: 'Possible N+1 queries' }),
        h('span', { class: 'lgdb-muted', text: ' — the same statement ran repeatedly with different values; eager-load or batch it.' })));
      r.n_plus_one.forEach(function (g, gi) {
        var btn = h('button', { type: 'button', class: 'lgdb-linkbtn', text: 'show' });
        btn.addEventListener('click', safe(function () { ui.queryFilter = 'nplus:' + gi; renderList(); syncFilters(); }));
        box.appendChild(h('div', { class: 'lgdb-nplus-row' },
          h('span', { class: 'lgdb-badge lgdb-badge-err', text: '×' + (num(g.count) || '?') }),
          h('div', { class: 'lgdb-nplus-sql' }, sqlNode(g.sql),
            h('div', { class: 'lgdb-qmeta' },
              h('span', { text: fmtMs(g.total_ms) + ' total' }),
              g.source ? h('span', { class: 'lgdb-src-file', text: str(g.source) }) : null, btn))));
      });
      wrap.appendChild(box);
    }

    // controls
    var search = h('input', { type: 'search', class: 'lgdb-input', placeholder: 'Filter SQL, source…', value: ui.querySearch, 'aria-label': 'Filter queries' });
    search.addEventListener('input', safe(function () { ui.querySearch = search.value; renderList(); }));
    var filterBtns = h('div', { class: 'lgdb-seg' });
    var filters = [['all', 'All'], ['dup', 'Duplicates'], ['nplus', 'N+1'], ['slow', 'Slow']];
    function syncFilters() {
      Array.prototype.forEach.call(filterBtns.children, function (b) {
        var f = b.getAttribute('data-f');
        b.setAttribute('aria-pressed', ui.queryFilter === f || (f === 'nplus' && ui.queryFilter.indexOf('nplus:') === 0) ? 'true' : 'false');
      });
    }
    filters.forEach(function (f) {
      var b = h('button', { type: 'button', class: 'lgdb-seg-btn', 'data-f': f[0], text: f[1] });
      b.addEventListener('click', safe(function () { ui.queryFilter = f[0]; syncFilters(); renderList(); }));
      filterBtns.appendChild(b);
    });
    syncFilters();
    var sortBtn = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-ghost', text: ui.querySort === 'order' ? 'Sort: execution order' : 'Sort: slowest first' });
    sortBtn.addEventListener('click', safe(function () {
      ui.querySort = ui.querySort === 'order' ? 'slow' : 'order';
      sortBtn.textContent = ui.querySort === 'order' ? 'Sort: execution order' : 'Sort: slowest first';
      renderList();
    }));
    var copyAll = copyButton(function () { return currentList().map(function (it) { return it.full + ';'; }).join('\n'); }, 'Copy all');
    var count = h('span', { class: 'lgdb-muted lgdb-count' });
    wrap.appendChild(h('div', { class: 'lgdb-toolbar' }, h('div', { class: 'lgdb-search' }, icon('search'), search), filterBtns, sortBtn, h('span', { class: 'lgdb-grow' }), count, copyAll));

    var list = h('div', { class: 'lgdb-qlist' });
    wrap.appendChild(list);

    function currentList() {
      var q = ui.querySearch.trim().toLowerCase();
      var f = ui.queryFilter;
      var out = items.filter(function (it) {
        if (f === 'dup' && it.q.duplicate_of == null && !dupTargets.has(it.i)) return false;
        if (f === 'nplus' && it.nplus < 0) return false;
        if (f.indexOf('nplus:') === 0 && String(it.nplus) !== f.slice(6)) return false;
        if (f === 'slow' && (num(it.q.duration_ms) || 0) < SLOW_QUERY_MS) return false;
        if (q && (it.full + ' ' + str(it.q.source) + ' ' + str(it.q.connection)).toLowerCase().indexOf(q) === -1) return false;
        return true;
      });
      if (ui.querySort === 'slow') out.sort(function (a, b) { return (num(b.q.duration_ms) || 0) - (num(a.q.duration_ms) || 0); });
      return out;
    }

    function renderList() {
      list.textContent = '';
      var shown = currentList();
      count.textContent = shown.length === items.length ? '' : shown.length + ' of ' + items.length;
      if (!shown.length) { list.appendChild(h('div', { class: 'lgdb-empty-inline', text: 'No queries match.' })); return; }
      shown.forEach(function (it) { list.appendChild(queryRow(it, dupTargets, maxMs, r.n_plus_one)); });
    }
    renderList();
    return wrap;
  }

  function stat(value, label, tone) {
    return h('span', { class: 'lgdb-qstat' + (tone ? ' lgdb-qstat-' + tone : '') }, h('strong', { text: value }), h('span', { class: 'lgdb-qstat-label', text: label }));
  }

  function queryRow(it, dupTargets, maxMs, groups) {
    var q = it.q;
    var ms = num(q.duration_ms);
    var dupOf = num(q.duplicate_of);
    var tags = [];
    if (dupOf != null) tags.push(h('span', { class: 'lgdb-tag lgdb-tag-warn', title: 'Same SQL and bindings as query #' + (dupOf + 1), text: 'duplicate of #' + (dupOf + 1) }));
    else if (dupTargets.has(it.i)) tags.push(h('span', { class: 'lgdb-tag lgdb-tag-warn', text: 'repeated ×' + (dupTargets.get(it.i) + 1) }));
    if (it.nplus >= 0) tags.push(h('span', { class: 'lgdb-tag lgdb-tag-err', title: 'Part of an N+1 pattern', text: 'N+1 ×' + str(groups[it.nplus].count) }));
    var isSlow = ms != null && ms >= SLOW_QUERY_MS;

    var meter = h('span', { class: 'lgdb-qmeter' }, h('span', { class: 'lgdb-qmeter-fill' + (isSlow ? ' lgdb-slow' : '') }));
    meter.firstChild.style.width = Math.max(2, ((ms || 0) / maxMs) * 100) + '%';

    var row = h('div', { class: 'lgdb-qrow' + (dupOf != null ? ' lgdb-qrow-dup' : '') + (it.nplus >= 0 ? ' lgdb-qrow-nplus' : '') + (isSlow ? ' lgdb-qrow-slow' : '') });
    var main = h('div', { class: 'lgdb-qmain' },
      sqlNode(it.full),
      h('div', { class: 'lgdb-qmeta' },
        h('span', { class: 'lgdb-qdur' + (isSlow ? ' lgdb-text-warn' : ''), text: fmtMs(ms) }), meter,
        q.connection ? h('span', { class: 'lgdb-chip', text: str(q.connection) }) : null,
        q.source ? h('span', { class: 'lgdb-src-file', title: 'Source', text: str(q.source) }) : null,
        tags));
    var details = null;
    var toggleDetails = function () {
      if (details) { details.remove(); details = null; ui.queryOpen.delete(it.i); return; }
      ui.queryOpen.add(it.i);
      details = h('div', { class: 'lgdb-qdetails' },
        h('div', { class: 'lgdb-qd-label', text: 'Statement' }), sqlNode(q.sql),
        h('div', { class: 'lgdb-qd-label', text: 'Bindings' }),
        it.hasBindings ? (q.bindings.length ? h('ol', { class: 'lgdb-bindings' }, q.bindings.map(function (b) { return h('li', null, valueView(b)); })) : h('span', { class: 'lgdb-muted', text: 'none' }))
          : h('span', { class: 'lgdb-muted', text: 'not available' }),
        infoGrid([['Started at', fmtMs(q.start_ms)], ['Duration', fmtMs(ms)], ['Connection', q.connection], ['Source', q.source, 'lgdb-mono']]));
      main.appendChild(details);
    };
    main.addEventListener('click', safe(function (e) {
      if (e.target.closest('button,a') || (window.getSelection && String(window.getSelection()))) return;
      toggleDetails();
    }));
    append(row, [h('span', { class: 'lgdb-qidx', text: '#' + (it.i + 1) }), main, h('div', { class: 'lgdb-qactions' }, copyButton(function () { return it.full; }))]);
    if (ui.queryOpen.has(it.i)) toggleDetails();
    return row;
  }

  // Logs
  function levelRank(l) {
    l = str(l).toUpperCase();
    if (l.indexOf('ERR') === 0 || l === 'FATAL' || l === 'CRITICAL' || l === 'EMERGENCY' || l === 'ALERT' || l === 'PANIC') return 3;
    if (l.indexOf('WARN') === 0) return 2;
    if (l === 'INFO' || l === 'NOTICE') return 1;
    return 0;
  }
  function levelName(l) { return ['DEBUG', 'INFO', 'WARN', 'ERROR'][levelRank(l)]; }

  function panelLogs(r) {
    if (!r.logs.length) return emptyState(r.logCount ? r.logCount + ' log entries were counted but none were recorded.' : 'No log entries for this request.');
    var counts = [0, 0, 0, 0];
    r.logs.forEach(function (l) { counts[levelRank(l.level)]++; });
    var search = h('input', { type: 'search', class: 'lgdb-input', placeholder: 'Filter messages and attributes…', value: ui.logSearch, 'aria-label': 'Filter logs' });
    var seg = h('div', { class: 'lgdb-seg' });
    ['DEBUG', 'INFO', 'WARN', 'ERROR'].forEach(function (lv, i) {
      var b = h('button', { type: 'button', class: 'lgdb-seg-btn lgdb-lv-btn-' + lv.toLowerCase(), 'aria-pressed': ui.logLevels.size === 0 || ui.logLevels.has(lv) ? 'true' : 'false', disabled: counts[i] ? null : true },
        h('span', { class: 'lgdb-lvdot lgdb-lv-' + lv.toLowerCase() }), lv.toLowerCase() + ' ', h('span', { class: 'lgdb-muted', text: counts[i] }));
      b.addEventListener('click', safe(function () {
        if (ui.logLevels.size === 0) ui.logLevels = new Set(['DEBUG', 'INFO', 'WARN', 'ERROR']);
        if (ui.logLevels.has(lv)) ui.logLevels.delete(lv); else ui.logLevels.add(lv);
        if (ui.logLevels.size === 4 || ui.logLevels.size === 0) ui.logLevels = new Set();
        Array.prototype.forEach.call(seg.children, function (x, j) {
          var name = ['DEBUG', 'INFO', 'WARN', 'ERROR'][j];
          x.setAttribute('aria-pressed', ui.logLevels.size === 0 || ui.logLevels.has(name) ? 'true' : 'false');
        });
        renderList();
      }));
      seg.appendChild(b);
    });
    var list = h('div', { class: 'lgdb-logs' });
    search.addEventListener('input', safe(function () { ui.logSearch = search.value; renderList(); }));
    function renderList() {
      list.textContent = '';
      var q = ui.logSearch.trim().toLowerCase();
      var n = 0;
      r.logs.forEach(function (l) {
        var lv = levelName(l.level);
        if (ui.logLevels.size && !ui.logLevels.has(lv)) return;
        var attrs = isObj(l.attrs) ? l.attrs : null;
        if (q && (str(l.message) + ' ' + (attrs ? jsonStr(attrs) : '') + ' ' + str(l.source)).toLowerCase().indexOf(q) === -1) return;
        n++;
        list.appendChild(h('div', { class: 'lgdb-log lgdb-log-' + lv.toLowerCase() },
          h('span', { class: 'lgdb-log-time', text: fmtClock(l.time) }),
          h('span', { class: 'lgdb-lv lgdb-lv-' + lv.toLowerCase(), text: str(l.level || lv).toUpperCase() }),
          h('div', { class: 'lgdb-log-main' },
            h('div', { class: 'lgdb-log-msg' }, marked(str(l.message), q)),
            attrs && Object.keys(attrs).length ? h('div', { class: 'lgdb-attrs' }, Object.keys(attrs).map(function (k) {
              var v = attrs[k];
              var text = scalarText(v);
              return h('span', { class: 'lgdb-attr', title: text.length > 120 ? text : null },
                h('span', { class: 'lgdb-attr-k', text: k }), h('span', { class: 'lgdb-attr-v' }, marked(text.length > 120 ? text.slice(0, 120) + '…' : text, q)));
            })) : null),
          h('span', { class: 'lgdb-src-file lgdb-log-src', text: str(l.source) })));
      });
      if (!n) list.appendChild(h('div', { class: 'lgdb-empty-inline', text: 'No log entries match.' }));
    }
    renderList();
    return h('div', { class: 'lgdb-pad' }, h('div', { class: 'lgdb-toolbar' }, h('div', { class: 'lgdb-search' }, icon('search'), search), seg), list);
  }

  // Errors
  function panelErrors(r) {
    if (!r.errors.length) return emptyState(r.errorCount ? r.errorCount + ' errors were counted but none were recorded.' : 'No errors recorded for this request.');
    var wrap = h('div', { class: 'lgdb-pad lgdb-errors' });
    r.errors.forEach(function (err, i) {
      var stack = arr(err.stack).map(str);
      var head = h('div', { class: 'lgdb-err-head' },
        err.status != null ? h('span', { class: 'lgdb-status lgdb-s-' + statusClass(err.status), text: err.status }) : null,
        err.panic ? h('span', { class: 'lgdb-tag lgdb-tag-err', text: 'panic' }) : null,
        h('code', { class: 'lgdb-err-type', text: str(err.type) || 'error' }),
        h('span', { class: 'lgdb-grow' }),
        copyButton(function () { return str(err.type) + ': ' + str(err.message) + (stack.length ? '\n\n' + stack.join('\n') : ''); }));
      var card = h('div', { class: 'lgdb-err-card' + (err.panic ? ' lgdb-err-panic' : '') }, head, h('div', { class: 'lgdb-err-msg', text: str(err.message) || '(no message)' }));
      if (stack.length) {
        var det = h('details', { class: 'lgdb-stack', open: i === 0 ? true : null });
        det.appendChild(h('summary', { text: 'Stack trace (' + stack.length + ' frames)' }));
        var ol = h('ol', { class: 'lgdb-frames' });
        stack.forEach(function (f) {
          var sp = f.indexOf(' ');
          var loc = sp > 0 ? f.slice(0, sp) : f;
          var fn = sp > 0 ? f.slice(sp + 1) : '';
          var vendor = /(^|\/)(go\.laravel\.com|runtime|net\/http|golang\.org|github\.com|internal|reflect)\//.test(loc) || /^(runtime|net\/http|reflect)\./.test(fn);
          ol.appendChild(h('li', { class: vendor ? 'lgdb-frame-vendor' : 'lgdb-frame-app' }, h('span', { class: 'lgdb-frame-fn', text: fn || loc }), fn ? h('span', { class: 'lgdb-frame-loc', text: loc }) : null));
        });
        det.appendChild(ol);
        card.appendChild(det);
      }
      wrap.appendChild(card);
    });
    return wrap;
  }

  // Inertia
  function panelInertia(r) {
    var ine = r.inertia;
    if (!ine) return emptyState('Not an Inertia response.', 'Inertia data appears for Inertia page loads, visits and partial reloads.');
    var deferred = obj(ine.deferred);
    var defEl = Object.keys(deferred).length ? h('span', { class: 'lgdb-chips-inline' }, Object.keys(deferred).map(function (g) {
      return h('span', { class: 'lgdb-chip', title: 'group ' + g }, h('span', { class: 'lgdb-muted', text: g + ':' }), arr(deferred[g]).map(str).join(', '));
    })) : null;
    var partial = ine.partial ? (Array.isArray(ine.partial) ? ine.partial.join(', ') : str(ine.partial)) : '';
    var head = infoGrid([
      ['Component', h('code', { class: 'lgdb-component', text: str(ine.component) || '–' })],
      ['URL', ine.url, 'lgdb-mono'],
      ['Version', ine.version, 'lgdb-mono'],
      ['Partial reload', partial ? h('span', { class: 'lgdb-tag lgdb-tag-info', text: partial }) : 'no'],
      ['Deferred props', defEl || 'none'],
    ]);
    var props = ine.props;
    var propsJson = jsonStr(props, 2);
    var search = h('input', { type: 'search', class: 'lgdb-input', placeholder: 'Search props (keys and values)…', value: ui.propsSearch, 'aria-label': 'Search props' });
    var treeBox = h('div', { class: 'lgdb-box lgdb-props' });
    var timer = null;
    function renderTree() {
      treeBox.textContent = '';
      if (props == null) { treeBox.appendChild(h('div', { class: 'lgdb-empty-inline', text: 'No props.' })); return; }
      treeBox.appendChild(jsonTree(props, { expand: ui.propsExpand, search: ui.propsSearch }));
    }
    search.addEventListener('input', safe(function () {
      clearTimeout(timer);
      timer = setTimeout(safe(function () { ui.propsSearch = search.value; renderTree(); }), 150);
    }));
    var expandBtn = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-ghost', text: 'Expand all' });
    expandBtn.addEventListener('click', safe(function () { ui.propsExpand = 50; renderTree(); }));
    var collapseBtn = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-ghost', text: 'Collapse' });
    collapseBtn.addEventListener('click', safe(function () { ui.propsExpand = 1; renderTree(); }));
    var keys = isObj(props) ? Object.keys(props) : [];
    renderTree();
    return h('div', { class: 'lgdb-pad' }, head,
      h('div', { class: 'lgdb-toolbar' },
        h('h3', { class: 'lgdb-h3', text: 'Props' }),
        h('span', { class: 'lgdb-muted', text: keys.length + ' top-level · ' + fmtBytes(propsJson.length) }),
        h('div', { class: 'lgdb-search' }, icon('search'), search), expandBtn, collapseBtn,
        h('span', { class: 'lgdb-grow' }), copyButton(propsJson, 'Copy JSON')),
      treeBox);
  }

  // Session / User / Runtime
  function panelSession(r) {
    if (!r.session) return emptyState('No session for this request.', 'Bare routes and API routes usually run without a session.');
    if (!Object.keys(r.session).length) return emptyState('The session is empty.');
    return h('div', { class: 'lgdb-pad' }, kvTable(r.session));
  }

  function panelUser(r) {
    var u = r.user;
    if (!u) return emptyState('Guest', 'No authenticated user on this request.');
    var name = str(u.name || u.email || u.id);
    var card = h('div', { class: 'lgdb-user' },
      h('span', { class: 'lgdb-avatar', text: name.trim().charAt(0).toUpperCase() || '?' }),
      h('div', null,
        h('div', { class: 'lgdb-user-name', text: name }),
        h('div', { class: 'lgdb-muted' }, u.email && u.email !== name ? str(u.email) + ' · ' : '', 'id ', h('code', { text: str(u.id) }))));
    return h('div', { class: 'lgdb-pad' }, card, kvTable(u));
  }

  function panelRuntime(r) {
    var rt = r.runtime;
    var known = {
      go_version: 'Go version', laravel_version: 'Laravel for Go', app_env: 'Environment', goroutines: 'Goroutines',
      memory_bytes: 'Memory (heap alloc during request)', gc_runs: 'GC runs',
    };
    var t = h('table', { class: 'lgdb-kv' });
    var tb = h('tbody');
    Object.keys(known).forEach(function (k) {
      if (rt[k] == null) return;
      tb.appendChild(h('tr', null, h('th', { text: known[k] }), h('td', null, k === 'memory_bytes' ? h('span', { class: 'lgdb-val', text: fmtBytes(rt[k]) + ' (' + rt[k] + ' bytes)' }) : valueView(rt[k]))));
    });
    Object.keys(rt).forEach(function (k) {
      if (known[k]) return;
      tb.appendChild(h('tr', null, h('th', { text: k }), h('td', null, valueView(rt[k]))));
    });
    tb.appendChild(h('tr', null, h('th', { text: 'Toolbar' }), h('td', null, h('span', { class: 'lgdb-val', text: 'laravel-go-debugbar.js ' + VERSION }))));
    t.appendChild(tb);
    var wrap = h('div', { class: 'lgdb-pad' });
    var b = r.boot;
    if (b) {
      var started = parseDate(b.started_at);
      var g = infoGrid([
        ['Boot (process start → ready)', num(b.ready_ms) != null ? fmtMs(b.ready_ms) : ''],
        ['Started at', started ? started.toLocaleString() : ''],
        ['Uptime', num(b.uptime_s) != null ? fmtUptime(b.uptime_s) : ''],
        ['First request', b.first_request == null ? '' : b.first_request ? 'yes (boot ran just before it)' : 'no'],
      ]);
      wrap.appendChild(h('div', { class: 'lgdb-section-title' }, icon('power'), h('h3', { class: 'lgdb-h3', text: 'Process' })));
      wrap.appendChild(g);
      wrap.appendChild(h('div', { class: 'lgdb-section-title' }, icon('cpu'), h('h3', { class: 'lgdb-h3', text: 'Runtime' })));
    }
    wrap.appendChild(t);
    return wrap;
  }

  // History
  var pollTimer = null;
  function stopHistoryPoll() {
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
  }

  function fetchHistory(incremental) {
    if (ui.historyLoading) return Promise.resolve();
    ui.historyLoading = true;
    var newest = incremental && ui.historyRows && ui.historyRows.length ? ui.historyRows[0].id : '';
    var qs = newest ? '?after=' + encodeURIComponent(newest) + '&limit=50' : '?limit=50';
    return apiFetch('/requests' + qs)
      .then(function (res) {
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.json();
      })
      .then(function (data) {
        var list = arr(data && data.requests).filter(function (x) { return isObj(x) && x.id; });
        if (newest) {
          var seen = new Set(ui.historyRows.map(function (x) { return x.id; }));
          ui.historyRows = list.filter(function (x) { return !seen.has(x.id); }).concat(ui.historyRows).slice(0, 200);
        } else ui.historyRows = list;
        ui.historyErr = '';
      })
      .catch(function (err) {
        ui.historyErr = err && err.name === 'AbortError' ? 'The debugbar API did not answer in time.' : str(err && err.message || err);
      })
      .finally(function () {
        ui.historyLoading = false;
        if (st.open && st.tab === 'history' && !st.collapsed) renderPanel();
      });
  }

  function panelHistory() {
    var wrap = h('div', { class: 'lgdb-pad' });
    var refresh = h('button', { type: 'button', class: 'lgdb-btn' }, icon('refresh'), h('span', { text: 'Refresh' }));
    refresh.addEventListener('click', safe(function () { fetchHistory(false); }));
    var auto = h('button', { type: 'button', class: 'lgdb-seg-btn lgdb-toggle', 'aria-pressed': ui.historyAuto ? 'true' : 'false', title: 'Poll for new requests every 2 seconds' }, h('span', { class: 'lgdb-toggle-dot' }), 'Auto-refresh');
    auto.addEventListener('click', safe(function () { ui.historyAuto = !ui.historyAuto; renderPanel(); }));
    var clear = h('button', { type: 'button', class: 'lgdb-btn lgdb-btn-danger' + (ui.historyClearArm ? ' lgdb-armed' : '') }, icon('trash'), h('span', { text: ui.historyClearArm ? 'Click again to clear' : 'Clear' }));
    clear.addEventListener('click', safe(function () {
      if (!ui.historyClearArm) {
        ui.historyClearArm = true;
        renderPanel();
        setTimeout(function () { if (ui.historyClearArm) { ui.historyClearArm = false; if (st.tab === 'history') renderPanel(); } }, 3000);
        return;
      }
      ui.historyClearArm = false;
      apiFetch('/requests', { method: 'DELETE' }).then(function (res) {
        if (!res.ok && res.status !== 204) throw new Error('HTTP ' + res.status);
        ui.historyRows = [];
        ui.historyErr = '';
      }).catch(function (err) { ui.historyErr = 'Clearing failed: ' + str(err && err.message || err); })
        .finally(function () { if (st.tab === 'history') renderPanel(); });
    }));
    var rows = ui.historyRows;
    wrap.appendChild(h('div', { class: 'lgdb-toolbar' }, refresh, auto,
      ui.historyLoading ? h('span', { class: 'lgdb-muted' }, h('span', { class: 'lgdb-spinner' }), ' loading') : null,
      h('span', { class: 'lgdb-grow' }),
      rows ? h('span', { class: 'lgdb-muted', text: rows.length + ' request' + (rows.length === 1 ? '' : 's') }) : null, clear));
    if (ui.historyErr) wrap.appendChild(h('div', { class: 'lgdb-callout lgdb-callout-err', text: 'Could not load history: ' + ui.historyErr }));

    if (rows == null) {
      if (!ui.historyLoading) fetchHistory(false);
      wrap.appendChild(h('div', { class: 'lgdb-empty' }, h('span', { class: 'lgdb-spinner' }), ' Loading history…'));
    } else if (!rows.length) {
      wrap.appendChild(h('div', { class: 'lgdb-empty', text: 'No requests recorded yet.' }));
    } else {
      var t = h('table', { class: 'lgdb-table lgdb-history' });
      t.appendChild(h('thead', null, h('tr', null, ['Time', 'Method', 'Path', 'Status', 'Duration', 'Queries', 'Logs', 'Errors', 'Memory', 'Kind', 'Route'].map(function (c) { return h('th', { text: c }); }))));
      var tb = h('tbody');
      rows.forEach(function (s) {
        var tr = h('tr', { class: s.id === shownId ? 'lgdb-active' : null, title: s.id, tabindex: '0' },
          h('td', { class: 'lgdb-mono lgdb-muted', title: str(s.time), text: fmtClock(s.time) }),
          h('td', null, h('span', { class: 'lgdb-method', text: str(s.method) })),
          h('td', { class: 'lgdb-mono lgdb-hist-path', text: str(s.path) }),
          h('td', null, h('span', { class: 'lgdb-status lgdb-s-' + statusClass(s.status), text: str(s.status) })),
          h('td', { class: 'lgdb-num', text: fmtMs(s.duration_ms) }),
          h('td', { class: 'lgdb-num' }, str(s.queries != null ? s.queries : ''), num(s.query_ms) != null ? h('span', { class: 'lgdb-muted', text: ' · ' + fmtMs(s.query_ms) }) : null),
          h('td', { class: 'lgdb-num', text: str(s.logs != null ? s.logs : '') }),
          h('td', { class: 'lgdb-num' }, s.errors ? h('span', { class: 'lgdb-badge lgdb-badge-err', text: s.errors }) : h('span', { class: 'lgdb-muted', text: '0' })),
          h('td', { class: 'lgdb-num', text: num(s.memory_bytes) != null ? fmtBytes(s.memory_bytes) : '' }),
          h('td', null, s.kind ? h('span', { class: 'lgdb-tag', text: str(s.kind) }) : null),
          h('td', { class: 'lgdb-muted lgdb-hist-route', text: str(s.route) }));
        var open = safe(function () {
          addEntry({ id: s.id, method: str(s.method), path: str(s.path), status: num(s.status), duration: num(s.duration_ms), source: findEntry(s.id) ? undefined : 'history' });
          st.tab = 'request';
          persist();
          show(s.id);
        });
        tr.addEventListener('click', open);
        tr.addEventListener('keydown', function (e) { if (e.key === 'Enter') open(); });
        tb.appendChild(tr);
      });
      t.appendChild(tb);
      wrap.appendChild(h('div', { class: 'lgdb-table-wrap' }, t));
    }
    if (ui.historyAuto) {
      pollTimer = setInterval(safe(function () {
        if (document.hidden || !st.open || st.tab !== 'history') return;
        fetchHistory(true);
      }), 2000);
    }
    return wrap;
  }

  // ------------------------------------------------------------------ init

  function init() {
    build();
    if (cfg.id) {
      addEntry({ id: cfg.id, source: 'page', method: '', path: location.pathname + location.search, seen: true });
      show(cfg.id, 'page');
    } else {
      render();
    }
    try {
      new MutationObserver(safe(applyTheme)).observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'data-theme'] });
    } catch (_) { /* ignore */ }
    window.addEventListener('resize', safe(function () {
      if (st.open) panelEl.style.height = clampHeight(st.height) + 'px';
    }));
  }

  var api = {
    __loaded: true,
    version: VERSION,
    show: safe(function (id) { show(id); }),
    open: safe(function (tab) {
      if (tab && TABS.some(function (t) { return t.id === tab; })) st.tab = tab;
      st.open = true; st.collapsed = false; persist(); render();
    }),
    close: safe(function () { st.open = false; persist(); render(); }),
    collapse: safe(function () { st.collapsed = true; persist(); render(); }),
    expand: safe(function () { st.collapsed = false; persist(); render(); }),
    track: safe(function (id, info) { onTracked(Object.assign({ id: str(id), url: location.href, method: 'GET' }, info || {})); }),
    requests: function () { return entries.map(function (e) { return Object.assign({}, e); }); },
    current: function () { return shownId; },
  };

  try {
    wrapFetch();
    wrapXHR();
    window.LaravelGoDebugbar = api;
    if (document.body) init();
    else document.addEventListener('DOMContentLoaded', safe(init));
  } catch (e) {
    report(e);
  }
})();
