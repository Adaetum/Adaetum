// What plays, in order. `lines` are 1-based lines of ../narration.json; a card is a chapter curtain with no voice.
import * as p1 from './scenes/part1.js'; import * as p2 from './scenes/part2.js'; import * as p3 from './scenes/part3.js'; import * as h from './scenes/holiday.js'; import * as pt from './scenes/pete.js'; import * as o from './scenes/once.js'; import * as st from './scenes/storage.js'; import * as ch from './scenes/choices.js'; import * as pp from './scenes/personas.js'; import * as ad from './scenes/ads.js'; import * as su from './scenes/summon.js'; import * as lg from './scenes/lag.js';
export const part1 = [
  { card: 'Adaetum', sub: 'Host your own gods', big: 1, len: 2.6 },
  { lines: [1, 2], draw: p1.tribute }, { lines: [3, 4], draw: p1.home }, { lines: [5], draw: p1.problems }, { lines: [6], draw: p1.lap }, { lines: [7], draw: p1.vms }, { lines: [8], draw: p1.rented }, { lines: [9], draw: p1.byhand }, { lines: [10], draw: p1.prayer }, { lines: [11], draw: p1.drift }, { lines: [12], draw: p1.tumble },
  { lines: [13], draw: p1.kube }, { lines: [14], draw: p1.spof }, { lines: [15, 16], draw: p1.homes }, { lines: [17], draw: p1.globe }, { lines: [18], draw: p1.tradeoff },
  { card: 'The idea', sub: 'A god that looks after itself' }, { lines: [19], draw: p1.whatif }, { lines: [20], draw: p1.rolling }, { lines: [21], draw: p1.heal, tail: .7 }, { lines: [22], draw: p1.plan }, { lines: [23], draw: p1.scry }, { lines: [24], draw: p1.awaken }, { lines: [25], draw: p1.payoff, tail: .8 },
];
export const part2 = [
  { card: 'The pantheon', sub: 'Every tool, and what it does' }, { lines: [26, 27], draw: p2.wires }, { lines: [28], draw: p2.council }, { lines: [29], draw: p2.rocky }, { lines: [30], draw: p2.rke }, { lines: [31], draw: p2.gitops }, { lines: [32], draw: p2.secrets }, { lines: [33], draw: p2.guard }, { lines: [34], draw: p2.front }, { lines: [35], draw: p2.access }, { lines: [36], draw: p2.watch }, { lines: [37], draw: p2.helper },
  { card: 'When things go wrong', sub: 'Gary next door, and us' }, { lines: [38], draw: p2.intro, tail: .8 },
  ...['dies', 'disk', 'crash', 'badchange', 'handedit', 'expired', 'leaked', 'patching', 'unseal', 'addone', 'removeone', 'attack', 'rebuild', 'outage', 'busy'].map((k, i) => ({ lines: [39 + i], draw: p2[k], tail: .62 })),
];
export const part3 = [
  { card: 'The initiation', sub: 'From one command to a living cluster' }, { lines: [54, 55], draw: p3.init }, { lines: [56], draw: p3.repo }, { lines: [57], draw: p3.providers }, { lines: [58], draw: p3.profile }, { lines: [59], draw: p3.rockyIso }, { lines: [60], draw: p3.belt }, { lines: [61], draw: p3.roles }, { lines: [62], draw: p3.creds },
  { lines: [63], draw: p3.usbBoot }, { lines: [64], draw: p3.payload }, { lines: [65], draw: p3.waits }, { lines: [66], draw: p3.joinOrStart }, { lines: [67], draw: p3.phases }, { lines: [68], draw: p3.build }, { lines: [69], draw: p3.authority }, { lines: [70], draw: p3.follow }, { lines: [71], draw: p3.exam }, { lines: [72], draw: p3.burn, tail: .9 },
  { card: 'Choose your faith', sub: 'An honest comparison' }, { lines: [73], draw: p3.roads }, { lines: [74], draw: p3.stacks }, { lines: [75], draw: p3.cost }, { lines: [76], draw: p3.support }, { lines: [77], draw: p3.maturity }, { lines: [78], draw: p3.adaetum }, { lines: [79], draw: p3.choose }, { lines: [80], draw: p3.standard }, { lines: [81], draw: p3.finale, tail: 2.2 },
  { card: 'Adaetum', sub: 'github.com/Adaetum/Adaetum', big: 1, len: 4 },
];
export const explainer = [...part1, ...part2, ...part3];

