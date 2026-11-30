'use strict';

/* The calcul adventure's own mini-games (README « Les mini-jeux du calcul »):
   six games that are played, not answered — a number line to tap, numbers to
   put in order, two Poké Balls to add up, a keypad to type on, bubbles to
   pop, a bingo of the tables. Each sizes its numbers on how far he is in the
   calcul course (Calc.route, from /api/calcul) and on the in-play level.
   They use the Arcade's shell: screen, countdown, gain, miss, gameOver. */

const Calc = {
  route: 0,     // highest calcul route done
  numbers: [],  // the voice's numbers 0–100

  async load() {
    try {
      const r = await api('api/calcul');
      this.route = r.route || 0;
      this.numbers = r.numbers || [];
    } catch (_) { /* the games still play, on the smallest numbers */ }
  },

  // What the course has taught so far: the largest number in play, and the
  // operations and tables known. The thresholds are the calcul routes
  // (data/maths): 4 adds, 6 subtracts, 9 reaches 20, 11 reaches 100,
  // 13 reaches 1 000, 16–23 bring the tables, 25 divides, 33 the decimals.
  know() {
    const r = this.route;
    const tables = [];
    if (r >= 16) tables.push(2, 5);
    if (r >= 17) tables.push(10, 3);
    if (r >= 18) tables.push(4);
    if (r >= 22) tables.push(6, 7);
    if (r >= 23) tables.push(8, 9);
    return {
      max: r >= 13 ? 1000 : r >= 11 ? 100 : r >= 9 ? 20 : 10,
      minus: r >= 6, tables, divide: r >= 25, decimals: r >= 33,
    };
  },

  rnd(lo, hi) { return lo + Math.floor(Math.random() * (hi - lo + 1)); },
  pick(list) { return list[Math.floor(Math.random() * list.length)]; },
  shuffle(list) { return [...list].sort(() => Math.random() - 0.5); },

  // fmt writes a number the French way: "2 345", "0,7".
  fmt(n) {
    return String(Math.round(n * 100) / 100).replace('.', ',').replace(/\B(?=(\d{3})+(?!\d))/g, ' ');
  },

  // say speaks a whole number up to 100 in the track's voice.
  say(n) {
    if (Number.isInteger(n) && this.numbers[n]) Voice.play(this.numbers[n], '');
  },

  /* One calculation at his level, with the key the course files it under
     (add:3+4, the same as a route's question): { text, answer, id }. */
  question(level) {
    const k = this.know();
    const ops = ['+'];
    if (k.minus) ops.push('-');
    if (k.tables.length) ops.push('x', 'x');
    if (k.divide) ops.push('/');
    const op = this.pick(ops);
    const top = Math.min(k.max, [10, 10, 20, 50, 100][level - 1] || 100);
    if (op === 'x' || op === '/') {
      const t = this.pick(k.tables);
      const n = this.rnd(level >= 3 ? 2 : 1, level >= 2 ? 10 : 5);
      return op === 'x'
        ? { text: `${t} × ${n}`, answer: t * n, id: `mul:${t}x${n}` }
        : { text: `${t * n} ÷ ${t}`, answer: n, id: `div:${t * n}/${t}` };
    }
    if (op === '-') {
      const a = this.rnd(2, top);
      const b = this.rnd(1, a);
      return { text: `${a} − ${b}`, answer: a - b, id: `sub:${a}-${b}` };
    }
    const a = this.rnd(1, top - 1);
    const b = this.rnd(1, top - a);
    return { text: `${a} + ${b}`, answer: a + b, id: `add:${a}+${b}` };
  },
};

Arcade.CALC_GAMES = [
  { id: 'piste', icon: '📏', name: 'La piste des nombres', desc: 'Pose ton Pokémon au bon endroit sur la ligne. 60 secondes !', lower: false, unit: '' },
  { id: 'rangement', icon: '📶', name: 'Du plus petit au plus grand', desc: 'Remets les Pokémon dans l\'ordre de leurs nombres. 60 secondes !', lower: false, unit: '' },
  { id: 'cible', icon: '🎯', name: 'La cible', desc: 'Deux Poké Balls qui font le bon nombre. 60 secondes !', lower: false, unit: '' },
  { id: 'clavier', icon: '🔢', name: 'Le clavier éclair', desc: 'Calcule et tape le résultat toi-même. 60 secondes !', lower: false, unit: '' },
  { id: 'bulles', icon: '💧', name: 'Les bulles', desc: 'Éclate les bulles qui font le bon nombre avant qu\'elles s\'envolent.', lower: false, unit: '' },
  { id: 'bingo', icon: '🎲', name: 'Le bingo des tables', desc: 'Remplis une ligne de la grille avec tes tables. 75 secondes !', lower: false, unit: '' },
];

