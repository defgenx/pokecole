'use strict';

/* Administration — the parent's control room.
   Everything reads and writes one player's save (var/players/<id>.json, the
   one picked in the player bar) through /api/admin/*: check the
   progression, spot what is fragile, rename the child, replay or skip an
   episode, fix the Pokédex, or wipe the save and start over. */

const $ = (s, r = document) => r.querySelector(s);
const el = (tag, attrs, ...kids) => {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === 'class') n.className = v;
    else if (k.startsWith('on')) n.addEventListener(k.slice(2), v);
    else if (v !== null && v !== undefined && v !== false) n.setAttribute(k, v);
  }
  for (const kid of kids.flat()) if (kid != null && kid !== false) n.append(kid instanceof Node ? kid : String(kid));
  return n;
};

// The sidebar, by group (README « Administration »): id, icon, title, group, subtitle.
const TABS = [
  ['dashboard', '📊', 'Tableau de bord', 'Suivi', 'L\'essentiel de sa semaine, en un coup d\'œil'],
  ['stats', '📈', 'Statistiques', 'Suivi', 'Temps de jeu, réussite, temps de réponse, jour par jour'],
  ['episodes', '🗺️', 'Parcours', 'Suivi', 'Les routes, région par région : étoiles, déblocage, rejouer'],
  ['items', '🧠', 'Révisions', 'Suivi', 'Ce qui tient et ce qui coince, du plus fragile au plus solide'],
  ['exams', '🎓', 'Examens', 'Suivi', 'Les examens surprises et leur bulletin'],
  ['fluency', '📖', 'Lecture à voix haute', 'Suivi', 'Le test d\'une minute, assis à côté de lui'],
  ['pokedex', '📘', 'Pokédex', 'Collection', 'Ses Pokémon, attrapés ou non'],
  ['studio', '🎙', 'Studio voix', 'Voix', 'Ta propre voix sur n\'importe quelle phrase du jeu'],
  ['rules', '⚙️', 'Règles du jeu', 'Réglages', 'Déblocage, vies, limite du jour, police de lecture'],
  ['games', '🎮', 'Jeux, objets, déblocages', 'Réglages', 'Records, Tour, objets du sac, canne à pêche et mini-jeux à ouvrir'],
  ['player', '👤', 'Joueur', 'Réglages', 'Prénom, code privé, remise à zéro'],
];

// player: whose save the page shows and acts on (every admin call carries it).
// tab: the page shown, remembered on this device.
// /admin/studio opens straight on the studio (the old studio address).
const savedTab = /\/admin\/studio\/?$/.test(location.pathname) ? 'studio'
  : (() => { try { return localStorage.getItem('admin-tab'); } catch (_) { return null; } })();
const state = { sum: null, tab: TABS.some((t) => t[0] === savedTab) ? savedTab : 'dashboard', players: [], player: null };

/* The two adventures (README « Deux mondes, deux réglages »): the follow-up
   pages show both together or one at a time. world: all | lecture | calcul,
   remembered on this device. */
const WORLDS = [['all', 'Tout'], ['lecture', '📖 Lecture'], ['calcul', '🔢 Calcul']];
const WORLD_TABS = new Set(['dashboard', 'stats', 'episodes', 'items']);
state.world = (() => {
  try { const w = localStorage.getItem('admin-world'); return WORLDS.some((x) => x[0] === w) ? w : 'all'; } catch (_) { return 'all'; }
})();
// inWorld: does this episode, item or kind (anything with a .world) show now?
const inWorld = (x) => state.world === 'all' || (x.world || 'lecture') === state.world;
const episodes = () => (state.sum.episodes || []).filter(inWorld);
const hasCalcul = () => (state.sum.episodes || []).some((e) => e.world === 'calcul');

/* ------------------------------------------------------------------ api --- */

// withPlayer adds ?player= to an admin call: the page acts on one save.
function withPlayer(path) {
  if (!state.player) return path;
  return `${path}${path.includes('?') ? '&' : '?'}player=${encodeURIComponent(state.player)}`;
}

async function loadPlayers() {
  const res = await fetch('api/admin/players');
  if (!res.ok) throw new Error(await res.text());
  state.players = (await res.json()).players || [];
  if (!state.players.some((p) => p.id === state.player)) state.player = state.players.length ? state.players[0].id : null;
}

async function load() {
  await loadPlayers();
  const res = await fetch(withPlayer('api/admin/summary'));
  if (!res.ok) throw new Error(await res.text());
  state.sum = await res.json();
}

async function post(path, body) {
  const res = await fetch(path.startsWith('api/admin/players') ? path : withPlayer(path), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body || {}),
  });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

// act runs an admin action then reloads, so the page always shows server truth.
async function act(path, body) {
  try {
    await post(path, body);
    await load();
    render();
  } catch (err) {
    warn(`Action impossible : ${err.message}`);
  }
}

/* ---------------------------------------------------------------- render --- */

function warn(msg) {
  const n = $('#warn');
  n.hidden = false;
  n.textContent = msg;
}

function fmtDate(iso) {
  if (!iso || iso.startsWith('0001')) return 'jamais';
  const d = new Date(iso);
  return d.toLocaleDateString('fr-FR', { day: 'numeric', month: 'short' }) +
    ' ' + d.toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });
}

function tally() {
  const tab = TABS.find((t) => t[0] === state.tab);
  $('#page-title').textContent = `${tab[1]} ${tab[2]}`;
  $('#tally').textContent = `${state.sum.name} — ${tab[4]}`;
  document.title = `${tab[2]} · ${state.sum.name} — Pokécole`;
}

function tabs() {
  const nav = $('#tabs');
  nav.innerHTML = '';
  let group = '';
  TABS.forEach(([id, icon, label, g]) => {
    if (g !== group) {
      group = g;
      nav.append(el('div', { class: 'side-label' }, g));
    }
    nav.append(el('button', {
      class: `nav-item ${state.tab === id ? 'on' : ''}`,
      onclick: () => {
        state.tab = id;
        try { localStorage.setItem('admin-tab', id); } catch (_) {}
        // The address follows the page, so the studio's link can be shared.
        history.replaceState(null, '', id === 'studio' ? 'admin/studio' : 'admin');
        render();
        window.scrollTo(0, 0);
      },
    }, el('span', { class: 'nav-icon' }, icon), label));
  });
  // On a phone the menu is one row that scrolls sideways: keep the page shown in view.
  requestAnimationFrame(() => {
    const on = $('.nav-item.on', nav);
    if (on && nav.scrollWidth > nav.clientWidth) nav.scrollLeft = on.offsetLeft - 12;
  });
}

