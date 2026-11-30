'use strict';

/* How written text is shown to the child (README « Les syllabes en couleur »,
   « Les lettres muettes »): every word in blue/red syllables, never plain
   black, its silent letters in grey. Pure functions first (run by node in
   internal/curriculum/reading_test.go), the DOM builder last. */

const READ_VOWELS = 'aeiouyàâäéèêëîïôöùûüœæ';
const READ_LETTER = /[a-zàâäéèêëîïôöùûüçœæ'’]/i;
const isVowel = (c) => !!c && READ_VOWELS.includes(c);

// Names whose last letters are written but not said: the count of silent
// trailing letters. French says a final c, r, f, l and most Pokémon names say
// their last consonant (Caninos, Onix, Parasect), so this is a list, not a
// rule: add a new name here when its ending is silent.
const SILENT_ENDS = {
  aspicot: 1, chamallot: 1, coconfort: 1, créfadet: 1, créfollet: 1, debugant: 1, farfuret: 1,
  feunard: 1, kraknoix: 1, leveinard: 1, noarfang: 1, osselait: 1, ptitard: 1, roucoups: 2,
  tarpaud: 1, tartard: 1,
};

/* muteMask: which letters of a text are written but not said.
   - h, unless it makes ch, ph or sh (so the h of th and rh is silent too);
   - a final e or es after a sounded vowel (Rage, Fée, ailes — le, de, que,
     les keep theirs: it is their only vowel);
   - the endings listed in SILENT_ENDS. */
function muteMask(text) {
  const s = text.toLowerCase();
  const mask = new Array(s.length).fill(false);
  const letter = /[a-zàâäéèêëîïôöùûüçœæ]/;
  for (let i = 0; i < s.length;) {
    if (!letter.test(s[i])) { i++; continue; }
    let j = i;
    while (j < s.length && letter.test(s[j])) j++;
    const w = s.slice(i, j);
    for (let k = 0; k < w.length; k++) {
      if (w[k] === 'h' && !(k > 0 && 'cps'.includes(w[k - 1]))) mask[i + k] = true;
    }
    const end = w.length > 2 && w.endsWith('es') ? w.length - 2 : w.endsWith('e') ? w.length - 1 : -1;
    if (end > 0) {
      const before = w.slice(0, end).replace(/qu|gu/g, 'k');
      const prev = before[before.length - 1];
      if (/[aeiouyàâäéèêëîïôöùûüœæ]/.test(before) && !'aeoàâêô'.includes(prev)) for (let k = end; k < w.length; k++) mask[i + k] = true;
    }
    for (let k = w.length - (SILENT_ENDS[w] || 0); k < w.length; k++) mask[i + k] = true;
    i = j;
  }
  return mask;
}

// Vowel groups read as one sound, longest first.
const VOWEL_UNITS = ['eau', 'oeu', 'œu', 'ou', 'oi', 'au', 'ai', 'ei', 'eu', 'ui', 'oo', 'ee', 'ie'];
// Consonant groups that are one sound.
const CONS_UNITS = ['ch', 'ph', 'th', 'gn', 'sh'];
// A consonant that takes a following l or r with it: ta-ble, li-vre.
const ONSET_HEADS = new Set(['b', 'c', 'd', 'f', 'g', 'k', 'p', 't', 'v', 'ch', 'ph', 'th']);

/* syllabifyWord cuts one written word (letters and apostrophes) the way a CP
   book colours it — the fallback when the content gives no split. Vowel
   groups stay whole; one consonant between vowels opens the next syllable;
   two split, unless they go together: bl, tr, ch…, or a double letter (the
   game teaches tt, ss, nn as one sound: A-tta-que, To-nne-rre); a final e
   after a vowel stays with it (pluie), a final « -e » syllable is written
   (cou-pe, like the course's own splits). Returns pieces that join back to
   the word. */
function syllabifyWord(word) {
  const s = word.toLowerCase();
  const n = s.length;
  // Units: {from, to, v}.
  const units = [];
  for (let i = 0; i < n;) {
    const c = s[i];
    if (c === "'" || c === '’') { units.push({ from: i, to: i + 1, v: false, apo: true }); i++; continue; }
    const vowelHere = isVowel(c) && !(c === 'y' && isVowel(s[i + 1]) && (i === 0 || isVowel(s[i - 1])));
    if (!vowelHere) {
      // qu, and gu before e/i, are one consonant; so are ch, ph, th, gn, sh.
      let len = 1;
      if (c === 'q' && s[i + 1] === 'u' && (isVowel(s[i + 2]) || "'’".includes(s[i + 2] || ' '))) len = 2;
      else if (c === 'g' && s[i + 1] === 'u' && 'eiéèêy'.includes(s[i + 2] || ' ')) len = 2;
      else if (CONS_UNITS.includes(s.slice(i, i + 2))) len = 2;
      units.push({ from: i, to: i + len, v: false });
      i += len;
      continue;
    }
    let len = 1;
    const group = VOWEL_UNITS.find((g) => s.startsWith(g, i));
    if (group) len = group.length;
    // ay, ey, oy before a consonant or the end: one sound (Ray-qua-za).
    else if ('aeo'.includes(c) && s[i + 1] === 'y' && !isVowel(s[i + 2])) len = 2;
    // t-i-o-n is one syllable (potion); a final e (or es) stays with the vowel before it.
    if (s.startsWith('ion', i) && s[i - 1] === 't' && !isVowel(s[i + 3])) len = 2;
    const after = i + len;
    if (s[after] === 'e' && s[after - 1] !== 'e' && (after === n - 1 || (after === n - 2 && s[n - 1] === 's'))) len++;
    units.push({ from: i, to: i + len, v: true });
    i += len;
  }
  // An apostrophe glues the consonant before it to what follows (l'arbre, aujourd'hui).
  for (let k = units.length - 1; k >= 0; k--) {
    if (!units[k].apo) continue;
    const prev = units[k - 1];
    const next = units[k + 1];
    if (prev && !prev.v) { prev.to = units[k].to; units.splice(k, 1); if (next && !next.v) { prev.to = next.to; units.splice(k, 1); } }
    else if (next && !next.v) { next.from = units[k].from; units.splice(k, 1); } else units[k].apo = false;
  }
  const nuclei = units.map((u, k) => (u.v ? k : -1)).filter((k) => k >= 0);
  if (nuclei.length < 2) return [word];
  const cuts = [];
  for (let a = 0; a < nuclei.length - 1; a++) {
    const first = nuclei[a] + 1;
    const last = nuclei[a + 1] - 1; // consonant units first..last
    const count = last - first + 1;
    let open = nuclei[a + 1]; // the unit that starts the next syllable
    if (count === 1) open = first;
    else if (count >= 2) {
      const x = s.slice(units[last - 1].from, units[last - 1].to);
      const y = s.slice(units[last].from, units[last].to);
      const together = x === y || ((y === 'l' || y === 'r') && ONSET_HEADS.has(x));
      open = together ? last - 1 : last;
    }
    cuts.push(units[open].from);
  }
  const out = [];
  let from = 0;
  cuts.forEach((c) => { out.push(word.slice(from, c)); from = c; });
  out.push(word.slice(from));
  return out;
}

/* readPieces cuts a text into what is coloured: [{t, sep}], joined back = the
   text. syllables (the content's own split of a single word) wins when it
   rebuilds the text; otherwise every word is cut by syllabifyWord, and
   spaces, hyphens, digits and punctuation are separators (sep: not coloured,
   not counted). */
function readPieces(text, syllables) {
  if (syllables && syllables.length && syllables.join('') === text) return syllables.map((t) => ({ t, sep: false }));
  const out = [];
  let i = 0;
  while (i < text.length) {
    let j = i;
    const word = READ_LETTER.test(text[i]) && text[i] !== "'" && text[i] !== '’';
    if (word) {
      while (j < text.length && READ_LETTER.test(text[j])) j++;
      syllabifyWord(text.slice(i, j)).forEach((t) => out.push({ t, sep: false }));
    } else {
      while (j < text.length && !(READ_LETTER.test(text[j]) && text[j] !== "'" && text[j] !== '’')) j++;
      out.push({ t: text.slice(i, j), sep: true });
    }
    i = j;
  }
  return out;
}

if (typeof module !== 'undefined') module.exports = { muteMask, syllabifyWord, readPieces };

/* ------------------------------------------------------------------ DOM --- */

// mutedRuns renders text[from, from+len): the silent letters in span.mute.
function mutedRuns(text, mask, from, len) {
  const out = [];
  let run = '';
  let runMute = false;
  const flush = () => {
    if (!run) return;
    if (runMute) { const m = document.createElement('span'); m.className = 'mute'; m.textContent = run; out.push(m); }
    else out.push(document.createTextNode(run));
    run = '';
  };
  for (let k = from; k < from + len; k++) {
    if (mask[k] !== runMute) flush();
    runMute = mask[k];
    run += text[k];
  }
  flush();
  return out;
}

/* readNodes renders a text for reading: one span.syl per syllable, blue then
   red (syl-a / syl-b), silent letters grey. start is the colour to begin on
   (0 or 1) and next the one to carry on with — so a sentence's words keep
   alternating from chip to chip. from/len render only a part of the text
   (the missing-sound game leaves a gap). */
function readNodes(text, syllables, start = 0, from = 0, len = text.length - from) {
  const mask = muteMask(text);
  const nodes = [];
  let at = 0;
  let k = start;
  readPieces(text, syllables).forEach((p) => {
    const a = Math.max(at, from);
    const b = Math.min(at + p.t.length, from + len);
    if (b > a) {
      if (p.sep) nodes.push(document.createTextNode(text.slice(a, b)));
      else {
        const span = document.createElement('span');
        span.className = `syl ${k % 2 ? 'syl-b' : 'syl-a'}`;
        span.append(...mutedRuns(text, mask, a, b - a));
        nodes.push(span);
      }
    }
    if (!p.sep) k++;
    at += p.t.length;
  });
  return { nodes, next: k % 2 };
}
