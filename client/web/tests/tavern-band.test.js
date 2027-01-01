// Tests for the Tavern's music (client/web/music/tavern-band.js, LLM-1483), without a
// browser: the tune book, the arranger, the files, and the House on a stand-in for Web
// Audio. Run from the top of the repository:
//   node --test client/web/tests/tavern-band.test.js
"use strict";
const {test} = require("node:test");
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");

const MUSIC = path.join(__dirname, "..", "music");
const band = require(path.join(MUSIC, "tavern-band.js"));
const EVERYBODY = {fiddle: true, recorder: true, lute: true, drum: true};
const FIDDLE = {fiddle: true};
const all = (plan, here) => plan.strains.flatMap((s, j) => band.arrange(plan, j, here).notes).concat(band.arrange(plan, -1, here).notes);

test("every strain of the tune book fills its bars, with two chords to a bar", () => {
    for (const tune of band.TUNES) {
        for (const [i, s] of tune.strains.entries()) {
            const last = s.notes[s.notes.length - 1], name = `${tune.name}, strain ${i + 1}`;
            // A strain may stop short by the pickup that the next one brings.
            const pickups = tune.strains.map(x => Math.max(0, -x.notes[0].e));
            const missing = s.bars * 2 * tune.group - (last.e + last.n);
            assert.ok(missing === 0 || pickups.includes(missing), `${name}: ${missing} eighths missing`);
            assert.equal(s.harmony.length, s.bars * 2, `${name}: chords`);
            s.tune.split("|").slice(0, -1).forEach((bar, b) => {
                assert.equal(band.parse(bar, tune).size, 2 * tune.group, `${name}, bar ${b + 1}`);
            });
            for (const n of s.notes) assert.ok(n.k >= 55 && n.k <= 88, `${name}: key ${n.k} is not on a fiddle`);
        }
    }
});

test("the same seed gives the same music, another seed another", () => {
    const text = (seed, here) => JSON.stringify(all(band.perform(seed), here));
    assert.equal(text(11, FIDDLE), text(11, FIDDLE));
    const heard = new Set();
    for (let seed = 1; seed <= 100; seed++) heard.add(text(seed, FIDDLE));
    assert.equal(heard.size, 100, "a fiddle alone also plays it differently each time");
});

test("only those who are here play, and what they play is on their instrument", () => {
    const range = {};
    for (const [name, file] of Object.entries(band.FILES)) {
        const data = fs.readFileSync(path.join(MUSIC, file));
        const {zones} = band.unpack(data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength));
        for (const [sound, list] of Object.entries(zones)) range[sound] = {name, list};
    }
    for (let seed = 1; seed <= 200; seed++) {
        for (const here of [FIDDLE, EVERYBODY, {recorder: true, drum: true}]) {
            const plan = band.perform(seed);
            for (const n of all(plan, here)) {
                assert.ok(here[n.part], `${n.part} is not here`);
                assert.ok(n.t >= 0 && n.t < plan.seconds && n.len > 0);
                assert.ok(range[n.inst].list.some(z => n.k >= z.k[0] && n.k <= z.k[1] && n.v >= z.v[0] && n.v <= z.v[1]),
                    `seed ${seed}: ${n.inst} has no sound for key ${n.k} at ${n.v}`);
            }
        }
    }
});

test("a fiddle alone has a low note under the tune in every bar, a reel on both beats, and it does not rub", () => {
    const own = {};
    for (let seed = 1; seed <= 220; seed++) {
        const plan = band.perform(seed, -1, {which: seed % band.TUNES.length, key: 0, ornaments: 0}), g = plan.tune.group;
        plan.strains.forEach((s, j) => {
            const {notes, role} = band.arrange(plan, j, FIDDLE), bars = plan.tune.strains[s.part].bars - (s.last ? 1 : 0);
            for (let bar = 0; bar < bars; bar += role.low === "beat" && g === 3 ? 1 : 0.5) {
                const t = band.LEAD_IN + (s.at + bar * 2 * g + 0.4) * plan.eighth;
                const on = notes.filter(n => n.t <= t && n.t + n.len > t).map(n => n.k).sort((a, b) => a - b);
                const where = `${plan.tune.name}, strain ${s.part + 1}, bar ${bar + 1}: ${on}`;
                assert.ok(on.length >= 2 && on[0] <= 64, where);
                assert.ok(![1, 11].includes((on[1] - on[0]) % 12), where);
                if (role.low === "beat") (own[plan.tune.name] ||= []).push(on[0] === plan.tune.lowKey);
            }
        });
    }
    // On the beat it is the tune's own note, but for the few places where that would rub.
    for (const tune of band.TUNES) assert.ok(own[tune.name].filter(Boolean).length > 0.7 * own[tune.name].length, tune.name);
});