/* La piste des nombres: a number, a line with a few marks; tap where the
   number lives and the partner jumps there. Whole numbers up to 20 snap to
   their mark; beyond, a tap close enough counts — it is about knowing where
   a number is, not about a pixel. From route 33 the line goes from 0 to 1. */
Arcade.piste = function piste() {
  const k = Calc.know();
  this.items = [];
  let score = 0;
  const scoreChip = el('span', { class: 'chip' }, 'Points : 0');
  const stage = el('div', { class: 'act', style: 'width:100%' });

  const ask = () => {
    const L = this.level;
    // The line: its end, and the step its targets sit on.
    const unit = k.decimals && L >= 4;
    const end = unit ? 1 : L >= 3 ? k.max : Math.min(k.max, 20);
    const step = unit ? (L >= 5 ? 0.05 : 0.1) : end <= 20 ? 1 : end === 100 ? (L >= 4 ? 5 : 10) : (L >= 4 ? 50 : 100);
    const target = step * Calc.rnd(1, Math.round(end / step) - 1);
    const marks = end <= 20 ? end : 10;
    // Fewer and fewer written marks: every fifth, then the middle, then the ends.
    const labelled = (i) => i === 0 || i === marks || (L === 1 && i % (end <= 20 ? 5 : 2) === 0) || (L === 2 && i * 2 === marks);

    stage.innerHTML = '';
    const line = el('div', { class: 'piste' });
    for (let i = 0; i <= marks; i++) {
      line.append(el('i', { class: `piste-mark ${labelled(i) ? 'named' : ''}`, style: `left:${(i / marks) * 100}%` },
        labelled(i) ? el('small', {}, Calc.fmt((end / marks) * i)) : null));
    }
    const walker = el('img', { class: 'piste-walker', src: `sprites/art/${companionId()}.png`, alt: '' });
    line.append(walker);
    let done = false;
    line.addEventListener('click', (ev) => {
      if (done) return;
      done = true;
      const box = line.getBoundingClientRect();
      const ratio = Math.max(0, Math.min(1, (ev.clientX - box.left) / box.width));
      const tapped = ratio * end;
      // Marks under a finger's width apart forgive the neighbour.
      const slack = end <= 20 ? (box.width / end < 28 ? 1.5 : 0.5) : end * (L >= 4 ? 0.04 : 0.06);
      const right = Math.abs(tapped - target) <= slack;
      walker.style.left = `${ratio * 100}%`;
      walker.classList.add('on');
      this.items.push({ id: `piste:${Calc.fmt(target)}`, correct: right });
      if (right) {
        score += this.gain(walker);
        this.advance();
        scoreChip.textContent = `Points : ${score}`;
        Sfx.correct();
        burst('⭐');
      } else {
        Sfx.wrong();
        this.miss(walker);
        line.append(el('i', { class: 'piste-flag', style: `left:${(target / end) * 100}%` }, '🚩'));
      }
      setTimeout(ask, right ? 650 : 1500);
    });
    stage.append(el('div', { class: 'calc-show' }, Calc.fmt(target)), line);
    Calc.say(target);
  };

  const bar = this.countdown(60, () => this.gameOver('piste', score, false, '📏 La piste des nombres'));
  this.screen('📏 La piste des nombres', 'Touche la ligne, là où se trouve le nombre !', scoreChip, bar, stage);
  ask();
};

/* Du plus petit au plus grand: three to five Pokémon each carry a number;
   tap them in rising order. The higher the level, the closer the numbers. */