// labelTables gives each cell its column's name (data-label), which a phone
// shows once the table's rows become cards (admin.css).
function labelTables(root) {
  root.querySelectorAll('table.rec-table').forEach((t) => {
    const head = [...t.querySelectorAll('tr:first-child th')].map((th) => th.textContent.trim());
    t.querySelectorAll('tr').forEach((tr) => [...tr.children].forEach((td, i) => {
      if (td.tagName === 'TD' && head[i]) td.dataset.label = head[i];
    }));
  });
}

// headTools: the page header's actions — the save as a file, to keep or compare.
function headTools() {
  const box = $('#head-tools');
  box.innerHTML = '';
  if (WORLD_TABS.has(state.tab) && hasCalcul()) {
    box.append(segmented(WORLDS, state.world, (w) => {
      state.world = w;
      try { localStorage.setItem('admin-world', w); } catch (_) {}
      render();
    }));
  }
  box.append(el('button', {
    class: 'btn ghost',
    title: 'Télécharger tout ce que montre cette page (progression, statistiques) en JSON',
    onclick: () => {
      const blob = new Blob([JSON.stringify(state.sum, null, 2)], { type: 'application/json' });
      const a = el('a', { href: URL.createObjectURL(blob), download: `pokecole-${state.sum.name}-${new Date().toISOString().slice(0, 10)}.json` });
      document.body.append(a);
      a.click();
      a.remove();
    },
  }, '📥 Exporter'));
}

// settingsPage shows one Réglages page: dangerTab builds every settings
// section (they share one save call), each tagged with its data-page.
function settingsPage(list, page) {
  const all = el('div');
  dangerTab(all);
  [...all.children].filter((n) => n.dataset.page === page).forEach((n) => list.append(n));
}

function statCards() {
  const s = state.sum;
  return el('div', { class: 'statrow' },
    el('div', { class: 'stat' }, el('b', {}, s.name), el('span', {}, 'dresseur')),
    el('div', { class: 'stat' }, el('b', {}, `⭐ ${s.stars}`), el('span', {}, 'étoiles')),
    el('div', { class: 'stat' }, el('b', {}, `🔥 ${s.streak}`), el('span', {}, `série (dernier jour : ${s.last_day || '—'})`)),
    el('div', { class: 'stat' }, el('b', {}, fmtDate(s.updated_at)), el('span', {}, 'dernière sauvegarde')),
  );
}

function episodesTab(list) {
  list.append(statCards());
  const overrides = (state.sum.settings && state.sum.settings.episode_stars) || {};
  list.append(el('p', { style: 'color:#6a7180;font-size:13px' },
    '« ★ pour la suite » : les étoiles que CET épisode doit avoir pour débloquer le suivant — ' +
    'par défaut la règle de son monde (Règles du jeu), ajustable épisode par épisode.'));
  let region = null;
  episodes().forEach((e) => {
    // A header per region, with how much of it is done.
    if (e.region !== region) {
      region = e.region;
      const eps = state.sum.episodes.filter((x) => x.region === region);
      const done = eps.filter((x) => x.completions > 0).length;
      list.append(el('div', { class: 'region-head' },
        el('b', {}, region),
        el('span', { class: 'progress' }, el('i', { style: `width:${(done / eps.length) * 100}%` })),
        el('small', {}, `${done} / ${eps.length}`)));
    }
    const stars = e.completions > 0 ? '★'.repeat(e.best_stars) + '☆'.repeat(Math.max(0, 5 - e.best_stars)) : '';

    // The per-episode unlock threshold, overriding the global policy.
    const sel = el('select', { class: 'small', title: '★ que cet épisode doit avoir pour débloquer le suivant' },
      [['', `règle du monde (${'★'.repeat(state.sum.rules[e.world].min_stars) || 'terminer'})`],
       ['0', 'terminer suffit'], ['1', '★ requis'], ['2', '★★ requis'], ['3', '★★★ requis'], ['4', '★★★★ requis'], ['5', '★★★★★ requis']]
        .map(([v, label]) => {
          const o = el('option', { value: v }, label);
          if (String(overrides[e.id] ?? '') === v) o.selected = true;
          return o;
        }),
    );
    sel.addEventListener('change', () =>
      act(`api/admin/episodes/${e.id}/stars`, { min_stars: sel.value === '' ? -1 : Number(sel.value) }));

    list.append(el('div', { class: 'row' },
      el('div', { class: 'txt' },
        el('b', {}, `${e.legendary ? '★ ' : ''}${e.title}${e.badge ? ` · 🎖 ${e.badge}` : ''}`),
        el('small', {}, e.unlocked
          ? `${e.completions} partie${e.completions > 1 ? 's' : ''} · dernière : ${fmtDate(e.last_played)}`
          : 'verrouillé — termine les épisodes précédents'),
      ),
      el('span', { class: 'stars' }, stars),
      sel,
      el('button', {
        class: 'small',
        disabled: e.completions === 0,
        title: 'Efface les stats de cet épisode ; ses étoiles quittent le total et se regagnent en le rejouant',
        onclick: () => act(`api/admin/episodes/${e.id}/reset`),
      }, '↺ Rejouer comme neuf'),
      el('button', {
        class: 'small',
        disabled: e.completions > 0,
        title: 'Débloque la suite et remplit le Pokédex comme une vraie victoire',
        onclick: () => act(`api/admin/episodes/${e.id}/complete`),
      }, '✓ Marquer terminé'),
      el('span', { class: 'meta' }, e.id),
    ));
  });
}