// A scenario: its own cast (voices/holiday.json), natural speed and room to breathe. `wait` is the pause before a line; `mood` picks the music.
export const holiday = { cast: 'holiday', gap: .55, scenes: [
  { card: 'It Was Fine When We Left', sub: 'Gary goes on holiday', big: 1, len: 3.4 },
  { lines: [1, 2], draw: h.rig, mood: 'sunny', lead: .7, wait: { 2: 1.1 }, tail: 1.2 }, { lines: [3], draw: h.leave, mood: 'sunny', lead: .8, tail: 2.7 },
  { lines: [4, 5, 6], draw: h.stops, mood: 'still', lead: 1.5, wait: { 5: 1, 6: 1.1 }, tail: 1.7 }, { lines: [7, 8, 9], draw: h.denial, mood: 'sunny', lead: 1.3, wait: { 8: .6, 9: 1 }, tail: 1.6 },
  { lines: [10], draw: h.breakfast, mood: 'sunny', lead: 1, tail: .8 }, { lines: [11], draw: h.pool, mood: 'sunny', lead: 1, tail: .8 }, { lines: [12], draw: h.bedtime, mood: 'sunny', lead: 1, tail: .8 }, { lines: [13], draw: h.deadpan, mood: 'none', lead: .6, tail: 1.3 },
  { lines: [14, 15, 16], draw: h.locked, mood: 'sneaky', lead: .9, wait: { 15: .9, 16: 1.3 }, tail: 1.7 }, { lines: [17, 18, 19], draw: h.other, mood: 'sunny', lead: .7, wait: { 18: 1.5, 19: 1 }, tail: 1.1 },
  { lines: [20, 21], draw: h.home, mood: 'none', lead: .8, wait: { 21: .6 }, tail: .9 }, { lines: [22, 23], draw: h.notRouter, mood: 'sneaky', lead: .6, wait: { 23: .9 }, tail: 1 }, { lines: [24], draw: h.whyDns, mood: 'sneaky', lead: .6, tail: .9 }, { lines: [25], draw: h.blamePi, mood: 'sneaky', lead: .6, tail: 1.2 }, { lines: [26, 27], draw: h.theOther, mood: 'still', lead: 1, wait: { 27: 1.4 }, tail: 1.8 },
  { lines: [28, 29], draw: h.fence, mood: 'still', lead: 1.2, wait: { 29: 1.1 }, tail: 1.8 },
  { card: 'Adaetum', sub: 'Go on holiday.', url: 'github.com/Adaetum/Adaetum', big: 1, len: 5 },
] };
const URL = 'github.com/Adaetum/Adaetum', close = sub => ({ card: 'Adaetum', sub, url: URL, big: 1, len: 5 });
export const pete = { cast: 'pete', gap: .55, scenes: [
  { card: 'The One Who Knew', sub: 'Pete is leaving', big: 1, len: 3.2 },
  { lines: [1, 2], draw: pt.lastDay, mood: 'sunny', lead: .8, wait: { 2: .8 }, tail: 1.2 }, { lines: [3, 4], draw: pt.inHere, mood: 'sunny', lead: .8, wait: { 4: .7 }, tail: 2.5 }, { lines: [5, 6], draw: pt.ordersStop, mood: 'still', lead: 1, wait: { 6: 1.3 }, tail: 1 },
  { lines: [7], draw: pt.loaves, mood: 'sneaky', lead: .7, tail: 1 }, { lines: [8, 9, 10], draw: pt.again, mood: 'sneaky', lead: 1.1, wait: { 9: .8, 10: .9 }, tail: 1.2 },
  { lines: [11, 12, 13, 14], draw: pt.handover, mood: 'sunny', lead: .8, wait: { 12: 1, 13: 1, 14: .7 }, tail: 1.2 }, { lines: [15, 16], draw: pt.newcomer, mood: 'sunny', lead: .8, wait: { 16: 1.7 }, tail: 1.3 }, { lines: [17, 18], draw: pt.dinner, mood: 'still', lead: 1.3, wait: { 18: 1.2 }, tail: 1.8 }, close("It's written down."),
] };
export const once = { cast: 'once', gap: .55, scenes: [
  { card: 'Just This Once', sub: 'A very small change', big: 1, len: 3.2 },
  { lines: [1, 2, 3], draw: o.friday, mood: 'sunny', lead: .8, wait: { 2: .8, 3: .9 }, tail: 1.4 }, { lines: [4], draw: o.monday, mood: 'still', lead: 1, tail: 1.3 }, { lines: [5, 6, 7], draw: o.swapped, mood: 'still', lead: 1.4, wait: { 6: 1.2, 7: .9 }, tail: 1.5 }, { lines: [8, 9, 10], draw: o.notThat, mood: 'sneaky', lead: .9, wait: { 9: 1.3, 10: 1.3 }, tail: 1.3 },
  { lines: [11, 12, 13, 14, 15], draw: o.putBack, mood: 'sunny', lead: .8, wait: { 12: .9, 13: .7, 14: .9, 15: 1.5 }, tail: 2 }, { lines: [16, 17, 18], draw: o.noChange, mood: 'sunny', lead: .8, wait: { 17: 1.7, 18: .8 }, tail: 1.6 }, close('It remembers.'),
] };
export const storage = { cast: 'storage', gap: .55, scenes: [
  { card: 'Storage Full', sub: 'Eleven years of photos', big: 1, len: 3 },
  { lines: [1, 2], draw: st.party1, mood: 'sunny', lead: .9, wait: { 2: .9 }, tail: .7 }, { lines: [3, 4], draw: st.choose, mood: 'sneaky', lead: .5, wait: { 4: 1.2 }, tail: 1.4 }, { lines: [5], draw: st.prices, mood: 'still', lead: .8, tail: 1.3 }, { lines: [6, 7, 8], draw: st.leaving, mood: 'sneaky', lead: .8, wait: { 7: 1.3, 8: 1 }, tail: 1.4 },
  { lines: [9, 10, 11], draw: st.atHome, mood: 'sunny', lead: .8, wait: { 10: .9, 11: .7 }, tail: 1.5 }, { lines: [12, 13], draw: st.addDisk, mood: 'sunny', lead: .7, wait: { 13: 1.6 }, tail: 1.3 }, close('Your photos live with you.'),
] };

