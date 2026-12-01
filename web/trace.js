'use strict';

/* Writing with a finger (README « J'écris »): a letter or a digit drawn in the
   school's cursive, to trace on a canvas. Two games on one engine — ✏️ letters
   in the reading world, ✏️ digits in the calcul world. No stroke data: the
   model is the font's glyph, and a trace is right when it covers the glyph
   without leaving its corridor. They use the Arcade's shell. */

const Trace = {
  N: 240,           // the canvas's own resolution
  ROUNDS: 8,
  FONT: 'Playwrite FR',
  BRUSH: 16,

  // The corridor around the glyph narrows as the level climbs.
  corridor(level) { return [48, 44, 40, 36, 32][Math.min(level, 5) - 1]; },

  // glyph draws ch centred on ctx: filled, and stroked `width` wide.
  glyph(ctx, ch, width, colour) {
    const N = this.N;
    ctx.textBaseline = 'alphabetic';
    ctx.font = `400 100px "${this.FONT}"`;
    let m = ctx.measureText(ch);
    const w = m.actualBoundingBoxLeft + m.actualBoundingBoxRight;
    const h = m.actualBoundingBoxAscent + m.actualBoundingBoxDescent;
    const px = Math.min(N * 0.8, (100 * N * 0.6) / Math.max(w, h, 1));
    ctx.font = `400 ${px}px "${this.FONT}"`;
    m = ctx.measureText(ch);
    const x = (N - (m.actualBoundingBoxLeft + m.actualBoundingBoxRight)) / 2 + m.actualBoundingBoxLeft;
    const y = (N - (m.actualBoundingBoxAscent + m.actualBoundingBoxDescent)) / 2 + m.actualBoundingBoxAscent;
    ctx.lineJoin = 'round';
    ctx.lineCap = 'round';
    ctx.fillStyle = colour;
    ctx.strokeStyle = colour;
    ctx.lineWidth = width;
    ctx.strokeText(ch, x, y);
    ctx.fillText(ch, x, y);
  },

  // mask is the set of inked pixels of a canvas, as bytes.
  mask(ctx) {
    const d = ctx.getImageData(0, 0, this.N, this.N).data;
    const out = new Uint8Array(this.N * this.N);
    for (let i = 0; i < out.length; i++) out[i] = d[i * 4 + 3] > 60 ? 1 : 0;
    return out;
  },

  layer() {
    const c = document.createElement('canvas');
    c.width = c.height = this.N;
    return c.getContext('2d', { willReadFrequently: true });
  },

  // judge compares what he drew with the glyph: how much of the glyph is
  // covered, and how much of his ink left the corridor.
  judge(drawn, glyph, corridor) {
    let g = 0, hit = 0, ink = 0, out = 0;
    for (let i = 0; i < drawn.length; i++) {
      if (glyph[i]) { g++; if (drawn[i]) hit++; }
      if (drawn[i]) { ink++; if (!corridor[i]) out++; }
    }
    return { cover: g ? hit / g : 0, out: ink ? out / ink : 0, ink: g ? ink / g : 0 };
  },

  /* run plays one game: `deck` is what to write, `sound(ch)` says it. */
  async run(game, title, hintText, deck, sound) {
    try { await document.fonts.load(`400 100px "${this.FONT}"`); } catch (_) { /* the fallback font still traces */ }
    const A = Arcade;
    A.items = [];
    let score = 0;
    let round = 0;
    const scoreChip = el('span', { class: 'chip' }, '✏️ 0');
    let pips = el('div');
    const stage = el('div', { class: 'act', style: 'width:100%' });
    A.screen(title, hintText, scoreChip, pips, stage);

    const ask = () => {
      if (round >= this.ROUNDS) return A.gameOver(game, score, false, title);
      const ch = deck[round % deck.length];
      pips.replaceWith(pips = progressPips(round, this.ROUNDS));
      A.reach(1 + Math.floor(round / 2));
      round++;

      const N = this.N;
      const tol = this.corridor(A.level);
      const g = this.layer(); this.glyph(g, ch, 3, '#000');
      const c = this.layer(); this.glyph(c, ch, tol, '#000');
      const glyph = this.mask(g), corridor = this.mask(c);
      const ink = this.layer();

      const canvas = el('canvas', { class: 'trace-pad', width: N, height: N });
      const ctx = canvas.getContext('2d');
      const paint = () => {
        ctx.clearRect(0, 0, N, N);
        this.glyph(ctx, ch, tol * 0.55, '#d5dbe8');
        this.glyph(ctx, ch, 1, '#aab3c5');
        ctx.drawImage(ink.canvas, 0, 0);
      };
      paint();

      let misses = 0;
      let done = false;
      let last = null;
      const at = (e) => {
        const r = canvas.getBoundingClientRect();
        return [((e.clientX - r.left) / r.width) * N, ((e.clientY - r.top) / r.height) * N];
      };
      const line = (a, b) => {
        ink.strokeStyle = '#2f6fed';
        ink.lineWidth = this.BRUSH;
        ink.lineCap = 'round';
        ink.lineJoin = 'round';
        ink.beginPath();
        ink.moveTo(a[0], a[1]);
        ink.lineTo(b[0], b[1]);
        ink.stroke();
      };
      const wipe = () => { ink.clearRect(0, 0, N, N); paint(); };
      const next = () => { done = true; setTimeout(ask, 700); };

      const check = () => {
        const v = this.judge(this.mask(ink), glyph, corridor);
        if (v.cover >= 0.8 && v.out <= 0.25) {
          canvas.classList.add('found');
          score += misses ? 1 : A.gain(canvas);
          if (misses) { A.streak = 0; A.paintCombo(); }
          scoreChip.textContent = `✏️ ${score}`;
          Sfx.correct();
          burst('⭐');
          return next();
        }
        // Still inside the model, not finished: he goes on with another stroke.
        if (v.out <= 0.3 && v.ink < 9) return;
        misses++;
        Sfx.wrong();
        A.miss(canvas);
        if (misses >= 3) return next();
        setTimeout(wipe, 350);
      };

      canvas.addEventListener('pointerdown', (e) => {
        if (done) return;
        e.preventDefault();
        canvas.setPointerCapture(e.pointerId);
        last = at(e);
        // A tap is a dot: a zero-length line draws nothing.
        ink.fillStyle = '#2f6fed';
        ink.beginPath();
        ink.arc(last[0], last[1], this.BRUSH / 2, 0, 2 * Math.PI);
        ink.fill();
        paint();
      });
      canvas.addEventListener('pointermove', (e) => {
        if (done || !last) return;
        const p = at(e);
        line(last, p);
        last = p;
        paint();
      });
      const up = () => {
        if (!last) return;
        last = null;
        if (!done) check();
      };
      canvas.addEventListener('pointerup', up);
      canvas.addEventListener('pointercancel', up);

      stage.innerHTML = '';
      stage.append(
        el('div', { class: 'trace-row' },
          el('div', { class: 'trace-model' }, ch),
          canvas,
          el('div', { class: 'trace-tools' },
            el('button', { class: 'btn-icon', title: 'Écouter', onclick: () => sound(ch) }, '🔊'),
            el('button', { class: 'btn-icon', title: 'Effacer', onclick: () => { if (!done) wipe(); } }, '🧽'))));
      sound(ch);
    };
    ask();
  },
};