// itemLabel writes a review key the way a parent reads it: "add:3+4" → 3 + 4.
function itemLabel(id) {
  const i = id.indexOf(':');
  const kind = id.slice(0, i), rest = id.slice(i + 1);
  const read = { son: '🔊 ', syl: '🔤 ', mot: '📖 ', phrase: '📝 ' }[kind];
  if (read) return read + rest;
  // The keys' formats are curriculum/maths.go's generators; decimals are in thousandths.
  const n = rest.split(/[^\d]+/).filter(Boolean);
  const dec = (m) => { const v = Number(m); const f = String(v % 1000).padStart(3, '0').replace(/0+$/, ''); return f ? `${Math.floor(v / 1000)},${f}` : String(Math.floor(v / 1000)); };
  const most = () => (rest.startsWith('max') ? 'le plus grand' : 'le plus petit');
  const suite = () => {
    const [a, b, hole] = n.map(Number);
    return 'suite ' + [0, 1, 2, 3].map((i) => (i === hole ? '?' : a + i * (b - a))).join(', ');
  };
  const calc = {
    add: () => `${n[0]} + ${n[1]}`, sub: () => `${n[0]} − ${n[1]}`, cpl: () => `${n[0]} + ? = ${n[1]}`,
    dbl: () => `${n[0]} + ${n[0]}`, moit: () => `moitié de ${n[0]}`, mul: () => `${n[0]} × ${n[1]}`,
    div: () => `${n[0]} ÷ ${n[1]}`, cpt: () => `compter ${n[0]}`, nb: () => `nombre dicté : ${n[0]}`,
    mon: () => `monnaie : ${n[0]} €`, hr: () => `heure : ${n[0]} h${n[1] === '00' ? '' : ` ${n[1]}`}`,
    diz: () => `dizaines et unités : ${n[0]}`, pb: () => `problème ${rest}`,
    cmp: () => `${most()} : ${n.join(', ')}`, suite,
    mult: () => `un multiple de ${n[0]} : ${n[1]}`, divr: () => `${n[0]} ÷ ${n[1]}, avec le reste`,
    frac: () => `la fraction ${n[0]}/${n[1]}`, fde: () => `${n[0]}/${n[1]} de ${n[2]}`,
    fadd: () => `${n[0]}/${n[2]} + ${n[1]}/${n[2]}`, fdec: () => `${n[0]}/${n[1]} en nombre décimal`,
    dcmp: () => `${most()} : ${n.map(dec).join(' ; ')}`,
    dadd: () => `${dec(n[0])} + ${dec(n[1])}`, dsub: () => `${dec(n[0])} − ${dec(n[1])}`,
    dmul: () => `${dec(n[0])} × ${n[1]}`, ddiv: () => `${dec(n[0])} ÷ ${n[1]}`,
    pct: () => `${n[0]} % de ${n[1]}`, piste: () => `placer ${rest} sur la droite graduée`,
  }[kind];
  return '🔢 ' + (calc ? calc() : id);
}

// A fact is the same both ways round (3 + 4, 4 + 3): the weaker one speaks.
function factOf(byId, keys) {
  return keys.map((k) => byId[k]).filter(Boolean).sort((a, b) => a.box - b.box)[0];
}

/* factTable: every sum or product of a table as one cell, coloured by its
   review box — what a list of keys cannot show at a glance. */
function factTable(title, sign, from, to, byId, keysFor) {
  const range = Array.from({ length: to - from + 1 }, (_, i) => from + i);
  let seen = 0;
  const rows = range.map((a) => el('tr', {}, el('th', {}, a), range.map((b) => {
    const it = factOf(byId, keysFor(a, b));
    if (it) seen++;
    return el('td', {
      class: it ? `box${it.box}` : '',
      title: it ? `${a} ${sign} ${b} : boîte ${it.box}, ${it.correct}/${it.seen} réussi${it.correct > 1 ? 's' : ''}` : `${a} ${sign} ${b} : pas encore vu`,
    }, it ? keysFor(a, b).result : '');
  })));
  if (!seen) return null;
  return el('div', { class: 'facts' },
    el('h3', {}, title),
    el('table', {}, el('tr', {}, el('th', {}, sign), range.map((b) => el('th', {}, b))), rows));
}

function factTables(items) {
  const byId = Object.fromEntries(items.map((it) => [it.id, it]));
  const keys = (list, result) => Object.assign(list, { result });
  const add = factTable('Les additions', '+', 0, 10, byId,
    (a, b) => keys([`add:${a}+${b}`, `add:${b}+${a}`, ...(a === b ? [`dbl:${a}`] : [])], a + b));
  const mul = factTable('Les tables de multiplication', '×', 1, 10, byId,
    (a, b) => keys([`mul:${a}x${b}`, `mul:${b}x${a}`], a * b));
  if (!add && !mul) return null;
  return el('div', { class: 'facts-wrap' }, add, mul,
    el('p', { class: 'facts-key' },
      el('i', { class: 'box0' }), 'raté', el('i', { class: 'box2' }), 'en cours', el('i', { class: 'box4' }), 'acquis',
      el('i', {}), 'pas encore vu'));
}

/* printSheet: tonight's paper practice — the weakest things to reread aloud
   and the weakest calculations to write, one page. */
const SHEET_CALC = new Set(['add', 'sub', 'cpl', 'dbl', 'moit', 'mul', 'div']);
function printSheet(items) {
  const weak = items.filter((it) => it.box < 3);
  const kind = (it) => it.id.slice(0, it.id.indexOf(':'));
  const text = (it) => it.id.slice(it.id.indexOf(':') + 1);
  const pick = (k, n) => weak.filter((it) => kind(it) === k).slice(0, n).map(text);
  const syl = pick('syl', 10), mot = pick('mot', 12), phrase = pick('phrase', 4);
  const calc = weak.filter((it) => SHEET_CALC.has(kind(it))).slice(0, 12)
    .map((it) => itemLabel(it.id).replace('🔢 ', '')).map((c) => (c.includes('=') ? c.replace('?', '____') : `${c} = ____`));
  const part = (title, cls, lines) => lines.length
    ? el('section', {}, el('h2', {}, title), el('div', { class: cls }, lines.map((l) => el('span', {}, l)))) : null;
  const sheet = el('div', { class: 'print-sheet' },
    el('h1', {}, `La fiche de ${state.sum.name}`),
    el('p', {}, `${new Date().toLocaleDateString('fr-FR', { weekday: 'long', day: 'numeric', month: 'long' })} — à lire à voix haute, puis à calculer au crayon.`),
    part('Je lis les syllabes', 'sheet-big', syl),
    part('Je lis les mots', 'sheet-big', mot),
    part('Je lis les phrases', 'sheet-lines', phrase),
    part('Je calcule', 'sheet-calc', calc));
  // Safari on a tablet may never fire afterprint: the last sheet goes here.
  document.querySelectorAll('.print-sheet').forEach((n) => n.remove());
  document.body.append(sheet);
  window.addEventListener('afterprint', () => sheet.remove(), { once: true });
  window.print();
}

function itemsTab(list) {
  const items = (state.sum.items || []).filter(inWorld);
  if (!items.length) {
    list.append(el('p', { style: 'color:#6a7180' }, 'Aucune révision enregistrée pour le moment.'));
    return;
  }
  list.append(el('p', { style: 'color:#6a7180;font-size:13px' },
    'Classés du plus fragile au plus solide (boîte 0 = vu mais raté, boîte 4 = acquis). ' +
    'Les éléments « à revoir » reviendront en échauffement de la prochaine séance.'),
  el('p', {}, el('button', {
    class: 'small',
    disabled: !items.some((it) => it.box < 3),
    title: 'Une page : ce qui coince, à relire à voix haute et à calculer au crayon',
    onclick: () => printSheet(items),
  }, '🖨️ Fiche à imprimer')));
  const tables = factTables(items);
  if (tables) list.append(tables);
  items.forEach((it) => {
    const pct = it.seen ? Math.round((it.correct / it.seen) * 100) : 0;
    list.append(el('div', { class: 'row' },
      el('div', { class: 'txt' },
        el('b', {}, itemLabel(it.id)),
        el('small', {}, `${it.correct}/${it.seen} réussi${it.correct > 1 ? 's' : ''} · vu le ${fmtDate(it.last_seen)}`),
      ),
      el('span', { class: `itembar ${it.box < 2 ? 'weak' : ''}` },
        el('i', { style: `width:${(it.box / 4) * 100}%` })),
      el('span', { class: 'meta' }, `boîte ${it.box}`),
      el('span', { class: 'meta' }, it.due ? 'à revoir' : ''),
      el('span', { class: 'meta' }, `${pct} %`),
    ));
  });
}