// In depth: what each tool does, why it is here, and which rival came close.
export const choices = { cast: 'choices', gap: .5, scenes: [
  { card: "Why These Gods?", sub: "Every tool, and why it's here", big: 1, len: 3.4 },
  { lines: [1, 2, 3], draw: ch.council, mood: 'sunny', lead: .8, wait: { 2: 0.8, 3: 0.6 }, tail: 1.1 },
  { lines: [4], draw: ch.four, mood: 'sunny', lead: .8, tail: 1.1 },
  { card: "The ground", sub: "What everything stands on", len: 2.4 },
  { lines: [5, 6], draw: ch.rockyJob, mood: 'sunny', lead: .8, wait: { 6: 0.7 }, tail: 1.1 },
  { lines: [7, 8], draw: ch.rockyPick, mood: 'sunny', lead: .8, wait: { 8: 0.7 }, tail: 1.1 },
  { lines: [9], draw: ch.ansibleJob, mood: 'sunny', lead: .8, tail: 1.1 },
  { lines: [10, 11, 12], draw: ch.ansiblePick, mood: 'sunny', lead: .8, wait: { 11: 0.6, 12: 0.8 }, tail: 1.1 },
  { lines: [13, 14], draw: ch.rkeJob, mood: 'sunny', lead: .8, wait: { 14: 0.7 }, tail: 1.1 },
  { lines: [15, 16], draw: ch.rkePick, mood: 'sunny', lead: .8, wait: { 16: 0.6 }, tail: 1.1 },
  { lines: [17], draw: ch.hornJob, mood: 'sunny', lead: .8, tail: 1.1 },
  { lines: [18, 19, 20], draw: ch.hornPick, mood: 'sunny', lead: .8, wait: { 19: 0.6, 20: 0.9 }, tail: 1.1 },
  { card: "The plan", sub: "What should be running", len: 2.4 },
  { lines: [21], draw: ch.teaJob, mood: 'sunny', lead: .8, tail: 1.1 },
  { lines: [22, 23, 24], draw: ch.teaPick, mood: 'sunny', lead: .8, wait: { 23: 0.6, 24: 0.8 }, tail: 1.1 },
  { lines: [25, 26, 27, 28], draw: ch.argoJob, mood: 'sunny', lead: .8, wait: { 26: 0.7, 27: 0.6, 28: 1 }, tail: 1.1 },
  { lines: [29], draw: ch.argoPick, mood: 'sunny', lead: .8, tail: 1.1 },
  { card: "The keys", sub: "Who gets in, and to what", len: 2.4 },
  { lines: [30, 31], draw: ch.baoJob, mood: 'sunny', lead: .8, wait: { 31: 0.8 }, tail: 1.1 },
  { lines: [32, 33], draw: ch.baoPick, mood: 'sunny', lead: .8, wait: { 33: 0.8 }, tail: 1.1 },
  { lines: [34], draw: ch.esoJob, mood: 'sunny', lead: .8, tail: 1.1 },
  { lines: [35, 36], draw: ch.esoPick, mood: 'sunny', lead: .8, wait: { 36: 0.6 }, tail: 1.1 },
  { lines: [37], draw: ch.authJob, mood: 'sunny', lead: .8, tail: 1.1 },
  { lines: [38, 39, 40], draw: ch.authPick, mood: 'sunny', lead: .8, wait: { 39: 0.6, 40: 0.8 }, tail: 1.1 },
  { lines: [41, 42, 43], draw: ch.wardenJob, mood: 'sunny', lead: .8, wait: { 42: 0.8, 43: 0.7 }, tail: 1.1 },
  { lines: [44], draw: ch.wardenPick, mood: 'sunny', lead: .8, tail: 1.1 },
  { card: "The doors", sub: "In, out, and who's knocking", len: 2.4 },
  { lines: [45], draw: ch.tailJob, mood: 'sunny', lead: .8, tail: 1.1 },
  { lines: [46, 47, 48, 49], draw: ch.tailPick, mood: 'sunny', lead: .8, wait: { 47: 0.6, 48: 0.9, 49: 0.9 }, tail: 1.1 },
  { lines: [50, 51], draw: ch.cloudJob, mood: 'sunny', lead: .8, wait: { 51: 0.8 }, tail: 1.1 },
  { lines: [52, 53, 54], draw: ch.doorJob, mood: 'sunny', lead: .8, wait: { 53: 0.8, 54: 0.8 }, tail: 1.1 },
  { lines: [55, 56], draw: ch.doorPick, mood: 'still', lead: .8, wait: { 56: 0.9 }, tail: 1.1 },
  { lines: [57, 58, 59, 60], draw: ch.certJob, mood: 'sunny', lead: .8, wait: { 58: 0.8, 59: 0.7, 60: 1 }, tail: 1.1 },
  { card: "The night watch", sub: "While you're asleep", len: 2.4 },
  { lines: [61], draw: ch.promJob, mood: 'still', lead: .8, tail: 1.1 },
  { lines: [62, 63, 64], draw: ch.promPick, mood: 'still', lead: .8, wait: { 63: 0.6, 64: 0.9 }, tail: 1.1 },
  { lines: [77], draw: lg.shareWatch, mood: 'still', lead: .8, tail: 1.1 },
  { lines: [65, 66, 67, 68], draw: ch.kuredJob, mood: 'still', lead: .8, wait: { 66: 0.8, 67: 0.6, 68: 1 }, tail: 1.1 },
  { lines: [69], draw: ch.kuredNote, mood: 'still', lead: .8, tail: 1.1 },
  { lines: [70, 71, 72], draw: ch.agentJob, mood: 'still', lead: .8, wait: { 71: 0.8, 72: 0.6 }, tail: 1.1 },
  { card: "So, why these?", sub: "And would we change our minds?", len: 2.4 },
  { lines: [73, 74], draw: ch.rivals, mood: 'sunny', lead: .8, wait: { 74: 0.9 }, tail: 1.1 },
  { lines: [75, 76], draw: ch.first, mood: 'sunny', lead: .8, wait: { 76: 0.9 }, tail: 1.1 },
  close("It's all been introduced."),
] };
// The install, cut open: how each stage works and why it is there.
export const summon = { cast: 'summon', gap: .55, scenes: [
  { card: "The Summoning", sub: "How a blank machine wakes up", big: 1, len: 3.4 },
  { lines: [1, 2, 3], draw: su.empty, mood: 'sunny', lead: 0.8, wait: { 2: 0.9, 3: 0.6 }, tail: 1.1 },
  { lines: [4, 5, 6], draw: su.fence, mood: 'sunny', lead: 0.8, wait: { 5: 0.8, 6: 1.2 }, tail: 1.3 },
  { lines: [7], draw: su.again, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { card: "The preparations", sub: "One command, eight steps", len: 2.4 },
  { lines: [8], draw: su.window8, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { lines: [9, 10, 11], draw: su.copy, mood: 'sunny', lead: 0.8, wait: { 10: 0.9, 11: 0.6 }, tail: 1.1 },
  { lines: [12], draw: su.three, mood: 'sunny', lead: 0.8, tail: 0.9 },
  { lines: [13], draw: su.github, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { lines: [14, 15], draw: su.cloudflare, mood: 'sunny', lead: 0.8, wait: { 15: 0.8 }, tail: 1.1 },
  { lines: [16], draw: su.tailscale, mood: 'still', lead: 0.8, tail: 1.1 },
  { lines: [17, 18, 19, 20, 21], draw: su.freePlans, mood: 'sunny', lead: 0.8, wait: { 18: 0.8, 19: 0.9, 20: 0.6, 21: 1.2 }, tail: 1.6 },
  { lines: [22, 23], draw: su.others, mood: 'sunny', lead: 0.8, wait: { 23: 0.7 }, tail: 1.1 },
  { lines: [24], draw: su.keys, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { lines: [25, 26, 27], draw: su.password, mood: 'sunny', lead: 0.8, wait: { 26: 1, 27: 1.1 }, tail: 1.3 },
  { lines: [28, 29], draw: su.onPaper, mood: 'sunny', lead: 0.8, wait: { 29: 1.2 }, tail: 1.4 },
  { card: "The vessel", sub: "Built somewhere clean", len: 2.4 },
  { lines: [30, 31, 32], draw: su.workshop, mood: 'sunny', lead: 0.8, wait: { 31: 0.8, 32: 0.6 }, tail: 1.1 },
  { lines: [33, 34, 35], draw: su.fingerprint, mood: 'sunny', lead: 0.8, wait: { 34: 0.9, 35: 0.7 }, tail: 1.1 },
  { lines: [36, 37], draw: su.stick, mood: 'sunny', lead: 0.8, wait: { 37: 0.8 }, tail: 1.1 },
  { lines: [38, 39], draw: su.tomorrow, mood: 'sunny', lead: 0.8, wait: { 39: 0.6 }, tail: 1.1 },
  { card: "The awakening", sub: "One start, then hands off", len: 2.4 },
  { lines: [40, 41, 42], draw: su.warning, mood: 'still', lead: 0.8, wait: { 41: 0.8, 42: 1 }, tail: 1.1 },
  { lines: [43, 44], draw: su.boot, mood: 'sunny', lead: 0.8, wait: { 44: 0.9 }, tail: 1.1 },
  { lines: [45, 46], draw: su.rightTime, mood: 'sneaky', lead: 0.8, wait: { 46: 1.2 }, tail: 1.4 },
  { lines: [47, 48], draw: su.lookRound, mood: 'still', lead: 0.8, wait: { 48: 0.8 }, tail: 1.4 },
  { lines: [49, 50, 51, 52], draw: su.twoClusters, mood: 'still', lead: 0.8, wait: { 50: 0.7, 51: 0.8, 52: 0.6 }, tail: 1.5 },
  { lines: [53], draw: su.override, mood: 'still', lead: 0.8, tail: 1.1 },
  { card: "The floors light up", sub: "From the bottom, one at a time", len: 2.4 },
  { lines: [54], draw: su.deliver, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { lines: [55, 56, 57, 58, 59], draw: su.firstFloor, mood: 'sunny', lead: 0.8, wait: { 56: 0.8, 57: 0.6, 58: 0.8, 59: 0.8 }, tail: 1.3 },
  { lines: [60], draw: su.rising, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { lines: [61], draw: su.vaultOpen, mood: 'sunny', lead: 0.8, tail: 1.3 },
  { lines: [62, 63], draw: su.powerCut, mood: 'still', lead: 0.8, wait: { 63: 1.3 }, tail: 1.1 },
  { lines: [64], draw: su.moveIn, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { lines: [65, 66, 67], draw: su.planHome, mood: 'sunny', lead: 0.8, wait: { 66: 0.8, 67: 0.6 }, tail: 1.4 },
  { lines: [68, 69], draw: su.test, mood: 'sneaky', lead: 0.8, wait: { 69: 1.4 }, tail: 1.3 },
  { card: "When it goes wrong", sub: "Because sometimes it does", len: 2.4 },
  { lines: [70, 71, 72, 73], draw: su.wontLight, mood: 'still', lead: 1, wait: { 71: 1, 72: 0.7, 73: 0.9 }, tail: 1.1 },
  { lines: [74, 75, 76], draw: su.tally, mood: 'sneaky', lead: 0.8, wait: { 75: 0.9, 76: 1.4 }, tail: 1.6 },
  { lines: [77, 78], draw: su.carryOn, mood: 'sunny', lead: 0.8, wait: { 78: 0.8 }, tail: 1.4 },
  { card: "Burning the ladder", sub: "Midnight, more or less", len: 2.4 },
  { lines: [79, 80, 81], draw: su.drawerLeft, mood: 'still', lead: 0.8, wait: { 80: 0.9, 81: 0.9 }, tail: 1.3 },
  { lines: [82, 83], draw: su.packKit, mood: 'still', lead: 0.8, wait: { 83: 1.1 }, tail: 1.2 },
  { lines: [84, 85], draw: su.gotPaper, mood: 'none', lead: 0.8, wait: { 85: 1 }, tail: 1.3 },
  { lines: [86, 87], draw: su.burn, mood: 'still', lead: 0.8, wait: { 87: 1.6 }, tail: 1.8 },
  { lines: [88, 89], draw: su.morning, mood: 'sunny', lead: 1.2, wait: { 89: 0.8 }, tail: 1.1 },
  { lines: [90], draw: su.second, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { lines: [95], draw: lg.shareSummon, mood: 'sunny', lead: .8, tail: 1.1 },
  { lines: [91], draw: su.notBackup, mood: 'sunny', lead: 0.8, tail: 1.1 },
  { lines: [92, 93, 94], draw: su.overFence, mood: 'sunny', lead: 0.8, wait: { 93: 0.8, 94: 1.3 }, tail: 1.8 },
  close("Answer the questions. Have some tea."),
] };
// One short film per kind of person (adaetum/agent/docs/persona-review.md). They share one recording.
export const for_sam = { cast: 'people', gap: .55, scenes: [
  { card: "The Cupboard", sub: "Sam, who runs things at home", big: 1, len: 2.8 },
  { lines: [1, 2, 3], draw: pp.cupboard1, mood: 'sunny', lead: .8, wait: { 2: 0.9, 3: 1.3 }, tail: 1.1 },
  { lines: [4, 5], draw: pp.cupboard2, mood: 'sunny', lead: .8, wait: { 5: 1.1 }, tail: 1.1 },
  { ...close("Know what's in your cupboard."), len: 4 },
] };
export const for_priya = { cast: 'people', gap: .55, scenes: [
  { card: "Who Changed It?", sub: "Priya, who looks after the platform", big: 1, len: 2.8 },
  { lines: [6, 7, 8], draw: pp.tuesday, mood: 'sneaky', lead: .8, wait: { 7: 0.8, 8: 0.7 }, tail: 1.1 },
  { lines: [9, 10], draw: pp.named, mood: 'sunny', lead: .8, wait: { 10: 0.9 }, tail: 1.1 },
  { ...close("Every change has a name."), len: 4 },
] };
export const for_dev = { cast: 'people', gap: .55, scenes: [
  { card: "It Works on Mine", sub: "Dev, who builds the app", big: 1, len: 2.8 },
  { lines: [11, 12], draw: pp.mine, mood: 'sunny', lead: .8, wait: { 12: 0.8 }, tail: 1.1 },
  { lines: [13, 14, 15], draw: pp.preview, mood: 'sunny', lead: .8, wait: { 14: 0.9, 15: 0.9 }, tail: 1.1 },
  { ...close("Try it before everyone else does."), len: 4 },
] };
export const for_marcus = { cast: 'people', gap: .55, scenes: [
  { card: "Password One", sub: "Marcus, who worries about security", big: 1, len: 2.8 },
  { lines: [16, 17, 18, 19], draw: pp.shared, mood: 'sneaky', lead: .8, wait: { 17: 0.6, 18: 0.7, 19: 1.2 }, tail: 1.1 },
  { lines: [20, 21, 22], draw: pp.ownkeys, mood: 'sunny', lead: .8, wait: { 21: 0.8, 22: 0.6 }, tail: 1.1 },
  { ...close("One person, one key."), len: 4 },
] };
export const for_dana = { cast: 'people', gap: .55, scenes: [
  { card: "Under the Backup", sub: "Dana, who asks about backups", big: 1, len: 2.8 },
  { lines: [23, 24, 25, 26], draw: pp.where, mood: 'sneaky', lead: .8, wait: { 24: 0.6, 25: 0.7, 26: 1.2 }, tail: 1.1 },
  { lines: [27, 28], draw: pp.away, mood: 'sunny', lead: .8, wait: { 28: 0.9 }, tail: 1.1 },
  { ...close("Keep the plan somewhere else."), len: 4 },
] };
export const for_jordan = { cast: 'people', gap: .55, scenes: [
  { card: "3 A.M.", sub: "Jordan, who is on call", big: 1, len: 2.8 },
  { lines: [29, 30], draw: pp.forty, mood: 'still', lead: .8, wait: { 30: 0.9 }, tail: 1.1 },
  { lines: [31, 32, 33], draw: pp.nine, mood: 'still', lead: .8, wait: { 32: 0.8, 33: 1 }, tail: 1.1 },
  { ...close("It can wait until nine."), len: 4 },
] };
export const for_alex = { cast: 'people', gap: .55, scenes: [
  { card: "Is It the Internet?", sub: "Alex, who lives with an expert", big: 1, len: 2.8 },
  { lines: [34, 35], draw: pp.internet, mood: 'sunny', lead: .8, wait: { 35: 1.3 }, tail: 1.1 },
  { lines: [36, 37, 38, 39], draw: pp.calm, mood: 'sunny', lead: .8, wait: { 37: 0.8, 38: 0.7, 39: 0.9 }, tail: 1.1 },
  { ...close("Nobody has to guess."), len: 4 },
] };
export const for_carol = { cast: 'people', gap: .55, scenes: [
  { card: "It's in the Cupboard", sub: "Carol and Frank, who just want the photos", big: 1, len: 2.8 },
  { lines: [40, 41], draw: pp.where2, mood: 'sunny', lead: .8, wait: { 41: 0.8 }, tail: 1.1 },
  { lines: [42, 43, 44], draw: pp.photos, mood: 'sunny', lead: .8, wait: { 43: 0.9, 44: 1.1 }, tail: 1.1 },
  { ...close("You don't have to know how it works."), len: 4 },
] };
export const for_chad = { cast: 'people', gap: .55, scenes: [
  { card: "Nine Customers", sub: "Chad, who is starting a company", big: 1, len: 2.8 },
  { lines: [45, 46, 47], draw: pp.bill, mood: 'sunny', lead: .8, wait: { 46: 0.9, 47: 0.9 }, tail: 1.1 },
  { lines: [48, 49, 50, 51], draw: pp.small, mood: 'sunny', lead: .8, wait: { 49: 0.8, 50: 1, 51: 0.7 }, tail: 1.1 },
  { ...close("Add one when you need one."), len: 4 },
] };
export const for_maria = { cast: 'people', gap: .55, scenes: [
  { card: "Who Is Trevor?", sub: "Maria, who pays the bills", big: 1, len: 2.8 },
  { lines: [52, 53, 54], draw: pp.nine9, mood: 'sunny', lead: .8, wait: { 53: 0.8, 54: 1.1 }, tail: 1.1 },
  { lines: [55, 56, 57], draw: pp.list, mood: 'sunny', lead: .8, wait: { 56: 0.8, 57: 0.8 }, tail: 1.1 },
  { ...close("One list, and it's yours."), len: 4 },
] };
export const for_riley = { cast: 'people', gap: .55, scenes: [
  { card: "Honestly?", sub: "Riley has one app. Priya has teams.", big: 1, len: 2.8 },
  { lines: [58, 59, 60, 61], draw: pp.no, mood: 'sunny', lead: .8, wait: { 59: 0.9, 60: 0.9, 61: 0.7 }, tail: 1.1 },
  { lines: [65, 66], draw: lg.shareRiley, mood: 'sunny', lead: .6, wait: { 66: 0.7 }, tail: 1.1 },
  { lines: [62, 67, 68, 69, 70], draw: pp.walls, mood: 'sunny', lead: .8, wait: { 67: 0.6, 68: 0.6, 69: 0.9, 70: 0.7 }, tail: 1.1 },
  { ...close("We'd rather say so now."), len: 4 },
] };
export const lag = { cast: 'lag', gap: .55, scenes: [
  { card: "Just Give It More", sub: "A film about lag", big: 1, len: 2.8 },
  { lines: [1, 2, 3, 4], draw: lg.tonight, mood: 'sunny', lead: 1, wait: { 2: 1, 3: 1.1, 4: 2.4 }, tail: 1.2 },
  { lines: [5, 6, 7, 8, 9], draw: lg.week, mood: 'sneaky', lead: .8, wait: { 6: .7, 7: 1.6, 8: 1, 9: 3 }, tail: 1.4 },
  { card: "Cut it open", sub: "What is a virtual machine?", len: 2.4 },
  { lines: [10, 11, 12, 13], draw: lg.house6, mood: 'sunny', lead: .8, wait: { 11: .9, 12: 1.1, 13: .8 }, tail: 1.2 },
  { lines: [14, 15, 16], draw: lg.squeeze, mood: 'sneaky', lead: .8, wait: { 15: .9, 16: 1.3 }, tail: 1.6 },
  { card: "How big should it be?", sub: "Somebody has to keep count", len: 2.4 },
  { lines: [17, 18], draw: lg.howBig, mood: 'sunny', lead: .8, wait: { 18: .8 }, tail: 1.3 },
  { lines: [19, 20, 21, 22], draw: lg.noted, mood: 'sunny', lead: .8, wait: { 20: 1.4, 21: .8, 22: 1.2 }, tail: 1.5 },
  { lines: [23, 24, 25, 26], draw: lg.copies, mood: 'sunny', lead: .8, wait: { 25: 1.5, 26: .8 }, tail: 1.6 },
  { card: "What it costs", sub: "None of this is free", len: 2.4 },
  { lines: [27, 28, 29], draw: lg.cost, mood: 'still', lead: .8, wait: { 28: .8, 29: .6 }, tail: 1.3 },
  { lines: [30, 31, 32, 33], draw: lg.spreadOut, mood: 'sunny', lead: .8, wait: { 31: .9, 32: .9, 33: 1.3 }, tail: 1.9 },
  { lines: [34, 35, 36], draw: lg.fine, mood: 'sunny', lead: 1, wait: { 35: 1.2, 36: 1.4 }, tail: 3 },
  close("Someone's keeping count."),
] };
// Short ads. They share one recording too, and open cold: no title card.
export const ad_rent = { cast: 'ads', gap: .45, scenes: [
  { lines: [1], draw: ad.rent, mood: 'sunny', lead: .5, tail: .9 },
  { lines: [2, 3], draw: ad.rentNot, mood: 'sunny', lead: .5, wait: { 3: 0.9 }, tail: .9 },
  { ...close("Keep your things at home."), len: 3.6 },
] };
export const ad_dinner = { cast: 'ads', gap: .45, scenes: [
  { lines: [4, 5, 6, 7], draw: ad.dying, mood: 'sunny', lead: .5, wait: { 5: 0.9, 6: 0.8, 7: 0.9 }, tail: .9 },
  { ...close("Finish your dinner."), len: 3.6 },
] };
export const ad_system = { cast: 'ads', gap: .45, scenes: [
  { lines: [8, 9, 10], draw: ad.system, mood: 'sneaky', lead: .5, wait: { 9: 0.9, 10: 0.9 }, tail: .9 },
  { lines: [11], draw: ad.written, mood: 'sunny', lead: .5, tail: .9 },
  { ...close("Write it down."), len: 3.6 },
] };
export const ad_candles = { cast: 'ads', gap: .45, scenes: [
  { lines: [12, 13, 14, 15], draw: ad.candles, mood: 'still', lead: .5, wait: { 13: 0.9, 14: 0.8, 15: 0.9 }, tail: .9 },
  { ...close("Candles not required."), len: 3.6 },
] };
export const ad_cost = { cast: 'ads', gap: .45, scenes: [
  { lines: [16, 17, 18, 19, 20], draw: ad.cost, mood: 'sunny', lead: .5, wait: { 17: 0.5, 18: 0.8, 19: 0.6, 20: 0.9 }, tail: .9 },
  { ...close("Free, and open source."), len: 3.6 },
] };