Arcade.rangement = function rangement() {
  const k = Calc.know();
  const faces = Calc.shuffle(this.roster().map((p) => p.id));
  let score = 0;
  let round = 0;
  const scoreChip = el('span', { class: 'chip' }, 'Points : 0');
  const stage = el('div', { class: 'act', style: 'width:100%' });

  const ask = () => {
    const L = this.level;
    const n = L <= 1 ? 3 : L <= 3 ? 4 : 5;
    const top = Math.min(k.max, [10, 20, 100, 100, 1000][L - 1]);
    // Close numbers from level 3: a window of twice their count.
    const lo = L >= 3 ? Calc.rnd(0, Math.max(0, top - 2 * n)) : 0;
    const hi = L >= 3 ? Math.min(top, lo + 2 * n) : top;
    const set = new Set();
    while (set.size < n) set.add(Calc.rnd(lo, hi));
    const order = [...set].sort((a, b) => a - b);
    let next = 0;

    stage.innerHTML = '';
    const row = el('div', { class: 'rang-row' });
    Calc.shuffle(order).forEach((v, i) => {
      const card = el('button', { class: 'rang-card' },
        el('img', { src: `sprites/art/${faces[(round * 5 + i) % Math.max(1, faces.length)] || 25}.png`, alt: '' }),
        el('b', {}, Calc.fmt(v)));
      card.addEventListener('click', () => {
        if (card.disabled) return;
        if (v !== order[next]) {
          Sfx.wrong();
          this.miss(card);
          card.classList.remove('bad'); void card.offsetWidth; card.classList.add('bad');
          return;
        }
        card.disabled = true;
        card.classList.add('good');
        card.style.order = String(next);
        Sfx.tap();
        next++;
        if (next < n) return;
        score += this.gain(card, n - 2);
        this.advance(3);
        scoreChip.textContent = `Points : ${score}`;
        Sfx.correct();
        burst('⭐');
        round++;
        setTimeout(ask, 700);
      });
      row.append(card);
    });
    stage.append(row);
  };

  const bar = this.countdown(60, () => this.gameOver('rangement', score, false, '📶 Du plus petit au plus grand'));
  this.screen('📶 Du plus petit au plus grand', 'Touche les nombres, du plus petit au plus grand !', scoreChip, bar, stage);
  ask();
};

/* La cible: a number on the target, six Poké Balls; exactly two of them add
   up to it. Whole tens once the course has reached 100. */
Arcade.cible = function cible() {
  const k = Calc.know();
  this.items = [];
  let score = 0;
  const scoreChip = el('span', { class: 'chip' }, 'Points : 0');
  const stage = el('div', { class: 'act', style: 'width:100%' });

  const ask = () => {
    const L = this.level;
    const tens = k.max >= 100 && L >= 3;
    const unit = tens ? 10 : 1;
    const top = tens ? 10 : Math.min(k.max, L === 1 ? 10 : 20);
    const total = Calc.rnd(Math.min(5, top), top);
    const a = Calc.rnd(1, total - 1);
    const values = [a, total - a];
    // Four more balls, none of which makes the total with another.
    for (let tries = 0; values.length < 6 && tries < 200; tries++) {
      const v = Calc.rnd(1, top);
      if (values.includes(v) || values.some((w) => w + v === total) || v * 2 === total) continue;
      values.push(v);
    }
    let first = null;

    stage.innerHTML = '';
    const balls = el('div', { class: 'cible-balls' });
    Calc.shuffle(values).forEach((v) => {
      const ball = el('button', { class: 'cible-ball' }, Calc.fmt(v * unit));
      ball.addEventListener('click', () => {
        if (ball.disabled) return;
        if (!first) { first = { ball, v }; ball.classList.add('picked'); Sfx.tap(); return; }
        if (first.ball === ball) { first = null; ball.classList.remove('picked'); return; }
        const pair = first;
        first = null;
        const right = pair.v + v === total;
        this.items.push({ id: `add:${pair.v * unit}+${v * unit}`, correct: right });
        if (!right) {
          Sfx.wrong();
          this.miss(ball);
          pair.ball.classList.remove('picked');
          return;
        }
        [...balls.children].forEach((b) => { b.disabled = true; });
        pair.ball.classList.add('good');
        ball.classList.add('good');
        score += this.gain(ball);
        this.advance();
        scoreChip.textContent = `Points : ${score}`;
        Sfx.correct();
        burst('🎯');
        setTimeout(ask, 650);
      });
      balls.append(ball);
    });
    stage.append(el('div', { class: 'cible-target' }, '🎯 ', el('b', {}, Calc.fmt(total * unit))), balls);
    Calc.say(total * unit);
  };

  const bar = this.countdown(60, () => this.gameOver('cible', score, false, '🎯 La cible'));
  this.screen('🎯 La cible', 'Touche deux Poké Balls pour faire le nombre de la cible !', scoreChip, bar, stage);
  ask();
};

