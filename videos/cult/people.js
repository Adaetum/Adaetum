// The cast: normal people who happen to be in a cult. person() stands someone on (x, y); about 700 px tall at k = 1.
import { g, NAVY, GOLD, ROBE, ROBED, WINE, CREAM, clamp, lerp, el, box, path, line, sigil, at, clip } from './kit.js';

const robe = { top: ROBE, topD: ROBED, robe: 1 };
export const MAYA = { ...robe, hair: 'bob', hairC: '#c8452b', hairL: '#e46b48', brow: '#8c2c1b', skin: '#f6b78e', skinD: '#e39a70', in: CREAM, logo: '#23807a', shoe: '#23a094', leg: '#33458c', legD: '#28376f' };
export const SAM = { ...robe, hair: 'beard', up: 1, hairC: '#2b1c1a', brow: '#2b1c1a', skin: '#a8694a', skinD: '#8c5238', in: '#5b6bb5', logo: CREAM, shoe: '#f28a2e', leg: '#b99a6b', legD: '#9c8056', glasses: 1, ph: .9 };
export const JUNE = { ...robe, hair: 'bun', hairC: '#d9d5df', hairL: '#f3f0f6', brow: '#a49eb0', skin: '#e2a67e', skinD: '#c98a62', in: '#f0a6b8', logo: ROBE, shoe: '#7a4fd0', leg: '#5a5470', legD: '#484359', glasses: 1, ph: 1.7 };
export const GARY = { hair: 'thin', hairC: '#6a4a2f', brow: '#6a4a2f', skin: '#f1b793', skinD: '#d99872', top: '#7f9cc4', topD: '#6681a8', in: '#fff', tie: '#d8a02c', shoe: '#4a3a33', leg: '#6d6558', legD: '#5a5348', ph: .4 };

export const YOUNG_GARY = { ...GARY, hair: 'mop' };
const SHIRT = () => { for (const [x, y, c] of [[-50, -430, '#fff3c4'], [20, -450, '#fff3c4'], [56, -380, '#ffd24a'], [-14, -370, '#ffd24a'], [-60, -330, '#fff3c4'], [30, -300, '#fff3c4']]) for (let i = 0; i < 5; i++) el(x + Math.cos(i * 1.257) * 13, y + Math.sin(i * 1.257) * 13, 9, 9, c); };
export const BEACH_GARY = { ...GARY, tee: SHIRT, top: '#2b9fc4', topD: '#1f7c9c', leg: '#e8734a', legD: '#c95a34' };
export const BURNT_GARY = { ...BEACH_GARY, skin: '#f08a6c', skinD: '#d56a4e' };
export const POPPY = { hair: 'tails', hairC: '#6a4a2f', hairL: '#8a6544', brow: '#573c26', skin: '#f3bd99', skinD: '#dc9d78', top: '#f2b632', topD: '#d3951c', tee: () => { box(-26, -412, 52, 52, 6, '#4fb04a'); line('#2c7a38', 5, 'M-26 -386L26 -386M0 -412L0 -360'); }, shoe: '#e8413c', leg: '#5b6bb5', legD: '#46549a', ph: 1.2, hd: 1.32 };