/* The surprise exams (data/events.json): each one's condition, today's
   draw, and the last attempt section by section — the report card that says
   which sounds hold. "Aujourd'hui" puts it on the map now. */
const SECTION_NAMES = { son: 'Sons', syl: 'Syllabes', mot: 'Mots', phrase: 'Phrases' };

function examsTab(list) {
  const exams = state.sum.exams || [];
  list.append(el('p', { style: 'color:#6a7180;font-size:13px' },
    'Un examen surprise apparaît sur la carte (🎓) certains jours, une fois son épisode terminé. ' +
    'Une seule réponse par question ; réussi, il donne son Pokémon et ne revient plus. ' +
    'Les réponses fausses repartent en révision.'));
  if (!exams.length) list.append(el('p', {}, 'Aucun examen dans data/events.json.'));
  exams.forEach((x) => {
    const r = x.record || {};
    const sections = Object.keys(SECTION_NAMES).filter((k) => (r.sections || {})[k])
      .map((k) => `${SECTION_NAMES[k]} ${r.sections[k][0]}/${r.sections[k][1]}`).join(' · ');
    const status = r.passed ? `✅ réussi (meilleur ${r.best} %)`
      : r.attempts ? `❌ ${r.attempts} essai${r.attempts > 1 ? 's' : ''}, dernier ${r.last} % (il faut ${x.pass} %)`
      : x.eligible ? 'pas encore tenté' : `🔒 après l'épisode ${x.after}`;
    const call = r.passed ? '' : el('button', {
      class: 'btn',
      onclick: () => act(`api/admin/events/${x.today ? 'none' : x.id}/today`),
    }, x.today ? 'Retirer de la carte' : 'Faire apparaître aujourd\'hui');
    list.append(el('div', { class: 'row' },
      el('img', { src: `sprites/art/${x.pokemon}.png`, alt: '', style: 'width:40px;height:40px;object-fit:contain' }),
      el('div', { class: 'txt' },
        el('b', {}, `${x.today ? '🎓 ' : ''}${x.title}`),
        el('small', { style: 'display:block' }, status),
        sections ? el('small', { style: 'display:block' }, `Dernier essai, le ${fmtDate(r.last_at)} : ${sections}`) : null,
        x.missed.length ? el('small', { style: 'display:block' }, `À revoir : ${x.missed.map((m) => m.label).join(', ')}`) : null,
      ),
      call,
    ));
  });
}

/* « Lecture » — the one-minute fluency check: the child reads the words
   aloud, the parent taps ✓ or ✗ for each. Words read correctly per minute,
   and every answer goes to the review boxes. */
const FLUENCY_SECONDS = 60;

function fluencyTab(list) {
  const runs = state.sum.fluency || [];
  const speed = state.sum.speed || {};
  list.append(el('p', { style: 'color:#6a7180;font-size:13px' },
    'Assieds-toi à côté de lui avec la tablette. Il lit chaque mot à voix haute ; ' +
    'touche ✓ s\'il est bien lu, ✗ sinon. Au bout d\'une minute : les mots bien lus par minute. ' +
    'Une fois par semaine suffit pour voir les progrès.'));
  const stage = el('div', { class: 'section fluency' });
  const start = el('button', { class: 'btn', onclick: () => runFluency(stage) }, '▶ Commencer (1 minute)');
  stage.append(start);
  list.append(stage);
  if (runs.length) {
    list.append(el('h2', {}, 'Historique'));
    runs.slice().reverse().forEach((r) => list.append(el('div', { class: 'row' },
      el('div', { class: 'txt' }, el('b', {}, `${r.wcpm} mots/min`),
        el('small', {}, `${fmtDate(r.at)} · ${r.right} bien lus, ${r.wrong} ratés en ${r.seconds} s`)),
    )));
  }
  const kinds = { syl: 'syllabe entendue', son: 'son entendu', mot: 'mot lu' };
  const known = Object.entries(speed).filter(([k, v]) => kinds[k] && v.n > 0);
  if (known.length) {
    list.append(el('h2', {}, 'Son temps de réponse habituel (jeu)'));
    known.forEach(([k, v]) => list.append(el('div', { class: 'row' },
      el('div', { class: 'txt' }, el('b', {}, `${(v.ms / 1000).toFixed(1)} s par ${kinds[k]}`),
        el('small', {}, `sur ${v.n} réponses — la 5e étoile se gagne un peu plus vite que ça`)))));
  }
}

async function runFluency(stage) {
  let words = [];
  try {
    const res = await fetch(withPlayer('api/admin/fluency/words'));
    if (!res.ok) throw new Error(await res.text());
    words = (await res.json()).words || [];
  } catch (err) { warn(`Impossible : ${err.message}`); return; }
  if (!words.length) return;
  const right = [];
  const wrong = [];
  let i = 0;
  const t0 = Date.now();
  const word = el('div', { class: 'fluency-word' }, words[0]);
  const clock = el('div', { class: 'fluency-clock' }, `${FLUENCY_SECONDS} s`);
  const next = (ok) => {
    (ok ? right : wrong).push(words[i]);
    i++;
    if (i >= words.length) return finish();
    word.textContent = words[i];
  };
  const finish = async () => {
    clearInterval(timer);
    const seconds = Math.max(10, Math.round((Date.now() - t0) / 1000));
    stage.innerHTML = '';
    try {
      await post('api/admin/fluency', { seconds, right, wrong });
      await load();
      render();
    } catch (err) { warn(`Enregistrement impossible : ${err.message}`); }
  };
  const timer = setInterval(() => {
    const left = FLUENCY_SECONDS - Math.floor((Date.now() - t0) / 1000);
    clock.textContent = `${Math.max(0, left)} s`;
    if (left <= 0) finish();
  }, 250);
  stage.innerHTML = '';
  stage.append(clock, word, el('div', { class: 'namebox' },
    el('button', { class: 'btn ok', onclick: () => next(true) }, '✓ Bien lu'),
    el('button', { class: 'btn ko', onclick: () => next(false) }, '✗ Raté'),
    el('button', { class: 'linkbtn', onclick: finish }, 'Arrêter'),
  ));
}

