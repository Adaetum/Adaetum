// Puts the scenes on the clock. A scene names the narration lines it covers; its length comes from the voice, so nothing is timed by hand.
import * as K from './kit.js';
import { ROBE, ROBED, GOLD, WINE, NAVY, box, path, line, sigil, text, tag, at, seg, smooth, back, fade } from './kit.js';

export const FPS = 30, LEAD = .22, GAP = .26, CARD = 2;
// The explainer's narration is played slightly faster than it was read; the pitch stays the same (see sound.mjs).
export const TEMPO = 1.06;
// A film is a list of scenes read by the explainer's narrator, or { scenes, cast, gap } with its own recorded cast (voices/<cast>.json) at natural speed.
export const recording = f => f.cast ? { cut: `voices/${f.cast}.cut.json`, audio: `voices/${f.cast}.mp3`, tempo: 1 } : { cut: 'cut.json', audio: '../audio/narration.mp3', tempo: TEMPO };
export function assemble(film, cut) {
  const entries = film.scenes || film, tempo = recording(film).tempo, gap = film.gap ?? GAP;
  let T = 0; const scenes = entries.map(e => {
    const s = { ...e, start: T, voice: [] };
    if (e.card) s.d = e.len || CARD;
    else { let t = e.lead ?? LEAD; for (const n of e.lines) { if (s.voice.length) t += e.wait?.[n] ?? gap; const c = cut[n - 1], len = (c.to - c.from) / tempo; s.voice.push({ n, at: t, len, beats: c.beats.map(b => t + b / tempo), text: c.text, who: c.who, think: c.think, from: c.from, to: c.to }); t += len; } s.d = t + (e.tail ?? .3); s.b = s.voice.map(v => v.beats); }
    T += s.d = Math.round(s.d * FPS) / FPS; return s;
  });
  return { scenes, length: T, captions: scenes.flatMap(s => s.voice.flatMap(v => phrases(v, s.start))) };
}
// Break a line into caption-sized phrases, then pull each start onto the nearest pause in the voice.
function phrases(v, start) {
  let parts = v.text.split(/(?<=[,.:?!])(?<!a\.m\.)\s+/), out = [];
  for (const p of parts) { const last = out.at(-1); if (last && (last + ' ' + p).length <= 40 && !/[.?!]$/.test(last)) out[out.length - 1] += ' ' + p; else out.push(p); }
  out = out.flatMap(p => { if (p.length <= 54) return [p]; const w = p.split(' '); let a = ''; while (a.length + w[0].length < p.length / 2) a += (a ? ' ' : '') + w.shift(); return [a, w.join(' ')]; });
  let n = 0; const total = v.text.length, starts = out.map(p => { const g = v.at + v.len * n / total; n += p.length + 1; const near = v.beats.reduce((a, b) => Math.abs(b - g) < Math.abs(a - g) ? b : a); return Math.abs(near - g) < .5 ? near : g; });
  return out.map((s, i) => ({ who: v.who, think: v.think, text: s.replace(/[,.:]$/, ''), from: start + (i ? starts[i] : v.at), to: start + (starts[i + 1] ?? v.at + v.len + .15) }));
}
// Two curtains; shut = 1 covers the stage.
export function curtains(shut, t = 0) {
  if (shut <= 0) return; for (const s of [-1, 1]) at(960 + s * 960 * (1 - shut) * 1.06, 0, 1, () => { g().save(); g().scale(s, 1); box(-4, -20, 1000, 1120, 0, ROBE); for (let i = 0; i < 9; i++) { const x = 20 + i * 108; path(ROBED, `M${x} -20L${x + 46} -20Q${x + 40 + Math.sin(t * 1.5 + i) * 8} 500 ${x + 50} 1100L${x + 6} 1100Q${x + 22} 500 ${x} -20Z`); path(WINE, `M${x + 34} -20L${x + 48} -20Q${x + 44} 500 ${x + 52} 1100L${x + 40} 1100Q${x + 44} 500 ${x + 34} -20Z`); } box(-4, -20, 14, 1120, 0, GOLD); g().restore(); });
  box(0, -20, 1920, 96, 0, ROBED); for (let i = 0; i < 13; i++) { path(ROBE, `M${i * 160 - 80} 70Q${i * 160} 160 ${i * 160 + 80} 70Z`); line(GOLD, 7, `M${i * 160 - 80} 72Q${i * 160} 160 ${i * 160 + 80} 72`); }
}
const g = () => K.g;
export function drawFilm(ctx, film, t, { captions = true } = {}) {
  K.use(ctx); ctx.setTransform(1, 0, 0, 1, 0, 0); ctx.globalAlpha = 1; ctx.setLineDash([]); K.wash(NAVY); t = Math.min(film.length - 1e-4, Math.max(0, t));
  let i = film.scenes.findIndex(s => t < s.start + s.d - 1e-6); if (i < 0) i = film.scenes.length - 1; const s = film.scenes[i], lt = t - s.start, run = (x, u) => { ctx.save(); x.draw({ t: u, d: x.d, b: x.b, v: x.voice }); ctx.restore(); };
  if (!s.card) run(s, lt);
  else { const end = i === film.scenes.length - 1, shut = Math.min(smooth(seg(lt, 0, .42)), end ? 1 : 1 - smooth(seg(lt, s.d - .5, s.d))), prev = film.scenes[i - 1], next = film.scenes[i + 1]; if (lt < s.d / 2) { if (prev && !prev.card) run(prev, prev.d - .02); else K.wash(NAVY); } else if (next) run(next, 0); curtains(i ? shut : Math.max(shut, lt < s.d / 2 ? 1 : 0), lt);
    const k = back(seg(lt, .4, .72)) * (end ? 1 : 1 - seg(lt, s.d - .62, s.d - .45)); if (k > 0) at(960, 500, k, () => { K.box(-560, -340, 1120, 700, 40, ROBED); line(GOLD, 8, 'M-530 -310L530 -310L530 330L-530 330Z'); K.halo(0, -90, 130, lt); sigil(0, -90, 1.55); if (s.big) { text(s.card, 0, 230, Math.min(170, 170 * 1000 / K.width(s.card, 170)), K.CREAM, { shadow: WINE }); if (s.sub) text(s.sub, 0, 310, 48, GOLD, { w: 700 }); if (s.url) tag(s.url, 0, 425, 40); } else { text(s.card, 0, 215, Math.min(104, 104 * 940 / K.width(s.card, 104)), K.CREAM, { shadow: WINE }); if (s.sub) text(s.sub, 0, 290, 46, GOLD, { w: 700 }); } }); }
  if (captions) { const c = film.captions.find(c => t >= c.from - .04 && t < c.to); if (c) { const k = .85 + .15 * back(seg(t, c.from - .04, c.from + .12)); caption(c, k); } }
}
// The narrator speaks on navy, characters on cream; a thought is a cloud with a trail of bubbles.
function caption(c, k) {
  if (!c.who || c.who === 'presenter') return tag(c.text, 960, 1006, 50, { k, r: -.006 });
  if (!c.think) return tag(c.text, 960, 1006, 54, { k, bg: K.CREAM, fg: NAVY });
  at(960, 1000, k, () => { const s = c.text, w = K.width(s, 50) + 90; box(-w / 2, -42, w, 92, 46, 'rgba(20,19,46,.35)'); box(-w / 2, -48, w, 92, 46, '#dfe8ff'); K.el(-w / 2 - 22, 34, 14, 14, '#dfe8ff'); K.el(-w / 2 - 48, 52, 8, 8, '#dfe8ff'); K.g.font = 'italic 700 50px Arial, "Liberation Sans", sans-serif'; K.g.textAlign = 'center'; K.g.fillStyle = NAVY; K.g.fillText(s, 0, 16); });
}