test("as written, a fiddle alone plays the tune's own notes and its low note, and nothing else", () => {
    for (let seed = 1; seed <= 220; seed++) {
        const plan = band.perform(seed, -1, {which: seed % band.TUNES.length, key: 0, ornaments: 0, changes: 0}), g = plan.tune.group;
        plan.strains.forEach((s, j) => {
            // The very last note is held by everyone, which is another rule.
            const written = plan.tune.strains[s.part].notes.slice(0, s.last ? -1 : undefined);
            const last = written[written.length - 1], place = n => (n.t - band.LEAD_IN) / plan.eighth - s.at;
            const rest = band.arrange(plan, j, FIDDLE).notes.filter(n => place(n) < last.e + last.n - 0.5);
            const where = `seed ${seed}, ${plan.tune.name}, strain ${s.part + 1}`;
            for (const x of written) {
                const i = rest.findIndex(n => n.k === x.k && Math.abs(place(n) - x.e) < 0.1);
                assert.ok(i >= 0, `${where}: the note at ${x.e} is missing`);
                rest.splice(i, 1);
            }
            assert.ok(rest.length > 0, `${where}: no low note`);
            for (const n of rest) {
                const e = Math.round(place(n)), rubs = written.some(x => x.e < e + g && x.e + x.n > e && [1, 11].includes((x.k - plan.tune.lowKey + 24) % 12));
                assert.ok(Math.abs(place(n) - e) < 0.1 && e % g === 0, `${where}: a note beside the beat, at ${place(n)}`);
                assert.ok(n.k === plan.tune.lowKey || rubs, `${where}: ${n.k} at ${e} is not the tune's low note`);
            }
        });
    }
});

test("the notes that sound together on a beat agree", () => {
    // Two parts a semitone apart, which sounds wrong. Between the beats it passes by.
    let beats = 0;
    const clashes = {};
    for (let seed = 1; seed <= 330; seed++) {
        const plan = band.perform(seed, -1, {which: seed % band.TUNES.length}), g = plan.tune.group;
        const notes = all(plan, EVERYBODY).filter(n => n.part !== "drum" && n.len > 0.06);
        for (const s of plan.strains) for (let e = 0; e < plan.tune.strains[s.part].bars * 2 * g; e += g) {
            const t = band.LEAD_IN + (s.at + e + 0.35) * plan.eighth, on = notes.filter(n => n.t <= t && n.t + n.len > t);
            beats++;
            for (const a of on) for (const b of on) if (a.part < b.part && [1, 11].includes((a.k - b.k + 120) % 12)) {
                const where = `${plan.tune.name}, strain ${s.part + 1}, beat ${e / g + 1}, ${a.part} and ${b.part}`;
                clashes[where] = (clashes[where] || 0) + 1;
            }
        }
    }
    assert.ok(beats > 10000);
    assert.deepEqual(clashes, {});
});

test("everybody is at the same place, and no tune comes twice running", () => {
    const noon = Date.UTC(2026, 11, 31, 17) / 1000;
    const early = band.evening(noon + 5000.25);
    band.evening(noon - 40000);   // another day in between must not matter
    assert.deepEqual(band.evening(noon + 5000.25), early);
    let on = band.evening(noon + 1), count = 0;
    for (let next = band.after(on); next; next = band.after(on)) {
        assert.ok(next.start >= on.start + on.plan.seconds, "two at once");
        assert.notEqual(next.plan.which, on.plan.which);
        on = next;
        count++;
    }
    assert.ok(count > 400);
});

test("each instrument's file is there, under the hash of what is in it", () => {
    const listed = Object.values(band.FILES);
    assert.deepEqual(fs.readdirSync(MUSIC).filter(f => f.endsWith(".bin")).sort(), [...listed].sort());
    for (const file of listed) {
        const hash = crypto.createHash("sha256").update(fs.readFileSync(path.join(MUSIC, file))).digest("hex");
        assert.equal(file.split(".")[1], hash.slice(0, 16), file);
    }
    assert.throws(() => band.unpack(new TextEncoder().encode("<!DOCTYPE html>").buffer), /not an instrument/);
});

