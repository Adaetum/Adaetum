// Measures the narration and writes cut.json: where each line sits in ../audio/narration.mp3 and when each phrase starts.
// Run it again whenever the narration is rebuilt:  node cult/cut.mjs     (needs ffmpeg)
import fs from 'node:fs'; import path from 'node:path'; import { spawnSync } from 'node:child_process'; import { fileURLToPath } from 'node:url';
const here = path.dirname(fileURLToPath(import.meta.url)), read = f => JSON.parse(fs.readFileSync(path.join(here, '..', f)));
const lines = read('narration.json'), shots = read('objectives.json'), r3 = x => Math.round(x * 1000) / 1000;
const log = spawnSync('ffmpeg', ['-hide_banner', '-nostats', '-i', path.join(here, '../audio/narration.mp3'), '-af', 'silencedetect=noise=-38dB:d=0.13', '-f', 'null', '-'], { maxBuffer: 1e8 }).stderr.toString();
// Speech is whatever lies between two silences.
const edges = [...log.matchAll(/silence_(start|end): ([\d.]+)/g)].map(m => [m[1], +m[2]]), speech = []; let open = 0;
for (const [kind, t] of edges) { if (kind === 'start') { if (t - open > .06) speech.push([open, t]); } else open = t; }
let at = 0; const cut = lines.map((text, i) => {
  const from = at, to = at += shots[i]?.seconds || 124 / 24, parts = speech.filter(([a, b]) => (a + b) / 2 > from && (a + b) / 2 < to);
  const a = parts[0][0] - .04, b = parts.at(-1)[1] + .09;
  return { text, from: r3(a), to: r3(b), beats: parts.map(p => r3(p[0] - a)) };
});
fs.writeFileSync(path.join(here, 'cut.json'), '[\n' + cut.map(c => JSON.stringify(c)).join(',\n') + '\n]\n');
console.log(cut.length, 'lines,', r3(cut.reduce((s, c) => s + c.to - c.from, 0)), 'seconds of speech');
