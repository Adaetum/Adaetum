"""Records a film's cast: reads voices/<film>.json, writes voices/<film>.mp3 and voices/<film>.cut.json (where each line and phrase starts).
Usage: KOKORO_DIR=/path/to/kokoro-models python3 cult/record.py holiday      needs kokoro-onnx, soundfile and ffmpeg
A cast member has a Kokoro voice (or a blend, "a*0.6+b*0.4"), a speed and a pitch; a line can override speed, and `say` fixes how it is read aloud."""
import json, os, subprocess, sys
from pathlib import Path
import numpy as np
import soundfile as sf
from kokoro_onnx import Kokoro

here, film = Path(__file__).resolve().parent / "voices", sys.argv[1]
script = json.loads((here / f"{film}.json").read_text())
models = Path(os.environ["KOKORO_DIR"])
kokoro = Kokoro(str(models / "kokoro-v1.0.onnx"), str(models / "voices-v1.0.bin"))
# espeak reads the product's name as a-DEE-rum; it is said a-DAY-tum.
FIX = {"ɐdˈiːɾəm": "ɐdˈeɪtəm", "ɐdˈiːtəm": "ɐdˈeɪtəm"}

def speak(line):
    who = script["cast"][line["who"]]
    parts = [(p.split("*") + ["1"])[:2] for p in who["voice"].split("+")]
    style, pitch = sum(kokoro.get_voice_style(n) * float(w) for n, w in parts), who.get("pitch", 1)
    ph = kokoro.tokenizer.phonemize(line.get("say", line["text"]), "en-us")
    for bad, good in FIX.items():
        ph = ph.replace(bad, good)
    # Raising the pitch by resampling also shortens the line, so it is read that much slower first.
    s, rate = kokoro.create(ph, voice=style, speed=line.get("speed", who["speed"]) / pitch, lang="en-us", is_phonemes=True)
    s = np.interp(np.arange(0, len(s) - 1, pitch), np.arange(len(s)), s).astype(np.float32)
    loud = np.flatnonzero(np.abs(s) > 0.012)
    s = s[max(0, loud[0] - int(.04 * rate)):loud[-1] + int(.12 * rate)]
    return s * (0.09 / np.sqrt(np.mean(s ** 2))), rate   # everyone equally loud

def phrases(s, rate):
    """Where speech starts again after a pause."""
    n = int(.01 * rate)
    quiet = [np.sqrt(np.mean(s[i:i + n] ** 2)) < .008 for i in range(0, len(s) - n, n)]
    beats, run = [.04], 0
    for i, q in enumerate(quiet):
        if not q and run >= 12 and i * .01 > .2:
            beats.append(round(i * .01, 3))
        run = run + 1 if q else 0
    return beats

at, out, cut = .3, [np.zeros(int(.3 * 24000), np.float32)], []
for i, line in enumerate(script["lines"], 1):
    s, rate = speak(line)
    d = len(s) / rate
    cut.append({"who": line["who"], **({"think": 1} if line.get("think") else {}), "text": line["text"], "from": round(at, 3), "to": round(at + d, 3), "beats": phrases(s, rate)})
    print(f"{i:2d} {line['who']:9s} {d:5.2f}s  {len(cut[-1]['beats'])} phrases  {line['text']}")
    out += [s, np.zeros(int(.3 * rate), np.float32)]
    at += d + int(.3 * rate) / rate
wav = here / f"{film}.wav"
sf.write(wav, np.concatenate(out), rate)
subprocess.run(["ffmpeg", "-v", "error", "-y", "-i", str(wav), "-ar", "44100", "-b:a", "160k", str(here / f"{film}.mp3")], check=True)
wav.unlink()
(here / f"{film}.cut.json").write_text("[\n" + ",\n".join(json.dumps(c, ensure_ascii=False) for c in cut) + "\n]\n")
print(f"{at:.1f} seconds")