// ---- the House, on a stand-in for the browser

function browser() {
    const log = {fetched: [], contexts: [], sources: [], starts: [], played: 0}, listeners = {}, timers = [];
    const param = () => ({value: 0, setValueAtTime() {}, linearRampToValueAtTime() {}, setTargetAtTime(v) { this.value = v; }});
    const node = extra => ({connect: to => to, disconnect() {}, ...extra});
    class Context {
        constructor() { Object.assign(this, {state: "suspended", currentTime: 0, sampleRate: 8000, destination: node()}); log.contexts.push(this); }
        createGain() { return node({gain: param()}); }
        createBiquadFilter() { return node({frequency: param(), Q: param()}); }
        createConvolver() { return node(); }
        createOscillator() { return node({frequency: param(), start() {}}); }
        createBuffer(channels, size) { const d = new Float32Array(size); return {getChannelData: () => d}; }
        createBufferSource() {
            const ctx = this, source = node({playbackRate: param(), start(t) { log.starts.push(t - ctx.currentTime); }, stop() { source.stops = (source.stops || 0) + 1; }});
            log.played++;
            log.sources.push(source);
            return source;
        }
        async decodeAudioData() { return {}; }
        async resume() { if (log.tapped) this.state = "running"; }
        async suspend() { this.state = "suspended"; }
        async close() { this.state = "closed"; }
    }
    const on = (name, f) => { (listeners[name] ||= []).push(f); };
    const saved = {};
    const globals = {
        window: {AudioContext: Context, addEventListener: on}, document: {hidden: false, addEventListener: on},
        fetch: async file => {
            log.fetched.push(file);
            if (log.offline) throw new Error("offline");
            if (log.hold) await log.hold;
            const d = fs.readFileSync(path.join(MUSIC, path.basename(file)));
            return {ok: true, arrayBuffer: async () => d.buffer.slice(d.byteOffset, d.byteOffset + d.byteLength)};
        },
        setInterval: f => { timers.push({f, every: true}); return timers.length; }, clearInterval: i => { timers[i - 1] = null; },
        setTimeout: f => { timers.push({f}); return timers.length; }, clearTimeout: i => { if (i) timers[i - 1] = null; },
    };
    for (const [k, v] of Object.entries(globals)) { saved[k] = Object.getOwnPropertyDescriptor(globalThis, k); Object.defineProperty(globalThis, k, {value: v, configurable: true, writable: true}); }
    return {
        log,
        async tap() { log.tapped = true; for (const f of listeners.pointerdown) f(); await this.settle(); },
        async hide(hidden) { globals.document.hidden = hidden; for (const f of listeners.visibilitychange) f(); await this.settle(); },
        tick() { for (const t of timers) if (t && t.every) t.f(); },
        later() { for (const [i, t] of timers.entries()) if (t && !t.every) { timers[i] = null; t.f(); } },
        async settle() { for (let i = 0; i < 20; i++) await new Promise(r => setImmediate(r)); },
        end() { for (const k in globals) { if (saved[k]) Object.defineProperty(globalThis, k, saved[k]); else delete globalThis[k]; } },
    };
}

/** A moment when a performance is under way, not a pause between two. */
function busyNow(t) {
    const now = Date.UTC(2026, 11, 31, 23) / 1000, on = band.evening(now);
    t.mock.method(Date, "now", () => (on.start + 10) * 1000);
}
const NEAR = {players: ["fiddle"], clear: 0, muffled: 0, fade: 0.6, volume: 0.3};