const apron = (c, d) => () => { path(c, 'M-44 -440L44 -440L58 -230L-58 -230Z'); path(d, 'M20 -440L44 -440L58 -230L26 -230Z'); line(c, 9, 'M-40 -438L-52 -490M40 -438L52 -490'); box(-26, -330, 52, 40, 6, d); };
export const ROSA = { hair: 'bun', hairC: '#2f2230', hairL: '#574059', brow: '#2f2230', skin: '#d99b74', skinD: '#bd7f5a', top: '#c5557a', topD: '#a34062', tee: apron(CREAM, '#e6dcc4'), shoe: '#3b3a58', leg: '#4a4f73', legD: '#3a3e60', ph: .6 };
export const BAKER = { ...GARY, hair: 'thin', hairC: '#b5b0b8', brow: '#8f8a94', skin: '#e2a67e', skinD: '#c98a62', top: '#f4f1ea', topD: '#d9d4c8', tee: apron('#8fb7d9', '#739cbf'), ph: 2.1, hat: () => { path('#e6e1d6', 'M-70 -70L-76 -128Q-130 -150 -96 -196Q-70 -226 -34 -208Q0 -246 40 -208Q84 -224 100 -186Q120 -146 76 -128L70 -70Z'); path('#fffdf7', 'M-70 -70L-76 -128Q-130 -150 -96 -196Q-70 -226 -34 -208Q0 -240 30 -204Q50 -150 40 -70Z'); } };
export const PETE = { hair: 'mop', hairC: '#8a5a34', brow: '#6e4526', skin: '#f6c49e', skinD: '#e0a57c', top: '#4c8a63', topD: '#3b6f4e', tee: () => { line('#d7eadc', 5, 'M-16 -476L-18 -420M16 -476L18 -420'); box(-44, -320, 88, 56, 14, '#3b6f4e'); }, glasses: 1, shoe: '#e8e6f2', leg: '#4a5f8f', legD: '#3a4c76', ph: 1.5 };
export const PRIYA = { hair: 'bob', hairC: '#231a2b', hairL: '#46365a', brow: '#231a2b', skin: '#b97a55', skinD: '#9c6242', top: '#e08a2e', topD: '#c0721c', tee: () => { path('#fffaf0', 'M-22 -490L22 -490L0 -452Z'); }, shoe: '#3b3a58', leg: '#3b3a58', legD: '#2c2b45', ph: 2.3 };
export const KIT = { ...robe, hair: 'mop', hairC: '#d9a23f', brow: '#a87722', skin: '#f3bd99', skinD: '#dc9d78', in: '#8fdcf0', logo: ROBE, shoe: '#f2b632', leg: '#5b6bb5', legD: '#46549a', ph: 1.9 };

// The people in the persona films and the ads.
const collar = c => () => path(c, 'M-26 -490L26 -490L0 -446Z'), hood = (c, d) => () => { line(c, 5, 'M-16 -476L-18 -420M16 -476L18 -420'); box(-44, -320, 88, 56, 14, d); }, open = (c, d) => () => { path(c, 'M-28 -490L28 -490L36 -230L-36 -230Z'); line(d, 5, 'M-28 -490L-36 -230M28 -490L36 -230'); };
export const DEV = { hair: 'mop', hairC: '#1d1a20', brow: '#1d1a20', skin: '#c98d62', skinD: '#ab734c', top: '#5b6bb5', topD: '#46549a', tee: hood('#dfe4ff', '#46549a'), shoe: '#e8e6f2', leg: '#3b3a58', legD: '#2c2b45', ph: .3 };
export const MARCUS = { hair: 'beard', hairC: '#2b1c1a', brow: '#2b1c1a', skin: '#8c5a3c', skinD: '#70452c', top: '#4a5f6f', topD: '#394b59', in: '#fff', tie: '#c5557a', shoe: '#2c2b45', leg: '#3a3e52', legD: '#2c2f40', ph: 1.1 };
export const DANA = { hair: 'bob', hairC: '#8d8794', hairL: '#b5b0bd', brow: '#6f6a78', skin: '#f0c3a0', skinD: '#d6a47f', top: '#4c8a7d', topD: '#3a6f64', tee: open(CREAM, '#3a6f64'), glasses: 1, shoe: '#6d4630', leg: '#6d6558', legD: '#5a5348', ph: 1.8 };
export const JORDAN = { hair: 'mop', hairC: '#7a3b2a', brow: '#612c1f', skin: '#f3c3a2', skinD: '#dba381', top: '#8fb7d9', topD: '#739cbf', tee: () => { for (let i = 0; i < 6; i++) line('#fff', 5, `M${-80 + i * 32} -500L${-80 + i * 32} -230`); for (const y of [-430, -370, -310]) el(0, y, 7, 7, NAVY); }, shoe: '#e8734a', leg: '#8fb7d9', legD: '#739cbf', ph: 2.5 };
export const ALEX = { hair: 'bun', hairC: '#7a4a2a', hairL: '#a06a40', brow: '#5e3820', skin: '#e8b48e', skinD: '#cc9670', top: '#f2b632', topD: '#d3951c', tee: collar(CREAM), shoe: '#e8413c', leg: '#46549a', legD: '#37437e', ph: .8 };
export const CAROL = { hair: 'bun', hairC: '#e6e2ea', hairL: '#fff', brow: '#aaa5b4', skin: '#f3c8ad', skinD: '#dba88b', top: '#b58fc9', topD: '#9a74ae', tee: () => { open(CREAM, '#9a74ae')(); for (let i = 0; i < 7; i++) el(-36 + i * 12, -468 + Math.sin(i / 6 * Math.PI) * 26, 7, 7, '#fff'); }, glasses: 1, shoe: '#7a4522', leg: '#7d7689', legD: '#686174', ph: 1.4 };
export const FRANK = { hair: 'thin', hairC: '#e6e2ea', brow: '#b5b0bd', skin: '#eeb99b', skinD: '#d2997a', top: '#8f6b4a', topD: '#765639', tee: open('#e9dcc0', '#765639'), glasses: 1, shoe: '#4a3a33', leg: '#6d6558', legD: '#5a5348', ph: 2.2 };
export const CHAD = { hair: 'mop', hairC: '#d9b04a', brow: '#a8822c', skin: '#f6c49e', skinD: '#e0a57c', top: '#2f3568', topD: '#23295a', tee: open('#fff', '#23295a'), shoe: '#fff', leg: '#b99a6b', legD: '#9c8056', ph: .1 };
export const RILEY = { hair: 'tails', hairC: '#23807a', hairL: '#3aa79f', brow: '#17605b', skin: '#f3bd99', skinD: '#dc9d78', top: '#e8734a', topD: '#c95a34', tee: hood('#fff', '#c95a34'), shoe: '#3b3a58', leg: '#46549a', legD: '#37437e', ph: 1.6 };
export const MARIA = { hair: 'bob', hairC: '#3b2320', hairL: '#6b4036', brow: '#3b2320', skin: '#cf9169', skinD: '#b3764f', top: '#2f7d6b', topD: '#246355', tee: open(CREAM, '#246355'), shoe: '#7a1c2a', leg: '#3b3a58', legD: '#2c2b45', ph: 2.8 };