/* ✏️ J'écris les lettres: the single letters he has been taught, each said
   with its sound; the vowels when the course has not started. */
Arcade.ecriture = function ecriture() {
  const sounds = {};
  ((this.pool && this.pool.sounds) || []).forEach((s) => { if (/^[a-zéèêàùç]$/.test(s.id)) sounds[s.id] = s.audio; });
  let letters = Object.keys(sounds);
  if (letters.length < 4) letters = ['a', 'i', 'o', 'u', 'e'];
  const deck = [...letters].sort(() => Math.random() - 0.5);
  return Trace.run('ecriture', '✏️ J\'écris les lettres', spoken('Suis le modèle avec ton doigt pour écrire la lettre !'), deck,
    (ch) => { if (sounds[ch]) Voice.play(sounds[ch], ''); });
};

/* ✏️ J'écris les chiffres: 0 to 9, each said by the voice. */
Arcade.chiffres = function chiffres() {
  const deck = ['1', '0', '7', '4', '2', '3', '5', '6', '9', '8'].sort(() => Math.random() - 0.5);
  return Trace.run('chiffres', '✏️ J\'écris les chiffres', spoken('Suis le modèle avec ton doigt pour écrire le chiffre !'), deck,
    (ch) => Calc.say(Number(ch)));
};

Arcade.GAMES.push(
  { id: 'ecriture', icon: '✏️', name: 'J\'écris les lettres', desc: 'Écris chaque lettre avec ton doigt, en suivant le modèle. 8 lettres !', lower: false, unit: '' },
);
Arcade.CALC_GAMES.push(
  { id: 'chiffres', icon: '✏️', name: 'J\'écris les chiffres', desc: 'Écris chaque chiffre avec ton doigt, en suivant le modèle. 8 chiffres !', lower: false, unit: '' },
);