test("the house fetches the fiddle when the player is near, plays when it is heard, and drops it all later", async t => {
    busyNow(t);
    const b = browser();
    t.after(() => b.end());
    const house = new band.House();
    assert.equal(b.log.contexts.length, 0, "nothing before somebody plays near by");

    house.follow(NEAR);
    await b.settle();
    assert.deepEqual(b.log.fetched, [band.FILES.fiddle], "the fiddle, and nobody else's instrument");
    b.tick();
    assert.equal(b.log.played, 0, "out of hearing");

    house.follow({...NEAR, muffled: 0.5});
    b.tick();
    assert.equal(b.log.played, 0, "the browser waits for a tap");
    await b.tap();
    b.tick();
    assert.ok(b.log.played > 0, "music");

    const before = b.log.sources.length;
    await b.hide(true);   // and no tick while it is hidden
    assert.equal(house.band.on, null, "silent while the page is out of sight");
    assert.ok(b.log.sources.every(s => s.stops === 2), "what was handed over is taken back");
    await b.hide(false);
    b.tick();
    assert.ok(house.band.on && b.log.sources.length > before, "and on again after");

    house.follow({...NEAR, players: []});
    b.tick();
    assert.ok(house.band.on, "it fades out, it does not break off");
    house.follow({...NEAR, muffled: 0.5});
    await b.settle();
    assert.equal(b.log.fetched.length, 1, "back within minutes: not fetched again");

    house.follow({...NEAR, players: []});
    b.later();
    assert.equal(b.log.contexts[0].state, "closed");
    assert.equal(house.player, null, "the sounds are let go");
    house.follow({...NEAR, muffled: 0.5});
    await b.settle();
    b.tick();
    assert.equal(b.log.contexts.length, 2);
    assert.ok(house.band.on, "and it can all start again");
});

test("somebody who comes in the middle hears the tune at its place, and a long stall leaves notes out", async t => {
    busyNow(t);
    const b = browser();
    t.after(() => b.end());
    b.log.tapped = true;
    const house = new band.House();
    house.follow({...NEAR, clear: 1});
    await b.settle();
    b.tick();
    const plan = house.band.on.plan;
    assert.ok(Math.abs(house.band.now().at - 10) < 0.01, "ten seconds in, by the clock");
    const due = all(plan, FIDDLE).filter(n => n.t >= 9.97 && n.t < 13).length;
    assert.equal(house.player.sounding.size >= due, true);
    assert.ok(b.log.starts.every(s => s >= 0 && s < 3.1));

    // The page stands still for eight seconds: more than was handed over.
    b.log.starts.length = 0;
    b.log.contexts[0].currentTime += 8;
    b.tick();
    assert.ok(house.player.missed > 0);
    const atOnce = b.log.starts.filter(s => s < 0.02).length;
    assert.ok(atOnce <= 4, `${atOnce} notes at once`);

    // And until long after the end of the tune: nothing of it is played any more.
    b.log.starts.length = 0;
    b.log.contexts[0].currentTime += 1000;
    house.band.tick();
    assert.equal(house.band.on, null);
    assert.equal(b.log.starts.length, 0);

    // The page is hidden while the last notes of that tune still ring.
    assert.ok(house.player.sounding.size > 0);
    const stops = [...house.player.sounding].map(s => s.stops);
    await b.hide(true);
    assert.ok([...house.player.sounding].every((s, i) => s.stops === stops[i] + 1));
});

test("a load that ends after the drop does nothing", async t => {
    busyNow(t);
    const b = browser();
    t.after(() => b.end());
    const warn = t.mock.method(console, "warn", () => {});
    const house = new band.House();
    let go;
    b.log.hold = new Promise(r => { go = r; });
    house.follow({...NEAR, players: ["fiddle", "drum"]});
    const old = house.player;
    house.follow({...NEAR, players: []});
    b.later();
    go();
    await b.settle();
    assert.deepEqual(old.instruments, {});
    assert.equal(b.log.fetched.length, 1, "the drum is not fetched for a player that is gone");
    assert.equal(house.player, null);
    assert.equal(warn.mock.callCount(), 0);
});

test("an instrument that did not come is tried again, on the next approach or after a while", async t => {
    busyNow(t);
    const b = browser();
    t.after(() => b.end());
    t.mock.method(console, "warn", () => {});
    const house = new band.House();
    b.log.offline = b.log.tapped = true;
    house.follow({...NEAR, clear: 1});
    await b.settle();
    b.tick();
    assert.equal(house.band.on, null);
    b.log.offline = false;
    house.follow({...NEAR, players: []});
    house.follow({...NEAR, clear: 1});
    await b.settle();
    b.tick();
    assert.equal(b.log.fetched.length, 2);
    assert.ok(house.band.on);

    // Somebody who stays where he is.
    house.follow({...NEAR, players: []});
    b.later();
    b.log.offline = true;
    house.follow({...NEAR, clear: 1});
    await b.settle();
    b.log.offline = false;
    b.later();
    await b.settle();
    assert.ok(house.player.instruments.fiddle);
});