// Arm targets are wrist positions from the feet: [back arm, front arm], each [x, y, bend, held item].
export const POSE = {
  praise: (t, h) => { const w = Math.sin(t * 5) * 16; return [[-168, -606 + w, -1], [174, -600 + w, 1, h]]; }, hips: h => [[-96, -262, 1], [100, -262, -1, h]], down: h => [[-104, -236, 1], [104, -236, -1, h]], shock: () => [[-108, -588, -1], [110, -588, 1]],
  hold: h => [[-96, -262, 1], [112, -372, 1, h]], point: (x = 230, y = -470, h) => [[-96, -262, 1], [x, y, -1, h]], shrug: () => [[-176, -400, 1], [176, -400, -1]], both: h => [[34, -350, -1], [96, -350, 1, h]], pray: () => [[-6, -410, 1], [30, -410, -1]], think: () => [[30, -330, -1], [20, -462, -1]], cheer: (t, h) => { const w = Math.abs(Math.sin(t * 9)) * 30; return [[-140, -616 - w, -1], [146, -616 - w, 1, h]]; },
};
export const blend = (a, b, k) => k <= 0 ? a : k >= 1 ? b : a.map((p, i) => [lerp(p[0], b[i][0], k), lerp(p[1], b[i][1], k), k < .5 ? p[2] : b[i][2], k < .5 ? p[3] : b[i][3]]);

function arm(p, sx, sy, hx, hy, bend, held, flip) {
  const A = 112, B = 104; let dx = hx - sx, dy = hy - sy, d = Math.hypot(dx, dy) || 1; const m = A + B - 2; if (d > m) { dx *= m / d; dy *= m / d; hx = sx + dx; hy = sy + dy; d = m; }
  const a = Math.acos(clamp((A * A + d * d - B * B) / (2 * A * d), -1, 1)), b = Math.atan2(dy, dx) + a * bend, ex = sx + Math.cos(b) * A, ey = sy + Math.sin(b) * A, f = Math.atan2(hy - ey, hx - ex);
  line(p.topD, 50, `M${sx} ${sy + 3}L${ex} ${ey}L${hx} ${hy}`); line(p.top, 46, `M${sx} ${sy}L${ex} ${ey}L${hx - Math.cos(f) * 4} ${hy - Math.sin(f) * 4}`);
  g.save(); g.translate(hx, hy); g.rotate(f); if (p.robe) { path(p.top, 'M-74 -23L4 -40L4 40L-74 23Z'); path(p.topD, 'M-74 8L4 14L4 40L-74 23Z'); el(4, 0, 11, 40, WINE); line(GOLD, 6, 'M-8 -37L-8 37'); } else box(-8, -26, 16, 52, 7, p.topD);
  if (held) { g.save(); g.translate(40, 0); g.rotate(-f); if (flip < 0) g.scale(-1, 1); held(); g.restore(); }
  box(6, -20, 38, 40, 17, p.skin); for (let i = 0; i < 3; i++) line(p.skinD, 2.5, `M34 ${-8 + i * 9}L43 ${-8 + i * 9}`); g.save(); g.translate(16, -16 * bend); g.rotate(-.7 * bend); box(-4, -9, 32, 17, 8, p.skin); g.restore(); g.restore();
}