/* Le clavier éclair: the one place where the answer is typed, not picked
   among tiles — nothing to eliminate, the result has to be known. Two tries;
   after the second the answer is shown and the next one comes. */
Arcade.clavier = function clavier() {
  this.items = [];
  let score = 0;
  const scoreChip = el('span', { class: 'chip' }, 'Points : 0');
  const stage = el('div', { class: 'act', style: 'width:100%' });

  const ask = () => {
    const q = Calc.question(this.level);
    let typed = '';
    let tries = 0;
    let locked = false;
    const shown = el('div', { class: 'calc-show' });
    const paint = () => { shown.textContent = `${q.text} = ${typed || '?'}`; };
    paint();
    const press = (key) => {
      if (locked) return;
      if (key === '⌫') typed = typed.slice(0, -1);
      else if (key !== 'OK') typed = (typed + key).slice(0, 5);
      paint();
      if (key !== 'OK' || !typed) return;
      const right = Number(typed) === q.answer;
      if (tries === 0) this.items.push({ id: q.id, correct: right });
      tries++;
      if (right) {
        locked = true;
        if (tries === 1) { score += this.gain(shown); this.advance(); } else { score += 1; this.streak = 0; this.paintCombo(); }
        scoreChip.textContent = `Points : ${score}`;
        shown.classList.add('found');
        Sfx.correct();
        burst('⭐');
        setTimeout(ask, 600);
        return;
      }
      Sfx.wrong();
      this.miss(shown);
      typed = '';
      if (tries < 2) return paint();
      locked = true;
      shown.textContent = `${q.text} = ${q.answer}`;
      shown.classList.add('told');
      setTimeout(ask, 1600);
    };
    const pad = el('div', { class: 'keypad' },
      ['1', '2', '3', '4', '5', '6', '7', '8', '9', '⌫', '0', 'OK'].map((key) =>
        el('button', { class: `key ${key === 'OK' ? 'key-ok' : key === '⌫' ? 'key-del' : ''}`, onclick: () => press(key) }, key)));
    stage.innerHTML = '';
    stage.append(shown, pad);
  };

  const bar = this.countdown(60, () => this.gameOver('clavier', score, false, '🔢 Le clavier éclair'));
  this.screen('🔢 Le clavier éclair', 'Calcule, tape le résultat, puis touche OK !', scoreChip, bar, stage);
  ask();
};

/* Les bulles: a number at the top; bubbles rise with a calculation each,
   some worth that number. Pop those before they float away. The number
   changes every three pops; bubbles come faster with the level. */
Arcade.bulles = function bulles() {
  const k = Calc.know();
  this.items = [];
  let score = 0;
  let total = 0;
  let pops = 0;
  const scoreChip = el('span', { class: 'chip' }, 'Points : 0');
  const goal = el('b', {});
  const sky = el('div', { class: 'bulles-sky' });

  // A calculation worth v, or one that is not.
  const worth = (v) => {
    const kinds = ['+'];
    if (k.minus) kinds.push('-');
    const t = k.tables.filter((x) => v % x === 0 && v / x <= 10 && v / x >= 1);
    if (t.length) kinds.push('x');
    const kind = Calc.pick(kinds);
    if (kind === 'x') { const x = Calc.pick(t); return { text: `${x} × ${v / x}`, id: `mul:${x}x${v / x}` }; }
    if (kind === '-') { const b = Calc.rnd(1, Math.max(1, Math.min(10, k.max - v))); return { text: `${v + b} − ${b}`, id: `sub:${v + b}-${b}` }; }
    const a = Calc.rnd(0, v);
    return { text: `${a} + ${v - a}`, id: `add:${a}+${v - a}` };
  };
  const newGoal = () => {
    const top = Math.min(k.max, [10, 10, 20, 20, 50][this.level - 1]);
    let next = total;
    while (next === total) next = Calc.rnd(Math.min(4, top), top);
    total = next;
    goal.textContent = Calc.fmt(total);
    goal.classList.remove('pop'); void goal.offsetWidth; goal.classList.add('pop');
    Calc.say(total);
  };
  const spawn = () => {
    if (!document.body.contains(sky)) return;
    let v = total;
    if (Math.random() >= 0.42) { while (v === total) v = Math.max(1, total + Calc.rnd(-3, 3)); }
    const q = worth(v);
    const bubble = el('button', { class: 'bulle', style: `left:${Calc.rnd(4, 78)}%;animation-duration:${Math.max(4.2, 7.5 - this.level * 0.6)}s` }, q.text);
    bubble.addEventListener('animationend', () => bubble.remove());
    bubble.addEventListener('click', () => {
      if (bubble.disabled) return;
      bubble.disabled = true;
      // Judged now, not when it rose: the number may have changed since.
      const good = v === total;
      this.items.push({ id: q.id, correct: good });
      if (!good) {
        Sfx.wrong();
        this.miss(bubble);
        bubble.classList.add('bad');
        return;
      }
      bubble.classList.add('popped');
      setTimeout(() => bubble.remove(), 250);
      score += this.gain(bubble);
      this.advance(5);
      scoreChip.textContent = `Points : ${score}`;
      Sfx.correct();
      if (++pops % 3 === 0) newGoal();
    });
    sky.append(bubble);
  };

  const bar = this.countdown(75, () => { clearInterval(feed); this.gameOver('bulles', score, false, '💧 Les bulles'); });
  this.screen('💧 Les bulles', 'Éclate les bulles qui font le nombre du haut !', scoreChip, bar,
    el('div', { class: 'cible-target' }, '= ', goal), sky);
  newGoal();
  spawn();
  // A steady stream, a little denser with each level. Tied to the screen: it
  // stops by itself when the sky is gone.
  const feed = setInterval(() => (document.body.contains(sky) ? spawn() : clearInterval(feed)), 1100);
};