/* The Pokédex as a picture grid: filter, search, and a tap to catch or release. */
function pokedexTab(list) {
  const dex = state.sum.pokedex;
  const caught = dex.filter((p) => p.caught).length;
  const shinies = dex.filter((p) => p.shiny).length;
  list.append(el('div', { class: 'kpis' },
    kpi('Attrapés', `${caught} / ${dex.length}`, `${Math.round((caught / dex.length) * 100)} % du Pokédex`),
    kpi('Chromatiques', `✨ ${shinies}`, 'attrapés en rejouant une route'),
  ));
  state.dexFilter = state.dexFilter || 'all';
  const search = el('input', { class: 'search', placeholder: 'Chercher un Pokémon…', value: state.dexSearch || '' });
  const grid = el('div', { class: 'dexgrid' });
  const paint = () => {
    const q = (state.dexSearch || '').toLowerCase();
    grid.innerHTML = '';
    dex.filter((p) => (state.dexFilter === 'all' || (state.dexFilter === 'caught') === p.caught)
      && (!q || p.name.toLowerCase().includes(q) || String(p.id) === q))
      .forEach((p) => grid.append(el('div', { class: `dexcard ${p.caught ? '' : 'off'}` },
        el('img', { src: `sprites/art/${p.id}.png`, alt: '', loading: 'lazy' }),
        el('b', {}, p.name),
        el('small', {}, `#${p.id}${p.shiny ? ' · ✨' : ''}`),
        p.shiny ? el('button', {
          class: 'small', title: 'Il reste attrapé, sous sa forme normale',
          onclick: () => act(`api/admin/pokedex/${p.id}`, { caught: true, normal: true }),
        }, '✨ → normal') : null,
        el('button', {
          class: `small ${p.caught ? 'danger' : ''}`,
          onclick: () => act(`api/admin/pokedex/${p.id}`, { caught: !p.caught }),
        }, p.caught ? 'Retirer' : 'Attraper'))));
  };
  search.addEventListener('input', () => { state.dexSearch = search.value; paint(); });
  list.append(el('div', { class: 'filters' },
    segmented([['all', 'Tous'], ['caught', 'Attrapés'], ['missing', 'Manquants']], state.dexFilter,
      (v) => { state.dexFilter = v; render(); }),
    search), grid);
  paint();
}