// Moods: smile, grin, bliss, shock, worry, sad, meh.
export function head(p, x, y, k, { mood = 'smile', look = 0, tilt = 0, shades = 0 } = {}, t = 0) {
  g.save(); g.translate(x, y); g.rotate(tilt); g.scale(k, k); const L = look, beard = p.hair === 'beard';
  if (p.up) { path(p.top, 'M0 -158C-96 -146 -122 -60 -112 20C-108 62 -92 92 -70 106L70 106C92 92 108 62 112 20C122 -60 96 -146 0 -158Z'); path(p.topD, 'M0 -158C96 -146 122 -60 112 20C108 62 92 92 70 106L40 106C84 60 92 -80 0 -158Z'); path(WINE, 'M0 -122C-74 -114 -92 -50 -88 16C-84 62 -60 90 -40 100L40 100C60 90 84 62 88 16C92 -50 74 -114 0 -122Z'); }
  if (p.hair === 'bob') path(p.hairC, 'M-88 -20C-98 -118 -40 -142 6 -138C70 -134 98 -92 90 -18C92 30 90 62 74 74L-72 74C-92 60 -90 20 -88 -20Z');
  if (p.hair === 'tails') { for (const s of [-1, 1]) { el(s * 98, 0, 30, 56, p.hairC, s * -.25); box(s * 80 - 9, -48, 18, 20, 6, '#e8413c'); } path(p.hairC, 'M-82 10C-96 -124 96 -124 82 10Z'); }
  if (p.hair === 'bun' && !p.up) { el(6, -138, 40, 36, p.hairC); path(p.hairC, 'M-82 10C-96 -124 96 -124 82 10Z'); }
  box(-26, 30, 52, 64, 18, p.skinD); el(-72, 0, 15, 20, p.skinD); el(72, 0, 15, 20, p.skin); path(p.skin, 'M-70 -50C-70 -104 70 -104 70 -50L70 14C70 58 34 80 0 80C-34 80 -70 58 -70 14Z');
  if (p.hair === 'bob') { path(p.hairC, 'M-78 -14C-84 -96 -40 -124 8 -122C66 -118 86 -84 80 -8C70 -30 58 -48 36 -66C6 -44 -42 -36 -62 -40C-70 -32 -74 -22 -78 -14Z'); line(p.hairL, 6, 'M-30 -104C-4 -114 26 -110 44 -98'); }
  if (p.hair === 'bun') path(p.hairC, 'M-78 -10C-84 -116 84 -116 78 -10C62 -44 34 -62 0 -64C-34 -62 -62 -44 -78 -10Z');
  if (p.hair === 'mop' || p.hair === 'tails') path(p.hairC, 'M-78 -10C-88 -132 88 -132 78 -10C62 -44 34 -62 0 -64C-34 -62 -62 -44 -78 -10Z');
  if (p.hair === 'bun') line(p.hairL, 5, 'M-10 -150C4 -158 20 -154 28 -144');
  if (p.hair === 'thin') { path(p.hairC, 'M-76 8C-82 -34 -78 -58 -62 -66L-60 -24Z M76 8C82 -34 78 -58 62 -66L60 -24Z'); line(p.hairC, 6, 'M-34 -88C-10 -104 20 -100 40 -84M-26 -94C0 -112 24 -106 46 -90'); }
  if (beard) { path(p.hairC, 'M-71 -6L-71 24C-68 74 -30 98 0 98C30 98 68 74 71 24L71 -6C62 10 52 22 36 24C14 14 -14 14 -36 24C-52 22 -62 10 -71 -6Z'); path(p.hairC, 'M-72 -34C-78 -112 78 -112 72 -34C50 -62 -50 -62 -72 -34Z'); }
  const w = mood === 'shock' ? 1 : 0, low = mood === 'sad' || mood === 'worry', shut = (t + (p.ph || 0)) % 2.7 < .09, ey = beard ? -8 : -14;
  for (const s of [-1, 1]) { const ex = s * 28 + L * 9; if (mood === 'bliss' || shut) line(NAVY, 6, `M${ex - 12} ${ey}Q${ex} ${ey - (mood === 'bliss' && !shut ? 13 : -4)} ${ex + 12} ${ey}`); else { if (w) el(ex, ey, 16, 18, '#fff'); el(ex + L * 3 * w, ey, w ? 7 : 8.5, w ? 8 : 10.5, NAVY); if (!w) el(ex + 3, ey - 4, 2.6, 2.6, '#fff'); if (mood === 'meh') box(ex - 14, ey - 14, 28, 11, 2, p.skin); }
    const by = ey - 24 - w * 10, o = low ? 9 : -4 * w, i = low ? -7 : 0; line(p.brow, 7, `M${ex - 15} ${by + (s < 0 ? o : i)}Q${ex} ${by - 7} ${ex + 15} ${by + (s > 0 ? o : i)}`); }
  if (p.glasses) { g.strokeStyle = NAVY; g.lineWidth = 5; for (const s of [-1, 1]) { g.beginPath(); g.arc(s * 29 + L * 8, ey + 1, 25, 0, 7); g.stroke(); } line(NAVY, 5, `M${-4 + L * 8} ${ey}L${4 + L * 8} ${ey}`); }
  if (shades) { for (const s of [-1, 1]) box(s * 29 + L * 8 - 25, ey - 16, 50, 36, 14, NAVY); line(NAVY, 7, `M-68 ${ey - 8}L68 ${ey - 8}`); for (const s of [-1, 1]) line('#6f74a8', 5, `M${s * 29 + L * 8 - 12} ${ey + 2}l10 -10`); }
  line(p.skinD, 5, `M${L * 10} ${ey + 12}Q${L * 10 + 9} ${ey + 26} ${L * 10 - 2} ${ey + 27}`); el(-46 + L * 4, 24, 13, 8, 'rgba(230,90,80,.22)'); el(46 + L * 4, 24, 13, 8, 'rgba(230,90,80,.22)');
  const my = beard ? 42 : 44, mx = L * 8, lip = beard ? '#d98a78' : '#7c2b31';
  if (w) el(mx, my + 4, 12, 16, '#5a1624'); else if (mood === 'grin') { path('#5a1624', `M${mx - 26} ${my - 6}L${mx + 26} ${my - 6}Q${mx + 22} ${my + 22} ${mx} ${my + 22}Q${mx - 22} ${my + 22} ${mx - 26} ${my - 6}Z`); path('#fff', `M${mx - 23} ${my - 6}L${mx + 23} ${my - 6}L${mx + 20} ${my + 2}L${mx - 20} ${my + 2}Z`); } else line(lip, 5.5, low ? `M${mx - 16} ${my + 9}Q${mx} ${my - 5} ${mx + 16} ${my + 9}` : mood === 'meh' ? `M${mx - 15} ${my + 4}L${mx + 15} ${my + 4}` : `M${mx - 17} ${my}Q${mx} ${my + 14} ${mx + 17} ${my}`);
  if (p.hat) p.hat();
  if (p.hair === 'bob') { el(-73, 24, 7, 7, '#ffd24a'); el(73, 24, 7, 7, '#ffd24a'); } g.restore();
}