/* Le bingo des tables: a 3 × 3 grid of results; a multiplication is called,
   tap its result. A full line — row, column or diagonal — is a bingo: bonus
   points and a new grid. */
Arcade.bingo = function bingo() {
  const k = Calc.know();
  const tables = k.tables.length ? k.tables : [2, 5];
  this.items = [];
  let score = 0;
  const scoreChip = el('span', { class: 'chip' }, 'Points : 0');
  const stage = el('div', { class: 'act', style: 'width:100%' });
  const LINES = [[0, 1, 2], [3, 4, 5], [6, 7, 8], [0, 3, 6], [1, 4, 7], [2, 5, 8], [0, 4, 8], [2, 4, 6]];

  const deal = () => {
    // Nine different results, each with the multiplication that gives it.
    const cells = [];
    for (let tries = 0; cells.length < 9 && tries < 400; tries++) {
      const t = Calc.pick(tables);
      const n = Calc.rnd(this.level >= 3 ? 2 : 1, 10);
      if (!cells.some((c) => c.v === t * n)) cells.push({ v: t * n, t, n, done: false });
    }
    const shown = el('div', { class: 'calc-show' });
    const grid = el('div', { class: 'bingo-grid' });
    let asked = null;
    const call = () => {
      asked = Calc.pick(cells.filter((c) => !c.done));
      shown.textContent = `${asked.t} × ${asked.n}`;
    };
    cells.forEach((c, i) => {
      const tile = el('button', { class: 'bingo-cell' }, String(c.v));
      tile.addEventListener('click', () => {
        if (c.done || !asked) return;
        const right = c === asked;
        this.items.push({ id: `mul:${asked.t}x${asked.n}`, correct: right });
        if (!right) { Sfx.wrong(); this.miss(tile); return; }
        c.done = true;
        tile.classList.add('done');
        score += this.gain(tile);
        this.advance();
        Sfx.correct();
        const line = LINES.find((l) => l.includes(i) && l.every((j) => cells[j].done));
        if (line) {
          asked = null;
          line.forEach((j) => grid.children[j].classList.add('line'));
          score += 5 * this.level;
          this.popup(grid, `BINGO ! +${5 * this.level}`, 'hot');
          Sfx.fanfare();
          confetti(60);
          setTimeout(deal, 1100);
        } else {
          call();
        }
        scoreChip.textContent = `Points : ${score}`;
      });
      grid.append(tile);
    });
    stage.innerHTML = '';
    stage.append(shown, grid);
    call();
  };

  const bar = this.countdown(75, () => this.gameOver('bingo', score, false, '🎲 Le bingo des tables'));
  this.screen('🎲 Le bingo des tables', 'Calcule, et touche le résultat dans la grille !', scoreChip, bar, stage);
  deal();
};