function dangerTab(list) {
  const s = state.sum;

  const input = el('input', { value: s.name, placeholder: 'Prénom' });
  list.append(el('div', { class: 'section', 'data-page': 'player' },
    el('h2', {}, 'Prénom'),
    el('div', { class: 'namebox' },
      input,
      el('button', {
        class: 'linkbtn',
        onclick: () => {
          const name = input.value.trim();
          if (name) act('api/admin/name', { name });
        },
      }, 'Renommer'),
    ),
    el('p', { style: 'color:#6a7180;font-size:13px;margin-top:8px' },
      'Change le prénom sans toucher à la progression, au Pokédex ni aux étoiles.'),
  ));

  lockSection(list, s);

  /* The rules page (README « Règles du jeu »), in three parts: how he moves
     on in each adventure (and replays what he passed), how much of a day,
     and how the words to read look. */
  const set = s.settings || {};
  const plural = (n, w) => `${n} ${w}${n > 1 ? 's' : ''}`;
  const help = (text) => el('p', { class: 'help' }, text);
  const pick = (values, current, label) => el('select', {}, values.map((v) => {
    const o = el('option', { value: String(v) }, label(v));
    if (String(v) === String(current)) o.selected = true;
    return o;
  }));
  const field = (label, control) => el('div', { class: 'field' }, el('label', {}, label), control);
  const worlds = [{ id: 'lecture', name: '📖 Lecture', noun: 'lecture' }]
    .concat(hasCalcul() ? [{ id: 'calcul', name: '🔢 Calcul', noun: 'calcul' }] : []);
  // One save call carries a world's rules; the day and the replays ride with reading's.
  const rulesOf = (w) => (s.rules && s.rules[w]) || { min_stars: 0, free_play: false, battle_lives: 3 };
  const today = s.today || {};

  // 1. Moving on: each world's own policy, then replays of what he passed.
  const STARS = [['0', 'Terminer la route suffit'], ['1', 'Au moins ★'], ['2', 'Au moins ★★'], ['3', 'Au moins ★★★'], ['4', 'Au moins ★★★★'], ['5', '★★★★★ obligatoires']];
  const LIVES = [['-1', 'Illimitées (jamais de défaite)'], ['2', '2 vies'], ['3', '3 vies'], ['4', '4 vies'], ['5', '5 vies']];
  const ruleCard = (w) => {
    const r = rulesOf(w.id);
    const minStars = pick(STARS.map(([v]) => v), r.min_stars, (v) => STARS.find(([k]) => k === v)[1]);
    const lives = pick(LIVES.map(([v]) => v), r.battle_lives || 3, (v) => LIVES.find(([k]) => k === v)[1]);
    const freePlay = el('input', { type: 'checkbox' });
    freePlay.checked = !!r.free_play;
    const apply = () => act('api/admin/settings', {
      world: w.id, min_stars: Number(minStars.value), free_play: freePlay.checked, battle_lives: Number(lives.value),
    });
    [minStars, freePlay, lives].forEach((c) => c.addEventListener('change', apply));
    return el('div', { class: 'world-card' },
      el('h3', {}, w.name),
      w.id === 'calcul' && !set.calcul ? help('Suit pour l\'instant les règles de la lecture ; le premier réglage changé ici lui donne les siennes.') : null,
      field('Pour débloquer la route suivante', minStars),
      el('label', { class: 'check' }, freePlay, 'Mode libre : tout est débloqué'),
      field('Erreurs permises en combat', lives));
  };

  const replayN = pick([0, 1, 2, 3, 4, 5, 10], set.replay_limit || 0, (n) => (n === 0 ? 'Sans limite' : `${n} fois`));
  const replayPer = pick(['day', 'lesson'], set.replay_per || 'day',
    (v) => (v === 'lesson' ? 'par jour et par leçon' : 'par jour, toutes les leçons ensemble'));
  const afterDay = el('input', { type: 'checkbox' });
  afterDay.checked = !set.day_closes_replays;
  afterDay.addEventListener('change', () => act('api/admin/settings', { ...rulesOf('lecture'), day_closes_replays: !afterDay.checked }));
  const replaySay = el('p', { class: 'summary' });
  const paintReplay = () => {
    const n = Number(replayN.value);
    replayPer.disabled = n === 0;
    replaySay.textContent = n === 0
      ? 'Il rejoue les leçons réussies autant qu\'il veut.'
      : replayPer.value === 'lesson'
        ? `Chaque leçon réussie se rejoue ${n} fois par jour au plus.`
        : `${n} reprise${n > 1 ? 's' : ''} de leçons réussies par jour au plus, toutes ensemble.`;
  };
  paintReplay();
  [replayN, replayPer].forEach((c) => c.addEventListener('change', () => {
    paintReplay();
    act('api/admin/settings', { ...rulesOf('lecture'), replay_limit: Number(replayN.value), replay_per: replayPer.value });
  }));

  list.append(el('div', { class: 'section', 'data-page': 'rules' },
    el('h2', {}, 'Avancer dans l\'aventure'),
    help('Chaque monde a ses règles. Exiger des étoiles fait des rediffusions une partie du parcours ; chaque route peut ' +
      'aussi avoir son propre seuil dans Parcours (« ★ pour la suite »). En combat, chaque erreur coûte un cœur ; à zéro, ' +
      'la route recommence du début (l\'étage, pour la Tour).'),
    el('div', { class: 'world-cards' }, worlds.map(ruleCard)),
    el('div', { class: 'subsection' },
      el('h3', {}, '🔁 Rejouer une leçon réussie'),
      el('div', { class: 'field-row' }, field('Reprises', replayN), replayPer),
      replaySay,
      el('label', { class: 'check' }, afterDay, 'Ses objectifs du jour faits, il peut encore rejouer les leçons déjà faites'),
      help('Une reprise ne compte ni comme leçon ni pour les missions ; seul le nombre de reprises ci-dessus la limite, les ' +
        'deux mondes ensemble. Pendant la journée, c\'est une leçon réussie (terminée avec les étoiles demandées) qu\'il ' +
        'rejoue ; une leçon pas encore réussie compte encore comme une leçon. Une fois les leçons du jour d\'un monde faites, ' +
        'toute leçon déjà faite de ce monde se rejoue en reprise — sauf si la case est décochée : la fin de la journée ferme ' +
        `alors aussi les reprises. Aujourd'hui : ${plural(today.replays || 0, 'reprise')}.`)),
  ));

  // 2. The day (README « La limite du jour »): yes/no, then each world's
  // objectives of the day and its lessons among them — the same two choices.
  const goals = s.daily_goals || { lecture: 2, calcul: 2 };
  const missions = s.daily_missions || { lecture: 3, calcul: 3 };
  const dailyOn = el('input', { type: 'checkbox' });
  dailyOn.checked = !!set.daily_limit;
  const dailySay = el('p', { class: 'summary' });
  const doneIn = { lecture: (today.lessons || 0) - (today.calcul || 0), calcul: today.calcul || 0 };
  for (const w of worlds) {
    w.goals = pick([1, 2, 3, 4, 5, 6, 7], missions[w.id] || 3,
      (n) => (n === 1 ? '1 objectif (les leçons seulement)' : `${n} objectifs`));
    w.lessons = pick([1, 2, 3, 4, 5], goals[w.id] || 2, (n) => plural(n, 'leçon'));
    w.say = el('p', { class: 'summary' });
  }
  const paintDaily = () => {
    for (const w of worlds) {
      w.goals.disabled = w.lessons.disabled = !dailyOn.checked;
      const n = Number(w.goals.value), others = n - 1;
      w.say.textContent = !dailyOn.checked ? ''
        : `${plural(Number(w.lessons.value), 'leçon')}` + (others ? ` + ${plural(others, 'mission')} au hasard` : '') + '.';
    }
    dailySay.textContent = dailyOn.checked
      ? 'Chaque monde a ses objectifs. Ses leçons faites : plus de nouvelles routes dans ce monde. Tous ses objectifs faits : plus rien dans ce monde jusqu\'au lendemain — l\'autre monde reste ouvert.'
      : 'Pas de limite : il joue autant qu\'il veut.';
  };
  const byId = Object.fromEntries(worlds.map((w) => [w.id, w]));
  const saveDaily = () => act('api/admin/settings', {
    ...rulesOf('lecture'),
    daily_limit: dailyOn.checked,
    daily_lessons: Number(byId.lecture.lessons.value),
    daily_missions: Number(byId.lecture.goals.value),
    ...(byId.calcul ? { calcul_lessons: Number(byId.calcul.lessons.value), calcul_missions: Number(byId.calcul.goals.value) } : {}),
  });
  [dailyOn, ...worlds.flatMap((w) => [w.goals, w.lessons])].forEach((c) => c.addEventListener('change', () => { paintDaily(); saveDaily(); }));
  paintDaily();
  list.append(el('div', { class: 'section', 'data-page': 'rules' },
    el('h2', {}, 'La journée'),
    el('label', { class: 'check' }, dailyOn, 'Limiter la journée'),
    dailySay,
    el('div', { class: 'world-cards' }, worlds.map((w) => el('div', { class: 'world-card' },
      el('h3', {}, w.name),
      field('Objectifs du jour', w.goals),
      field('dont leçons', w.lessons),
      w.say,
      help(`Aujourd'hui : ${plural(doneIn[w.id], 'leçon')} faite${doneIn[w.id] > 1 ? 's' : ''}.`)))),
    help('Les objectifs sont les missions du jour (📜) de chaque monde : la première est toujours ses leçons, les autres ' +
      'sont tirées au hasard (attraper des Pokémon, battre un Dresseur, jouer à un mini-jeu…). Donner une baie au ' +
      'partenaire compte dans les deux mondes ; lire des mots et le livre, seulement en lecture. Une leçon = une route ' +
      'terminée ou un examen, pas une reprise.'),
  ));

  // 3. How the words to read look: what school uses is what he should see.
  const font = pick(['', 'andika', 'cursive'], (set.font) || '', (v) => ({
    '': 'Police du jeu', andika: 'Andika — lettres d\'école (a et g simples)', cursive: 'Cursive (écriture attachée de l\'école)',
  })[v]);
  font.addEventListener('change', () => act('api/admin/font', { font: font.value }));
  list.append(el('div', { class: 'section', 'data-page': 'rules' },
    el('h2', {}, 'Les mots à lire'),
    field('Police', font),
    help('Seuls les mots, syllabes et phrases à lire changent ; choisis ce que l\'école utilise.'),
  ));

  // Every mini-game, played or not: its best score with its unit, whether it
  // is open yet, and its own reset. Same ids as arcadeGames (internal/api/arcade.go).
  const recs = s.records || {};
  const open = new Set(s.games_open || []);
  const GAMES = [
    ['memory', '🃏 Memory', 'time'], ['chasse', '🌿 La chasse', 'points'],
    ['lecture', '📖 Lis et attrape', 'points'], ['oreille', '👂 L\'oreille fine', 'points'],
    ['atelier', '⚒️ L\'atelier des mots', 'points'], ['mystere', '❓ Pokémon mystère', 'points'],
    ['paires', '🔤 Les paires mot-image', 'time'], ['livre', '📚 Mon livre', 'mots'],
    ['tambour', '🥁 Le tambour des syllabes', 'points'], ['trou', '🧩 Le son manquant', 'points'],
    ['ecriture', '✏️ J\'écris les lettres', 'points'],
    // The calcul adventure's games (web/calcul-games.js).
    ['piste', '📏 La piste des nombres', 'points'], ['rangement', '📶 Du plus petit au plus grand', 'points'],
    ['cible', '🎯 La cible', 'points'], ['clavier', '🔢 Le clavier éclair', 'points'],
    ['bulles', '💧 Les bulles', 'points'], ['bingo', '🎲 Le bingo des tables', 'points'],
    ['chiffres', '✏️ J\'écris les chiffres', 'points'],
  ];
  const fmt = (v, unit) => (unit === 'time' ? `${v} s (le plus rapide)` : `${v} ${v > 1 ? unit : unit.replace(/s$/, '')}`);
  const recTable = el('table', { class: 'rec-table' },
    el('tr', {}, el('th', {}, 'Mini-jeu'), el('th', {}, 'Meilleur score'), el('th', {}, ''), el('th', {}, '')),
    GAMES.map(([id, name, unit]) => {
      const has = Object.prototype.hasOwnProperty.call(recs, id);
      return el('tr', {},
        el('td', {}, name),
        el('td', { style: 'font-weight:700' }, has ? fmt(recs[id], unit) : '—'),
        el('td', { style: 'color:#6a7180;font-size:13px' }, open.has(id) ? '' : '🔒 pas encore ouvert'),
        el('td', {}, el('button', {
          class: 'linkbtn', disabled: !has,
          onclick: () => act('api/admin/records/reset', { game: id }),
        }, '↺ Remettre à zéro')));
    }));
  const anyRec = GAMES.some(([id]) => Object.prototype.hasOwnProperty.call(recs, id));
  list.append(el('div', { class: 'section', 'data-page': 'games' },
    el('h2', {}, 'Tour de Combat et mini-jeux'),
    el('p', { style: 'color:#6a7180;font-size:13px' },
      `🗼 Étage atteint : ${s.tower_floor || 0} · prochain défi : étage ${(s.tower_floor || 0) + 1}.`),
    recTable,
    el('div', { class: 'namebox', style: 'margin-top:10px' },
      el('button', {
        class: 'linkbtn', disabled: !anyRec,
        onclick: () => { if (confirm('Effacer les records de tous les mini-jeux ?')) act('api/admin/records/reset', { game: '' }); },
      }, '🗑 Remettre tous les records à zéro')),
    el('p', { style: 'color:#6a7180;font-size:13px;margin-top:6px' },
      'Le prochain score joué devient le nouveau record. Memory et les paires se jouent en temps : le plus petit gagne.'),
  ));

  // What the story opens, opened now: the rod and each mini-game.
  const unlockName = (id) => (id === 'rod' ? '🎣 La canne à pêche' : (GAMES.find(([g]) => `game:${g}` === id) || [0, id])[1]);
  const unlockHow = (u) => (u.id === 'rod' ? 'une route de la Côte Saphir ou après, avec 4 étoiles' : `après « ${u.after} »`);
  if ((s.unlocks || []).length) {
    list.append(el('div', { class: 'section', 'data-page': 'games' },
      el('h2', {}, 'Débloquer avant l\'heure'),
      el('p', { style: 'color:#6a7180;font-size:13px' },
        'Tout ce que l\'aventure ouvre peu à peu peut être ouvert tout de suite. Le jeu l\'annonce à l\'enfant sur la carte : ' +
        'le Pêcheur lui prête sa canne (elle sera « à lui pour toujours » quand il aura réussi son défi), un mini-jeu s\'ouvre. ' +
        'Reprendre ne retire que ce que tu as donné : ce que l\'aventure a ouvert reste ouvert.'),
      el('table', { class: 'rec-table' },
        el('tr', {}, el('th', {}, 'Quoi'), el('th', {}, 'État'), el('th', {}, 'Dans l\'aventure'), el('th', {}, '')),
        s.unlocks.map((u) => el('tr', {},
          el('td', {}, unlockName(u.id)),
          el('td', { style: 'font-weight:700' }, u.earned ? '✅ gagné' : u.granted ? '🎁 donné par toi' : '🔒 pas encore'),
          el('td', { style: 'color:#6a7180;font-size:13px' }, unlockHow(u)),
          el('td', {}, u.earned ? '' : el('button', { class: 'linkbtn', onclick: () => act('api/admin/grant', { id: u.id, on: !u.granted }) },
            u.granted ? '↩ Reprendre' : '🎁 Ouvrir maintenant'))))),
    ));
  }

  // The bag: what he holds, and one more of anything as a reward.
  const bag = s.bag || {};
  const things = [['balls', '🔴 Poké Balls'], ['superball', '🔵 Super Balls'], ['berry', '🍓 Baies'], ['ticket', '🎟 Tickets de jeu']]
    .map(([item, name]) => ({ item, name, count: bag[item] || 0 }))
    .concat((s.stones || []).map((st) => ({ item: st.item, name: `${st.emoji} ${st.name}`, count: st.count || 0 })));
  list.append(el('div', { class: 'section', 'data-page': 'games' },
    el('h2', {}, 'Son sac : objets et pierres d\'évolution'),
    el('p', { style: 'color:#6a7180;font-size:13px' },
      'Les pierres se trouvent parmi les objets cachés de la carte (✨), une fois sur huit ; une pierre fait évoluer un Pokémon ' +
      'qu\'aucun niveau ne fera évoluer (Évoli, Onix…) et s\'utilise dans « Mon équipe » (👥). Tu peux donner n\'importe quel objet en récompense.'),
    el('table', { class: 'rec-table' },
      el('tr', {}, el('th', {}, 'Objet'), el('th', {}, 'Dans son sac'), el('th', {}, '')),
      things.map((t) => el('tr', {},
        el('td', {}, t.name),
        el('td', { style: 'font-weight:700' }, t.count ? String(t.count) : '—'),
        el('td', {}, el('button', { class: 'linkbtn', onclick: () => act('api/admin/give', { item: t.item }) }, '＋ En donner'))))),
  ));

  list.append(el('div', { class: 'section', 'data-page': 'player' },
    el('h2', {}, 'Zone dangereuse'),
    el('div', { class: 'dangerzone' },
      el('p', {}, 'Efface toute la progression : épisodes, étoiles, Pokédex, révisions. Seul le prénom est conservé. Irréversible.'),
      el('button', {
        onclick: () => {
          if (window.confirm('Tout effacer et repartir de zéro ?')) act('api/admin/reset');
        },
      }, '🗑 Réinitialiser la sauvegarde'),
    ),
    state.players.length > 1 ? el('div', { class: 'dangerzone' },
      el('p', {}, `Supprime le joueur ${state.sum.name} et toute sa progression. Sa sauvegarde part dans var/players/trash/ : on peut la récupérer.`),
      el('button', {
        onclick: async () => {
          if (!window.confirm(`Supprimer le joueur ${state.sum.name} ?`)) return;
          try {
            await post(`api/admin/players/${encodeURIComponent(state.player)}/delete`);
            state.player = null;
            await load();
            render();
          } catch (err) { warn(`Suppression impossible : ${err.message}`); }
        },
      }, `🗑 Supprimer le joueur ${state.sum.name}`),
    ) : null,
  ));
}