const TORSO = 'M-58 -482C-90 -474 -96 -440 -92 -400L-78 -236L78 -236L92 -400C96 -440 90 -474 58 -482Z';
// o: flip, mood, look, tilt, jump, kneel (0..1), sit, lean, arms, walk (phase)
export function person(p, x, y, k, o = {}, t = 0) {
  const flip = o.flip || 1, j = o.jump || 0, kn = o.sit ? .62 : o.kneel || 0, b = Math.sin(t * 3.2 + (p.ph || 0)) * 3, st = o.walk === undefined ? 0 : Math.sin(o.walk * 7) * 26;
  g.save(); el(x, y + 4, (120 + kn * 50) * k, 15 * k, 'rgba(20,19,46,.18)'); g.translate(x, y); g.scale(k * flip, k); g.translate(0, -j * 46);
  if (kn > .4) { // folded legs under the robe, or over the edge of a seat
    if (o.sit) for (const s of [-1, 1]) { line(s < 0 ? p.legD : p.leg, 54, `M${s * 40} -120L${s * 46} -34`); path(p.shoe, `M${s * 46 - 28} -30L${s * 46 + 22} -30Q${s * 46 + 56} -24 ${s * 46 + 58} -6L${s * 46 - 28} -6Z`); box(s * 46 - 30, -9, 90, 11, 5, '#fff'); }
    const f = o.sit ? -70 : 0; if (p.tee) { path(p.leg, 'M-80 -236L80 -236L96 -96Q96 -84 82 -84L-82 -84Q-96 -84 -96 -96Z'); path(p.legD, 'M36 -236L80 -236L96 -96Q96 -84 82 -84L30 -84Z'); line(p.legD, 6, 'M0 -170L0 -86'); } else path(p.robe ? p.top : p.leg, `M-78 ${-150 + f}C-150 ${-120 + f} -168 ${-50 + f} -160 ${f}L160 ${f}C168 ${-50 + f} 150 ${-120 + f} 78 ${-150 + f}Z`); if (!p.tee) path(p.robe ? p.topD : p.legD, `M60 ${-150 + f}C150 ${-120 + f} 168 ${-50 + f} 160 ${f}L40 ${f}Z`); if (p.robe) line(GOLD, 6, `M-156 ${-4 + f}L156 ${-4 + f}`);
  } else {
    if (p.robe) path(p.topD, 'M-80 -300C-96 -200 -112 -110 -118 -34L118 -34C112 -110 96 -200 80 -300Z');
    for (const s of [-1, 1]) { const K = s * (p.robe ? 34 : 30) + (j ? s * 26 * j : 0) + s * st; line(s < 0 ? p.legD : p.leg, 54, `M${s * 20} -270L${s * 24 + s * st * .4} -150L${K + s * 2 - (s < 0 ? j * 22 : 0)} -34`); path(p.shoe, `M${K - 28} -30L${K + 22} -30Q${K + 56} -24 ${K + 58} -6L${K - 28} -6Z`); box(K - 30, -9, 90, 11, 5, '#fff'); }
    if (p.robe) { path(p.top, 'M-80 -300C-96 -200 -112 -110 -118 -34L-52 -34C-44 -120 -34 -200 -26 -300Z'); path(p.topD, 'M80 -300C96 -200 112 -110 118 -34L52 -34C44 -120 34 -200 26 -300Z'); line(GOLD, 6, 'M-52 -34C-44 -120 -34 -200 -26 -300M52 -34C44 -120 34 -200 26 -300M-116 -37L-52 -37M52 -37L116 -37'); }
  }
  g.translate(0, b + (kn > .4 ? (o.sit ? 50 : 106) : 0)); if (o.lean) { g.translate(0, -240); g.rotate(o.lean); g.translate(0, 240); }
  const A = o.arms || POSE.down(); if (A[0]) arm(p, -62, -440, A[0][0], A[0][1], A[0][2], A[0][3], flip);
  path(p.top, TORSO); clip(TORSO, () => { g.fillStyle = p.topD; g.fillRect(34, -500, 90, 300); if (p.robe) { path(p.in, 'M-26 -490L26 -490L22 -230L-22 -230Z'); line(GOLD, 6, 'M-26 -484L-22 -236M26 -484L22 -236'); sigil(0, -385, .34, p.logo); g.fillStyle = GOLD; g.fillRect(-100, -268, 200, 15); } else if (p.tee) { path(p.skinD, 'M-26 -490L26 -490Q0 -448 -26 -490Z'); p.tee(); } else { path(p.in, 'M-30 -490L30 -490L0 -440Z'); path(p.tie, 'M-12 -478L12 -478L8 -462L18 -330L0 -308L-18 -330L-8 -462Z'); g.fillStyle = '#4a3a33'; g.fillRect(-100, -254, 200, 20); } });
  if (p.robe) { line(GOLD, 8, 'M-34 -258L-40 -196M-26 -258L-22 -186'); el(-40, -192, 8, 12, GOLD); el(-22, -182, 8, 12, GOLD); if (!p.up) { path(p.top, 'M-64 -486C-104 -512 -78 -540 -40 -520L40 -520C78 -540 104 -512 64 -486L30 -470L-30 -470Z'); path(p.topD, 'M40 -520C78 -540 104 -512 64 -486L30 -470L18 -480Z'); path(p.in, 'M-24 -500L24 -500L20 -455L-20 -455Z'); } }
  head(p, (o.look || 0) * 5, -560 - ((p.hd || 1) - 1) * 70, 1.06 * (p.hd || 1), o, t); if (o.over) o.over(); if (A[1]) arm(p, 64, -440, A[1][0], A[1][1], A[1][2], A[1][3], flip); g.restore();
}