// The nine Pokémon a code is made of; the same list as lockPalette in
// internal/api/players.go and Players.PALETTE in app.js.
const LOCK_PALETTE = [[25, 'Pikachu'], [4, 'Salamèche'], [7, 'Carapuce'], [1, 'Bulbizarre'],
  [133, 'Évoli'], [39, 'Rondoudou'], [52, 'Miaouss'], [143, 'Ronflex'], [54, 'Psykokwak']];

/* 🔒 Privé: the game asks this player's three-Pokémon code once per device.
   🌐 Public: anyone on the tablet can play it. The code itself is stored
   hashed, so it cannot be shown again — write it down before saving. */
function lockSection(list, s) {
  const code = [];
  const slots = el('div', { class: 'lock-slots' });
  const save = el('button', { class: 'linkbtn', disabled: true, onclick: () => {
    const names = code.map((n) => LOCK_PALETTE.find(([id]) => id === n)[1]).join(' → ');
    if (window.confirm(`Code de ${s.name} : ${names}\nNotez-le : il ne pourra pas être réaffiché.`)) {
      act('api/admin/lock', { code: code.slice() });
    }
  } }, s.locked ? 'Changer le code' : 'Rendre privé avec ce code');
  const show = () => {
    slots.innerHTML = '';
    for (let i = 0; i < 4; i++) {
      slots.append(el('span', { class: 'lock-slot' },
        code[i] ? el('img', { src: `sprites/art/${code[i]}.png`, alt: '' }) : `${i + 1}`));
    }
    save.disabled = code.length !== 4;
  };
  const pad = el('div', { class: 'lock-pad' }, LOCK_PALETTE.map(([n, name]) => el('button', {
    class: 'lock-key', title: name,
    onclick: () => { if (code.length < 4) { code.push(n); show(); } },
  }, el('img', { src: `sprites/art/${n}.png`, alt: name }))));
  show();
  list.append(el('div', { class: 'section', 'data-page': 'player' },
    el('h2', {}, s.locked ? '🔒 Privé' : '🌐 Public'),
    el('p', { style: 'color:#6a7180;font-size:13px;margin-bottom:10px' }, s.locked
      ? `${s.name} est privé : le jeu demande son code (quatre Pokémon, dans l'ordre) une fois par appareil. Changer le code le redemande sur tous les appareils.`
      : `${s.name} est public : n'importe qui peut jouer sa partie. Choisissez quatre Pokémon, dans l'ordre, pour le rendre privé.`),
    // Wrong codes: unlock at once, whether the game makes him wait or is closed.
    s.lock_fails ? el('div', { class: 'dangerzone', style: 'margin-bottom:12px' },
      el('p', {}, s.lock_closed
        ? `Fermé : ${s.lock_fails} codes faux d'affilée. Le jeu ne demande plus le code tant que vous ne débloquez pas (les appareils déjà entrés continuent de jouer).`
        : s.lock_until
          ? `${s.lock_fails} codes faux d'affilée : le jeu fait attendre jusqu'à ${new Date(s.lock_until).toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' })} avant un nouvel essai.`
          : `${s.lock_fails} code${s.lock_fails > 1 ? 's' : ''} faux d'affilée (à 5 et 10, le jeu fait attendre ; à 15, il se ferme).`),
      el('button', { onclick: () => act('api/admin/lock', { reopen: true }) }, '🔓 Débloquer maintenant (même code)'),
    ) : null,
    pad,
    el('div', { class: 'namebox' }, slots,
      el('button', { class: 'linkbtn', onclick: () => { code.length = 0; show(); } }, 'Effacer'),
      save,
      s.locked ? el('button', { class: 'linkbtn', onclick: () => {
        if (window.confirm(`Rendre ${s.name} public ? Plus aucun code ne sera demandé.`)) act('api/admin/lock', { code: [] });
      } }, '🌐 Rendre public') : null),
  ));
}

/* The players: one save each. Pick whose save the page shows, add one,
   remove one (its file goes to var/players/trash/, recoverable). */
function playerBar() {
  const bar = $('#players');
  bar.innerHTML = '';
  bar.append(el('b', {}, '👥 Joueur :'));
  state.players.forEach((p) => {
    bar.append(el('button', {
      class: `player-chip ${p.id === state.player ? 'on' : ''}`,
      onclick: async () => { state.player = p.id; await load(); render(); },
    }, p.avatar ? el('img', { src: `sprites/art/${p.avatar}.png`, alt: '' }) : el('span', { class: 'chip-unknown' }, '?'), `${p.locked ? '🔒 ' : ''}${p.name} · ⭐ ${p.stars || 0}`));
  });
  bar.append(el('button', {
    class: 'player-chip add',
    onclick: async () => {
      const name = window.prompt('Prénom du nouveau joueur ?');
      if (!name || !name.trim()) return;
      try {
        const res = await post('api/admin/players', { name: name.trim() });
        state.player = res.id;
        await load();
        render();
      } catch (err) { warn(`Création impossible : ${err.message}`); }
    },
  }, '➕ Nouveau joueur'));
}

function render() {
  playerBar();
  tabs();
  tally();
  headTools();
  const list = $('#list');
  list.innerHTML = '';
  ({
    dashboard: dashboardTab, stats: statsTab, studio: studioTab,
    episodes: episodesTab, items: itemsTab, pokedex: pokedexTab, exams: examsTab, fluency: fluencyTab,
    rules: (l) => settingsPage(l, 'rules'), games: (l) => settingsPage(l, 'games'), player: (l) => settingsPage(l, 'player'),
  })[state.tab](list);
  labelTables(list);
}

/* ------------------------------------------------------------------ boot --- */

(async () => {
  try {
    await load();
    render();
  } catch (err) {
    warn(`Chargement impossible : ${err.message}`);
  }
})();
