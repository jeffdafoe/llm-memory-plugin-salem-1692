// The Tavern's music (LLM-1483), played live in the browser from written tunes. The
// game fetches this file when the music plays and the player's character comes near the
// Tavern (client/scripts/tavern_music.gd), so it is not in the game's own download.
//
//   TUNES     the tune book: melody and chords as text, about 400 bytes a tune
//   evening() which performance is on at a moment, the same for everyone
//   arrange() turns one strain of a tune into notes for whoever is playing
//   Player    plays notes on the packed instruments through Web Audio
//   Band      keeps the player fed, a little ahead of the clock
//   House     what the game talks to (window.salemMusic): who plays, how loud it is
//             where the player stands, and loading and dropping it all
//
// All random choices come from a seed, and the seed comes from the clock, so everybody
// hears the same music at the same moment.
//
// Why not Godot's own audio: it can start a sound only on a frame, and a slow frame would
// break the rhythm. Web Audio is told the exact time of each note in advance.
(function () {
    "use strict";

    // One file for each instrument, fetched when somebody plays it. Written by
    // tools/tavern-music/pack.py.
    const FILES = {
        fiddle: "fiddle.f8e6698767ac3d89.bin",
        recorder: "recorder.02e5ab13963b25d1.bin",
        lute: "lute.3f0889651687a16e.bin",
        drum: "drum.f5ca36086fd0dbf1.bin",
    };
    // Where this file came from; the instruments lie beside it.
    const HERE = typeof document === "undefined" ? "" : new URL(".", document.currentScript.src).href;

    // ------------------------------------------------------------ the tune book
    // Melody in ABC, a common way to write tunes as text: capitals are the octave from
    // middle C, small letters the one above, a comma the one below; a number is a length
    // in eighths, / half of one; a>b makes a longer by half and b shorter; ^ sharpens, _
    // flattens, = neither. low: what a fiddle alone plays under the tune.
    // sharps, flats: the key signature. pick: the notes before the first bar. chords: two
    // to a bar, one for each beat group; group: the eighths in it. eighth: seconds. Each
    // strain is played twice in a round; rounds: how many there may be.
    // All from John Playford's "The Dancing Master" (1651-1728). The eight after the
    // first three follow the transcriptions of the edition of 1651 at ceolas.org and in
    // John Chambers' collection (trillian.mit.edu/~jc/music/book/Playford).
    const TUNES = [
        {name: "The Black Nag", low: "E", sharps: "", group: 3, eighth: 0.1852, rounds: [2, 3], strains: [
            {pick: "E", tune: "AGA BAB|cBc Bcd|edc BcB|A3 A2", chords: "Am G|Am G|Am E|Am Am"},
            {pick: "A", tune: "BGE BGE|BGE Bcd|ecA ecA|efe edc|BGE BGE|BGE Bcd|edc BcB|A3 A2",
             chords: "Em Em|Em G|Am Am|C Am|Em Em|Em G|Am E|Am Am"}]},
        {name: "Jamaica", low: "D", sharps: "F", group: 4, eighth: 0.1705, rounds: [2, 3], strains: [
            {pick: "", tune: "G2 B2 B2 cd|e2 d2 e4|d2 B2 B2 AG|A4 G4", chords: "G G|C C|G G|D G"},
            {pick: "", tune: "g2 g2 f2 ed|e2 e2 d2 B2|g2 g2 fg a2|e4 d4|g2 g2 f2 ed|e2 e2 d2 B2|cd e2 d2 cB|A4 G4",
             chords: "G D|C G|G D|C D|G D|C G|C G|D G"}]},
        {name: "Childgrove", low: "B,", sharps: "F", group: 4, eighth: 0.1786, rounds: [2], strains: [
            {pick: "B2", tune: "B2e2 e2f2|g4 f2e2|a3g f2e2|f3g fedc|B2e2 e2f2|g4 f2b2|a3g fgf2|e6",
             chords: "Em Em|Em Em|D D|Bm Bm|Em Em|Em Bm|Am B|Em Em"},
            {pick: "ga", tune: "b2g2 g2b2|a2f2 f2a2|g2e2 efge|f2^d2 B2ga|b2g2 g2b2|a3g fgaf|g2fe fgf2|e6",
             chords: "G G|D D|Em Em|B B|G G|D D|Em B|Em Em"}]},
        {name: "Stingo", low: "D", flats: "B", group: 3, eighth: 0.182, rounds: [2, 3], strains: [
            {pick: "", tune: "G2G d2B|cA2 F2F|G2G d2B|G3 B3", chords: "Gm Gm|F F|Gm Gm|Gm Bb"},
            {pick: "", tune: "B2B B2A/B/|c2c c2c|d2d g2g|d3 f3|B2B B2A/B/|c2c c>d_e|d>cB cA2|G3 B3",
             chords: "Bb Bb|F F|Gm Gm|Bb Bb|Bb Bb|F Cm|Gm F|Gm Gm"}]},
        {name: "Drive the Cold Winter Away", low: "A,", flats: "B", group: 3, eighth: 0.198, rounds: [2, 3], strains: [
            {pick: "D", tune: "F>ED A2d|c>BA f2F|G2A B>cB|A5", chords: "Dm Dm|F F|Gm Gm|A A"},
            {pick: "d", tune: "c>BA c2c|B>AG B2B|A>GF E2D|f5d|c>BA c2c|B>AG B2B|A>GF E>DE|D5",
             chords: "F F|Gm Gm|Dm A|F F|F F|Gm Gm|Dm A|Dm Dm"}]},
        {name: "Daphne", low: "A,", flats: "B", group: 3, eighth: 0.2, rounds: [2], strains: [
            {pick: "", tune: "F2G A2d|c>de d2A/B/|cAF GEC|DFE D3", chords: "F Dm|C Dm|F C|Dm Dm"},
            {pick: "", tune: "f2f e2e|d>ed cA2|c>BA G2F|FE2 F3|ccd cAF|cd/e/f gec|A>GF E2D|ddc dAA|c>BA GDF|E>FE D3",
             chords: "F C|Dm F|F C|C F|F F|F C|Dm A|Dm Dm|F Gm|A Dm"}]},
        {name: "Parson's Farewell", low: "A,", flats: "B", group: 4, eighth: 0.16, rounds: [2, 3], strains: [
            {pick: "", tune: "f2d2 d2ef|g2c2 c3c|def2 e2d2|^c2A2 A4", chords: "Dm Dm|C C|Dm C|A A"},
            {pick: "a2", tune: "f4 f2a2|f4 f2a2|fga2 fga2|g2e2 e4|efg2 efg2|f2d2 defg|a2gf ede2|d6",
             chords: "F F|F F|F F|C C|C C|Dm Dm|F A|Dm Dm"}]},
        {name: "Nonesuch", low: "A,", sharps: "", group: 4, eighth: 0.155, rounds: [3, 4], strains: [
            {pick: "a2", tune: "a2f2 g2a2|f2ef d2a2|a2f2 g2a2|f4 f2", chords: "Dm C|Dm Dm|F C|F F"},
            {pick: "e2", tune: "e2c2 d2e2|f2ef d2e2|e2c2 d2e2|f4 d2", chords: "C G|Dm Dm|C G|Dm Dm"}]},
        {name: "Goddesses", low: "D", flats: "B", group: 4, eighth: 0.165, rounds: [3, 4], strains: [
            {pick: "", tune: "G2G2 B2AG|A2A2 c2BA|G2G2 B2AG|d2d2 d4", chords: "Gm Gm|F F|Gm Gm|D D"},
            {pick: "", tune: "f2d2 B3d|c2A2 F3A|B2G2 F3A|G2G2 G4", chords: "Bb Bb|F F|Gm F|Gm Gm"}]},
        {name: "Heart's Ease", low: "D", flats: "B", group: 3, eighth: 0.202, rounds: [2, 3], strains: [
            {pick: "G", tune: "G>AB A2G|^F2G A2D|G2A B2c|d5", chords: "Gm D|D D|Gm Gm|D D"},
            {pick: "d", tune: "ABc c>dc|f2c c2A|B2A B2c|d5d|c2B A>Bc|B2A dAB|A2G ^F>EF|G5",
             chords: "F F|F F|Bb Bb|Bb Bb|F F|Gm D|D D|Gm Gm"}]},
        {name: "Grimstock", low: "D", sharps: "F", group: 3, eighth: 0.186, rounds: [2, 3], strains: [
            {pick: "", tune: "g2f g2d|e>fg f2d|B>cd e2d|cdB A2G|g2f g2d|e>fg f2d|B>cd e2d|c>BA G3",
             chords: "G G|C D|G C|Am D|G G|C D|G C|Am G"},
            {pick: "", tune: "GGA BGA|BGA BGA|GGA BGA|BGA G3", chords: "G G|Em Em|G G|G G"}]},
    ];

    const STEP = {C: 0, D: 2, E: 4, F: 5, G: 7, A: 9, B: 11};

    /** A line of ABC as notes: {e: where it starts, n: its length, both in eighths, k: the
     *  key, 60 is middle C}. */
    function parse(text, {sharps = "", flats = ""}) {
        const notes = [];
        let at = 0, longer = false;
        for (const [, mark, letter, below, count, half, dotted] of text.matchAll(/([\^_=]?)([A-Ga-gz])(,?)(\d*)(\/?)(>?)/g)) {
            const up = letter.toUpperCase();
            let n = Number(count || 1) * (half ? 0.5 : 1);
            if (longer) n *= 0.5;
            longer = dotted !== "";
            if (longer) n *= 1.5;
            if (letter !== "z") {
                let k = 60 + STEP[up] + (letter === up ? 0 : 12) - (below ? 12 : 0);
                if (mark === "^" || (!mark && sharps.includes(up))) k++;
                if (mark === "_" || (!mark && flats.includes(up))) k--;
                notes.push({e: at, n, k});
            }
            at += n;
        }
        return {notes, size: at};
    }

    for (const t of TUNES) {
        t.scale = Object.entries(STEP).map(([l, s]) => (s + (t.sharps || "").includes(l) - (t.flats || "").includes(l) + 12) % 12);
        t.top = 0;
        t.lowKey = parse(t.low, t).notes[0].k;
        for (const s of t.strains) {
            const pick = parse(s.pick, t), body = parse(s.tune, t);
            s.bars = s.tune.split("|").length;
            s.notes = [...pick.notes.map(x => ({...x, e: x.e - pick.size})), ...body.notes];
            t.top = Math.max(t.top, ...s.notes.map(x => x.k));
            s.harmony = s.chords.split(/[| ]+/).map(name => {
                const root = (STEP[name[0]] - (name[1] === "b") + 12) % 12;
                return {root, tones: [root, (root + (name.endsWith("m") ? 3 : 4)) % 12, (root + 7) % 12]};
            });
        }
    }

    // ------------------------------------------------------------ chance

    /** A random source from a seed and a purpose, so one choice never shifts another. */
    function chance(seed, purpose) {
        let h = 2166136261 ^ seed;
        for (const c of String(purpose)) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
        const next = () => {
            h = (h + 0x6D2B79F5) | 0;
            let x = Math.imul(h ^ (h >>> 15), 1 | h);
            x = (x + Math.imul(x ^ (x >>> 7), 61 | x)) ^ x;
            return ((x ^ (x >>> 14)) >>> 0) / 4294967296;
        };
        next(); next();
        return {
            next,
            is: p => next() < p,
            in: (a, b) => a + (b - a) * next(),
            pick: list => list[Math.floor(next() * list.length)],
            near: spread => (next() + next() + next() - 1.5) * spread,   // close to a bell curve
        };
    }

    // ------------------------------------------------------------ the evening

    const LEAD_IN = 0.15, RING = 2.6, INTRO_BARS = 2;

    /** One performance: the tune, its speed and key, and how it is built up. It does
      *  not depend on who is in the room, so its length never changes under way.
      *  wish sets some of it by hand: {which, speed, key, passes, ornaments, changes, low (dB)}. */
    function perform(seed, notTune = -1, wish = {}) {
        const r = chance(seed, "plan");
        let which = Math.floor(r.next() * (notTune < 0 ? TUNES.length : TUNES.length - 1));
        if (notTune >= 0 && which >= notTune) which++;
        which = wish.which ?? which;
        const tune = TUNES[which], bar = tune.group * 2;
        // Every choice is drawn also when it is wished for, so that the rest stays the same.
        const drawn = {passes: r.pick(tune.rounds), speed: r.in(0.95, 1.06), key: r.pick([-2, 0, 0, 2])};
        const {passes, speed, key, ornaments, changes, low} = {...drawn, ornaments: 1, changes: 1, low: 0, ...wish};
        const plan = {seed, which, tune, passes, speed, key, ornaments, changes, low, eighth: tune.eighth / speed, strains: []};
        let at = INTRO_BARS * bar, last = "", same = 0;
        for (let pass = 0; pass < passes; pass++) {
            for (let i = 0; i < 4; i++) {
                const j = pass * 4 + i, part = i >> 1, all = passes * 4;
                if (i % 2 === 0) {
                    // Who leads this pair of strains; the fiddle brings it home.
                    let lead = r.is(0.5) ? "fiddle" : "recorder";
                    if (pass > 0 && i === 0 && r.is(0.25)) lead = "lute";
                    if (lead === last && ++same > 1) { lead = last === "fiddle" ? "recorder" : "fiddle"; same = 0; }
                    if (j >= all - 2) lead = "fiddle";
                    if (lead !== last) same = 0;
                    last = lead;
                }
                // It builds, and drops back when the tune comes round again.
                let energy = 0.25 + 0.75 * j / (all - 1);
                if (pass > 0 && i === 0) energy = r.in(0.1, 0.35);
                if (pass > 0 && i === 1) energy = r.in(0.4, 0.6);
                plan.strains.push({part, at, pass, second: i % 2 === 1, lead: last, energy, last: j === all - 1});
                at += tune.strains[part].bars * bar;
            }
        }
        plan.end = at;
        plan.seconds = LEAD_IN + at * plan.eighth + RING;
        return plan;
    }

    const DAY = 86400, NOON = 61200;   // a new programme starts at noon in Salem, when nobody plays
    let programme = null;

    /** The performance on at a moment (seconds since 1970): {plan, start}. */
    function evening(now) {
        const day = Math.floor((now - NOON) / DAY);
        if (!programme || programme.day !== day) {
            const r = chance(day, "evening"), list = [];
            let t = day * DAY + NOON, before = -1;
            while (t < (day + 1) * DAY + NOON) {
                const plan = perform(Math.floor(r.next() * 2147483647), before);
                list.push({plan, start: t});
                before = plan.which;
                t += plan.seconds + r.in(1.5, 7);
            }
            programme = {day, list};
        }
        let on = programme.list[0];
        for (const p of programme.list) { if (p.start > now) break; on = p; }
        return on;
    }
    function after(on) {
        const i = programme ? programme.list.indexOf(on) : -1;
        return i >= 0 && i + 1 < programme.list.length ? programme.list[i + 1] : null;
    }

    // ------------------------------------------------------------ the arranger

    /** Who does what in one strain, for the people here. */
    function roles(plan, j, here) {
        const s = plan.strains[j], r = chance(plan.seed, "roles" + j), e = s.energy;
        const lead = [s.lead, "fiddle", "recorder", "lute"].find(p => here[p]) || null;
        const other = {fiddle: "recorder", recorder: "fiddle"}[lead] || (r.is(0.5) ? "recorder" : "fiddle");
        const quiet = r.next(), way = r.next(), beat = r.next();
        let under = "none";
        if (lead && here[other] && other !== lead) under = e < 0.3 ? "none" : e < 0.7 ? (quiet < 0.65 ? "slow" : "none") : (quiet < 0.8 ? "thirds" : "slow");
        if (s.last && under !== "none") under = "thirds";
        let lute = "none";
        if (here.lute && lead !== "lute") lute = e < 0.3 && s.pass === 0 ? "none" : e < 0.62 ? (way < 0.65 ? "broken" : "strum") : (way < 0.8 ? "strum" : "broken");
        let drum = "none";
        if (here.drum) drum = e < 0.36 && s.pass > 0 ? "none" : e < 0.5 ? "light" : e > 0.85 ? "busy" : "steady";
        // A fiddle on its own always has a low string under the tune: most often one note on
        // the beat, now and then a long one that goes with the chords (not when the tune is
        // to be played as written).
        const low = lead !== "fiddle" || under !== "none" || lute !== "none" ? "none" : beat < 1 - 0.3 * Math.min(1, plan.changes) ? "beat" : "chords";
        return {lead, other, under, lute, drum, low, orn: plan.ornaments * (0.05 + 0.25 * e + (s.second ? 0.08 : 0))};
    }

    /** Where each one plays the tune. The recorder sounds an octave up, unless the tune
      *  is too high for it there. */
    const octave = (part, plan) => part === "lute" ? -12 : part === "recorder" && plan.tune.top + 14 + plan.key <= 92 ? 12 : 0;
    // The keys each can play. A note outside goes to the octave where it can be played.
    const RANGE = {fiddle: [55, 88], recorder: [62, 94], lute: [38, 78]};
    const fit = (part, k) => {
        const [low, high] = RANGE[part];
        while (k < low) k += 12;
        while (k > high) k -= 12;
        return k;
    };
    const has = (list, k) => list.includes(((k % 12) + 12) % 12);

    /** Strain j as notes: {part, inst, t (s from the start), len, k, v, db}. j = -1
      *  is the two bars before the tune. */
    function arrange(plan, j, here) {
        const {tune, eighth} = plan, g = tune.group, out = [];
        const loose = chance(plan.seed, "loose" + j);
        // Strictly in time, as the rendered tunes were: the beat comes from the accents.
        const lean = g === 3 ? [0, 1, 2, 3] : [0, 1, 2, 3, 4];
        const when = e => {
            const beat = Math.floor(e / g) * g, x = e - beat, i = Math.floor(x);
            return LEAD_IN + (beat + lean[i] + (x - i) * ((lean[i + 1] ?? g) - lean[i])) * eighth;
        };
        const put = (part, e, n, k, v, o = {}) => {
            const t = when(e) + (o.late || 0) + loose.near(o.loose ?? 0.006);
            out.push({part, inst: o.inst || part, t: Math.max(0, t), len: Math.max(0.05, (when(e + n) - when(e)) * (o.hold ?? 0.92)),
                k: o.fixed ? k : fit(part, k + plan.key), v: Math.max(20, Math.min(120, Math.round(v + loose.near(4)))), db: o.db || 0});
        };
        const hit = (e, low, v) => {
            put("drum", e, 1.6, low ? 46 : 53, v, {inst: "tom", fixed: true, hold: 1, loose: 0.007});
            put("drum", e, 0.6, low ? 64 : 62, v * (low ? 0.55 : 0.7), {inst: "hand", fixed: true, hold: 1, loose: 0.002});
        };
        const strings = c => {
            let bass = 40; while (bass % 12 !== c.root) bass++;
            const top = [];
            for (let k = 52; top.length < 4; k++) if (has(c.tones, k)) top.push(k);
            return {bass, top};
        };
        const strum = (e, n, c, v, all) => {
            const {bass, top} = strings(c);
            (all ? [bass, ...top] : top.slice(1)).forEach((k, i) => put("lute", e, n, k, v, {hold: 1, late: i * (all ? 0.022 : 0.011), loose: 0.003}));
        };
        const drumBars = (at, bars, v, kind, fill) => {
            for (let b = 0; b < bars; b++) {
                const e = at + b * 2 * g;
                if (fill && b === bars - 1) {
                    for (let i = 0; i < 2 * g; i++) hit(e + i, i === 0, v + (i === 0 ? 8 : -18 + 26 * i / (2 * g)));
                    continue;
                }
                hit(e, true, v + 8);
                hit(e + g, b % 2 === 1, v - 2);
                if (kind !== "light") hit(e + 2, false, v - 16);
                hit(e + 2 * g - 1, false, v - 12);
                if (g === 4 && kind !== "light") hit(e + 6, false, v - 14);
                if (kind === "busy") { hit(e + 1, false, v - 28); hit(e + g + 1, false, v - 26); }
            }
        };

        if (j < 0) {
            // Whoever keeps time counts the tune in.
            const c = tune.strains[0].harmony[0];
            if (here.drum) drumBars(0, INTRO_BARS, 78, "steady");
            else if (here.lute) for (let i = 0; i < INTRO_BARS * 2; i++) {
                put("lute", i * g, 2, strings(c).bass, 82, {hold: 1});
                strum(i * g + 2, g - 2, c, 68);
            } else if (here.fiddle) for (let i = 0; i < INTRO_BARS * 2; i++) {
                put("fiddle", i * g, 2, c.root + 60 > 67 ? c.root + 48 : c.root + 60, 74, {hold: 0.8});
                put("fiddle", i * g + 2, g - 2, c.root + 60 > 67 ? c.root + 48 : c.root + 60, 60, {hold: 0.7});
            }
            return {notes: out, role: null};
        }

        const s = plan.strains[j], strain = tune.strains[s.part], role = roles(plan, j, here);
        const r = chance(plan.seed, "tune" + j), size = strain.bars * 2 * g;
        const chord = e => strain.harmony[Math.max(0, Math.min(strain.harmony.length - 1, Math.floor(e / g)))];
        const loud = 80 + 10 * s.energy;
        let notes = strain.notes;
        // At the very end the last note is held by everyone.
        const close = s.last ? notes[notes.length - 1] : null;
        if (close) notes = notes.slice(0, -1);
        const stop = close ? close.e : size;

        // The step above and below, in the tune's own key.
        const up = k => { do k++; while (!has(tune.scale, k)); return k; };
        const down = k => { do k--; while (!has(tune.scale, k)); return k; };

        // A strain heard before is not played the same again.
        if (s.second || s.pass > 0) {
            const p = plan.changes * (0.06 + 0.22 * s.energy), played = [];
            notes.forEach((x, i) => {
                const next = notes[i + 1];
                if (x.e < 0 || !r.is(p)) played.push(x);
                else if (x.n === 2) {
                    const mid = next && Math.abs(next.k - x.k) > 2 ? (next.k > x.k ? up(x.k) : down(x.k)) : r.is(0.6) ? up(x.k) : down(x.k);
                    played.push({...x, n: 1}, {e: x.e + 1, n: 1, k: mid});
                } else if (x.n === 1 && x.e % g === 1) {
                    const near = [x.k - 5, x.k - 4, x.k - 3, x.k - 2, x.k + 2, x.k + 3, x.k + 4].filter(k => has(chord(x.e).tones, k));
                    played.push(near.length ? {...x, k: r.pick(near)} : x);
                } else played.push(x);
            });
            notes = played;
        }

        if (role.lead) {
            const part = role.lead, oct = octave(part, plan), plucked = part === "lute", db = plucked ? 7 : 0;
            let last = -1;
            for (const x of notes) {
                const beat = ((x.e % (2 * g)) + 2 * g) % (2 * g), k = x.k + oct;
                // Strong on the beat, in a reel on each half of it too, and light between: 18
                // steps of the 127, about 3.5 dB. It is what makes the feet move.
                const v = loud + (beat % (g === 3 ? 3 : 2) === 0 ? 12 : -6);
                if (x.n >= 3 && !plucked && r.is(role.orn * 2)) {
                    // A held note becomes a roll: the note, above, the note, below, the note. It
                    // is over within the first beat, so that no neighbour falls on the next.
                    const m = Math.min(x.n, g) / 3;
                    [[0, x.k, 1], [1, up(x.k), 0.28], [1.28, x.k, 0.72], [2, down(x.k), 0.28], [2.28, x.k, x.n / m - 2.28]]
                        .forEach(([d, key, n]) => put(part, x.e + s.at + d * m, n * m, key + oct, v - (key === x.k ? 0 : 6), {hold: 0.97, loose: 0.003}));
                } else {
                    put(part, x.e + s.at, x.n, k, v, {hold: plucked ? 1 : 0.96, db});
                    if (beat % g === 0 && r.is(last === x.k ? Math.min(0.7, 0.7 * plan.ornaments) : role.orn))
                        out.push({part, inst: part, t: Math.max(0, when(x.e + s.at) - 0.045), len: 0.04, k: fit(part, up(x.k) + oct + plan.key), v: Math.round(v - 14), db});
                }
                if (plucked && beat % g === 0 && x.e >= 0) put(part, x.e + s.at, 2, strings(chord(x.e)).bass, loud - 4, {hold: 1});
                last = x.k;
            }
            // A jig has its low note once in a bar, for a whole beat; a reel on each beat, short.
            const step = role.low === "chords" ? g : g === 3 ? 6 : 4, n = role.low === "beat" && g === 4 ? 2 : g;
            for (let e = 0; e < stop && role.low !== "none"; e += step) {
                const tones = chord(e).tones, sung = notes.filter(x => x.e < e + n && x.e + x.n > e && (x.e <= e || x.n >= 2));
                const rubs = k => sung.some(x => [1, 11].includes((x.k - k + 24) % 12));
                // The tune's own low note, unless it rubs against the tune there. A short note
                // that only passes by may rub.
                const k = [...(role.low === "beat" ? [tune.lowKey] : []), ...[57, 59, 62, 64, 58, 60].filter(q => has(tones, q))].find(q => !rubs(q));
                if (k) put(part, s.at + e, n, k, role.low === "beat" ? loud - 32 : loud - 26, {hold: 0.95, db: plan.low});
            }
        }

        if (role.under === "thirds") {
            // Close below the tune: a third under it, or a note of the chord on the beat.
            const part = role.other, oct = octave(part, plan);
            for (const x of notes) {
                if (x.e < 0) continue;
                const c = chord(x.e);
                let k = x.k - 3;
                if (x.e % g === 0 || x.n >= g) while (!has(c.tones, k)) k--;
                else {
                    while (!has(tune.scale, k)) k--;
                    // Not against a chord note that lies outside the key, as G sharp in A minor.
                    if (!has(c.tones, k)) for (const d of [1, -1]) if (has(c.tones, k + d) && !has(tune.scale, k + d)) { k += d; break; }
                }
                while (k + oct + plan.key < (part === "fiddle" ? 55 : 65)) k += 12;
                put(part, x.e + s.at, x.n, k + oct, loud - 8 + (x.e % g === 0 ? 4 : -4), {hold: 0.9});
            }
        } else if (role.under === "slow") {
            // Long notes, each as near the one before as the chords allow.
            const part = role.other, oct = part === "recorder" ? 12 : 0;
            let k = r.pick([60, 62, 64]);
            for (let e = 0; e < stop;) {
                const c = chord(e), sung = notes.find(x => x.e <= e && x.e + x.n > e);
                let best = k, cost = 99;
                for (let q = 57; q <= 69; q++) if (has(c.tones, q)) {
                    const d = Math.abs(q - k) + (sung && (sung.k - q) % 12 === 0 ? 3 : 0) + (q === k ? 1.5 : 0);
                    if (d < cost) { cost = d; best = q; }
                }
                k = best;
                let n = g;
                while (e + n < stop && n < 2 * g && chord(e + n) === c) n += g;
                put(part, s.at + e, Math.min(n, stop - e), k + oct, loud - 14, {hold: 0.96});
                e += n;
            }
        }

        for (let e = 0; e < stop && role.lute !== "none"; e += g) {
            const c = chord(e), {bass, top} = strings(c), v = 70 + 10 * s.energy;
            if (role.lute === "strum") {
                put("lute", s.at + e, 2, bass, v + 6, {hold: 1});
                if (e + 2 < stop) strum(s.at + e + 2, g - 2, c, v - 8);
            } else {
                const line = (e / g) % 2 === 0 ? [bass, top[1], top[2], top[1]] : [top[0], top[2], top[3], top[2]];
                for (let i = 0; i < g && e + i < stop; i++) put("lute", s.at + e + i, g - i, line[i], v + (i ? -3 : 5), {hold: 1});
            }
        }

        if (role.drum !== "none") {
            const bars = close ? Math.floor(stop / (2 * g)) : strain.bars;
            drumBars(s.at, bars, 62 + 20 * s.energy, role.drum, !close && s.second && s.energy > 0.45);
            if (close && stop % (2 * g)) { hit(s.at + bars * 2 * g, true, 84); hit(s.at + stop - 1, false, 74); }
        }

        if (close) {
            const at = s.at + close.e, n = 1.5 / eighth, c = chord(close.e);
            if (here.lute) strum(at, n, c, 84, true);
            if (role.lead === "fiddle") {
                put("fiddle", at, n, close.k, 80, {hold: 1});
                put("fiddle", at, n, [64, 62, 59, 57].find(k => has(c.tones, k) && k < close.k) || close.k, 58, {hold: 1});
            } else if (role.lead === "recorder") put("recorder", at, n, close.k + octave("recorder", plan), 80, {hold: 1});
            if (role.lead !== "recorder" && here.recorder) put("recorder", at, n, close.k + octave("recorder", plan), 74, {hold: 1});
            if (role.lead !== "fiddle" && here.fiddle) put("fiddle", at, n, close.k, 74, {hold: 1});
            if (here.drum) hit(at, true, 92);
        }
        return {notes: out, role};
    }

    // ------------------------------------------------------------ the player

    const BOWED = {fiddle: true, recorder: true};
    // Loudness of each instrument in dB, so that they sound equally loud (measured on the
    // rendered sound), and how far its echo is below it.
    const PARTS = {
        fiddle: {db: 0, echo: -17},
        recorder: {db: -10.7, echo: -17},
        lute: {db: -8.8, echo: -17},
        drum: {db: -1, echo: -17},
    };
    // The Tavern: a small wooden room full of people, so the echo is short and starts
    // soon. One echo for all, because the convolver is the expensive part; each
    // instrument sends its own share into it.
    const ROOM = {seconds: 0.4, gap: 0.008};
    // What the echo gains on the way, measured: a share of -28 dB is heard at -17 dB.
    const ECHO_GAIN = 11;
    // They speak later than a plucked string, so they start sooner.
    const EARLY = {fiddle: 0.028, recorder: 0.02};
    // Through walls: two low-pass filters (Hz), and the loudness they take away.
    const WALLS = [500, 900], WALLS_GAIN = 1.7;
    const db = x => 10 ** (x / 20);

    class Player {
        constructor(ctx) {
            this.ctx = ctx;
            this.instruments = {};   // name -> {zones, buffers}, once loaded
            this.loading = {};       // name -> promise
            this.sounding = new Set();
            this.late = 0;           // for the tests: notes begun late, left out,
            this.missed = 0;
            this.most = 0;           // and the most sounds at once
            const gain = (v = 1) => { const n = ctx.createGain(); n.gain.value = v; return n; };
            const lowpass = f => { const n = ctx.createBiquadFilter(); n.type = "lowpass"; n.frequency.value = f; n.Q.value = -3; return n; };
            // instrument -> bus -> as it is in the room -> master
            //            -> echo ->    through the walls ->
            this.bus = gain();
            this.echo = ctx.createConvolver();
            this.echo.normalize = false;
            this.master = gain();
            this.clear = gain(0);
            this.muffled = gain(0);
            this.echo.connect(this.bus);
            this.bus.connect(this.clear).connect(this.master);
            const walls = WALLS.map(lowpass);
            this.bus.connect(walls[0]).connect(walls[1]).connect(this.muffled).connect(this.master);
            this.master.connect(ctx.destination);
            this.parts = {};
            for (const name in PARTS) {
                const level = gain(db(PARTS[name].db)), share = gain(db(PARTS[name].echo - ECHO_GAIN));
                level.connect(this.bus);
                level.connect(share).connect(this.echo);
                this.parts[name] = {level, share};
            }
            this.room(ROOM);
            this.wobble = ctx.createOscillator();   // one vibrato, shared
            this.wobble.frequency.value = 5.4;
            this.wobble.start();
        }

        /** The echo's length and how soon it starts, in seconds. */
        room({seconds, gap}) {
            const rate = this.ctx.sampleRate, n = Math.floor(seconds * rate), lead = Math.floor(gap * rate);
            const buffer = this.ctx.createBuffer(1, n + lead, rate), d = buffer.getChannelData(0), r = chance(3, "room");
            let soft = 0, power = 0;
            for (let i = 0; i < n; i++) {
                soft += 0.16 * ((r.next() * 2 - 1) * 10 ** (-3 * i / n) - soft);
                d[lead + i] = soft;
                power += soft * soft;
            }
            // The same loudness for every length.
            for (let i = 0; i < d.length; i++) d[i] /= Math.sqrt(power);
            this.echo.buffer = buffer;
        }

        /** How far an instrument's echo is below it, in dB. */
        echoOf(name, level) { this.parts[name].share.gain.setTargetAtTime(db(level - ECHO_GAIN), this.ctx.currentTime, 0.05); }

        /** Fetch an instrument, once. One that failed is tried again on the next call. */
        load(name) {
            if (!this.loading[name]) this.loading[name] = this.fetch(name).catch(error => { delete this.loading[name]; throw error; });
            return this.loading[name];
        }

        async fetch(name) {
            const answer = await fetch(HERE + FILES[name]);
            if (!answer.ok) throw new Error(FILES[name] + ": HTTP " + answer.status);
            const {zones, samples} = unpack(await answer.arrayBuffer());
            if (this.ctx.state === "closed") return;   // the music was dropped meanwhile
            const buffers = {};
            await Promise.all(Object.entries(samples).map(async ([id, ogg]) => { buffers[id] = await this.ctx.decodeAudioData(ogg); }));
            this.instruments[name] = {zones, buffers};
        }

        /** How loud it is where the listener stands: in the room, and through the walls. */
        listen(clear, muffled, fade) {
            const t = this.ctx.currentTime;
            // It is within 5% of the new level after three of these time constants.
            this.clear.gain.setTargetAtTime(clear, t, fade / 3);
            this.muffled.gain.setTargetAtTime(muffled * WALLS_GAIN, t, fade / 3);
        }

        /** Stop every sound, those handed over but not begun too. */
        hush() {
            for (const src of this.sounding) src.stop();
        }

        play(note, at) {
            const instrument = this.instruments[note.part];
            if (!instrument) return;   // still on its way
            const ctx = this.ctx, bowed = !!BOWED[note.inst], now = ctx.currentTime;
            let t = at - (EARLY[note.inst] || 0);
            if (t < now) {
                if (now - t > 0.03) this.late++;
                t = now;
            }
            for (const z of instrument.zones[note.inst]) {
                if (note.k < z.k[0] || note.k > z.k[1] || note.v < z.v[0] || note.v > z.v[1]) continue;
                const src = ctx.createBufferSource(), env = ctx.createGain(), rate = 2 ** ((note.k - z.root) / 12);
                src.buffer = instrument.buffers[z.s];
                src.playbackRate.value = rate;
                if (z.loop) { src.loop = true; [src.loopStart, src.loopEnd] = z.loop; }
                const peak = (note.v / 127) ** 2 * db(z.db + note.db), attack = Math.max(z.a, bowed ? 0.025 : 0.003);
                const release = Math.min(Math.max(z.r, 0.09), bowed ? 0.12 : 1.2), end = t + Math.max(note.len, attack + 0.005);
                env.gain.setValueAtTime(0, t);
                env.gain.linearRampToValueAtTime(peak, t + attack);
                if (z.sus < 1) env.gain.setTargetAtTime(peak * z.sus, t + attack, Math.max(z.d, 0.001) / (5 * Math.LN10));
                env.gain.setTargetAtTime(0, end, release / 5);
                let sway = null;
                if (bowed && note.len > 0.3) {
                    // Vibrato grows in on a long note.
                    sway = ctx.createGain();
                    // From the start: a new gain is 1, which would swing the speed from a stop to double.
                    sway.gain.value = 0;
                    sway.gain.setValueAtTime(0, now);
                    sway.gain.setValueAtTime(0, t + 0.15);
                    sway.gain.linearRampToValueAtTime(rate * 0.0069, t + 0.4);
                    this.wobble.connect(sway).connect(src.playbackRate);
                }
                src.connect(env).connect(this.parts[note.part].level);
                src.start(t);
                src.stop(end + release * 1.6);
                this.sounding.add(src);
                this.most = Math.max(this.most, this.sounding.size);
                src.onended = () => {
                    this.sounding.delete(src);
                    env.disconnect();
                    if (sway) { this.wobble.disconnect(sway); sway.disconnect(); }
                };
            }
        }
    }

    /** An instrument's file, as pack.py describes it. */
    function unpack(file) {
        const view = new DataView(file), word = String.fromCharCode(...new Uint8Array(file, 0, 4));
        // A server that does not have the file may answer with the game's page.
        if (word !== "BAND") throw new Error("not an instrument");
        const size = view.getUint32(4, true), head = JSON.parse(new TextDecoder().decode(new Uint8Array(file, 8, size)));
        const samples = {};
        for (const [id, [at, length]] of Object.entries(head.samples)) samples[id] = file.slice(8 + size + at, 8 + size + at + length);
        return {zones: head.zones, samples};
    }

    // ------------------------------------------------------------ the band

    // Seconds of music handed to the browser before it is due. A frame of the game holds
    // up this page, on a slow tablet for a second and more when a room opens. How loud
    // the music is does not wait for this, only who plays.
    const AHEAD = 3;
    const PLANNED = 7;     // seconds worked out before they are due
    const TOO_LATE = 0.05; // a note later than this is left out

    class Band {
        /** here: {instrument: true} for those who play. */
        constructor(player, here) {
            this.player = player;
            this.here = here;
            this.on = null;
        }

        /** Start a performance at t0 on the audio clock; it may already be under way. */
        start(plan, t0) {
            this.on = {plan, t0, next: -1, queue: [], strains: {}};
            this.tick();
        }

        stop() { this.on = null; }

        startsAt(j) {
            const {plan} = this.on;
            return j < 0 ? 0 : LEAD_IN + (plan.strains[j].at - plan.tune.group) * plan.eighth;
        }

        write(j, from) {
            const {plan, queue, strains} = this.on, a = arrange(plan, j, this.here);
            strains[j] = a;
            for (const n of a.notes) if (n.t >= from) queue.push(n);
            queue.sort((x, y) => x.t - y.t);
        }

        /** Call often. Only a gap longer than AHEAD can hurt the music: then the notes that
         *  were due in it are left out, and it goes on at its place. */
        tick() {
            const on = this.on;
            if (!on) return;
            const at = this.player.ctx.currentTime - on.t0;
            if (at > on.plan.seconds) {
                this.on = null;
                return;
            }
            while (on.next < on.plan.strains.length && this.startsAt(on.next) < at + PLANNED) this.write(on.next++, at - 0.03);
            while (on.queue.length && on.queue[0].t < at + AHEAD) {
                const n = on.queue.shift();
                if (n.t < at - TOO_LATE) this.player.missed++;
                else this.player.play(n, on.t0 + n.t);
            }
        }

        /** Someone came or went: the rest of this strain is worked out again for those here. */
        change(here) {
            this.here = here;
            if (!this.on) return;
            const from = this.player.ctx.currentTime - this.on.t0 + AHEAD;
            this.on.queue = [];
            const j = this.on.next - 1;
            for (let i = Math.max(-1, j - 3); i <= j; i++) this.write(i, from);
        }

        now() {
            const on = this.on;
            if (!on) return null;
            const at = this.player.ctx.currentTime - on.t0;
            let j = -1;
            on.plan.strains.forEach((s, i) => { if (LEAD_IN + s.at * on.plan.eighth <= at) j = i; });
            return {plan: on.plan, at, j, role: on.strains[j] && on.strains[j].role, strains: on.strains};
        }
    }

    // ------------------------------------------------------------ the house

    const TICK_MS = 80;
    // A walk past the Tavern and back does not load it all again.
    const DROP_AFTER_MS = 180000;
    // After an instrument did not come.
    const RETRY_MS = 30000;

    /** The game's side of it. */
    class House {
        constructor() {
            this.names = [];
            this.levels = [0, 0];
            this.loud = 1;
            this.quietAt = 0;
            this.dropping = 0;
            // The browser holds sound back until the player has tapped or typed something.
            const wake = () => this.wake();
            for (const event of ["pointerdown", "keydown", "touchend"]) window.addEventListener(event, wake, {capture: true, passive: true});
            document.addEventListener("visibilitychange", wake);
            if (window.salemMusicNow) this.follow(window.salemMusicNow);
        }

        /** What sound.gd says: who plays near the player's character (nobody, or too far
         *  off: an empty list), how loud it is there, and the game's volume. */
        follow({players, clear, muffled, fade, volume}) {
            this.volume(volume);
            this.hear(clear, muffled, fade);
            if (players.join() !== this.names.join()) this.players(players);
        }

        /** Who plays, as instrument names. */
        players(names) {
            this.names = names.filter(name => FILES[name]);
            clearTimeout(this.dropping);
            this.dropping = 0;
            if (!this.names.length) {
                if (this.ctx) this.dropping = setTimeout(() => this.drop(), DROP_AFTER_MS);
                return;
            }
            if (!this.ctx) this.open();
            this.fetchInstruments();
            this.band.change(Object.fromEntries(this.names.map(name => [name, true])));
        }

        /** How loud it is where the player's character is, each 0 to 1, reached in fade seconds. */
        hear(clear, muffled, fade) {
            if (this.levels[0] + this.levels[1] > 0 && clear + muffled === 0) this.quietAt = performance.now() + fade * 2000;
            this.levels = [clear, muffled];
            if (this.player) this.player.listen(clear, muffled, fade);
        }

        /** The game's volume, 0 to 1, with the music's own level in it. */
        volume(v) {
            this.loud = v;
            if (this.player) this.player.master.gain.setTargetAtTime(v, this.ctx.currentTime, 0.03);
        }

        open() {
            // "playback": bigger steps for the audio thread, so less work. When a sound
            // starts does not matter to the hundredth, only that they start in time.
            this.ctx = new (window.AudioContext || window.webkitAudioContext)({latencyHint: "playback"});
            this.player = new Player(this.ctx);
            this.player.master.gain.value = this.loud;
            this.player.listen(...this.levels, 0.05);
            this.band = new Band(this.player, {});
            this.timer = setInterval(() => this.tick(), TICK_MS);
            this.wake();
        }

        async fetchInstruments() {
            const player = this.player;
            let failed = false;
            for (const name of this.names) {
                try {
                    await player.load(name);
                } catch (error) {
                    // Without its sounds an instrument is silent; the game goes on.
                    if (player === this.player) console.warn("tavern music: " + name + ": " + error);
                    failed = true;
                }
                if (player !== this.player) return;   // dropped meanwhile
            }
            // Somebody who sits in the room makes no new approach, so it tries by itself too.
            clearTimeout(this.retrying);
            if (failed && this.names.length) this.retrying = setTimeout(() => this.fetchInstruments(), RETRY_MS);
        }

        /** Play, unless the page is out of sight: then the game stands still, and nothing
         *  would tell the music that the fiddler has stopped. */
        wake() {
            if (!this.ctx) return;
            if (document.hidden) {
                // Now, because a hidden page may get no tick before it is shown again.
                this.quiet();
                this.ctx.suspend();
            } else if (this.ctx.state !== "running") this.ctx.resume().catch(() => {});
        }

        /** Also after a tune's end, when its last notes may still ring. */
        quiet() {
            this.band.stop();
            this.player.hush();
        }

        tick() {
            // It plays on while it fades out, also when nobody is near any more.
            const audible = this.levels[0] + this.levels[1] > 0 || performance.now() < this.quietAt;
            // The audio clock stands still while the browser holds the sound back, so the
            // music is picked up afresh at its place afterwards.
            if (!audible || document.hidden || this.ctx.state !== "running") {
                this.quiet();
                return;
            }
            if (!this.band.on) {
                if (!this.names.some(name => this.player.instruments[name])) return;
                // Between two tunes it waits, and has the next one ready a little early.
                const now = Date.now() / 1000;
                let slot = evening(now);
                if (now >= slot.start + slot.plan.seconds) slot = after(slot);
                if (slot && slot.start - now < AHEAD) this.band.start(slot.plan, this.ctx.currentTime + slot.start - now);
            }
            this.band.tick();
        }

        /** Give back the memory and the audio thread. This file stays, idle. */
        drop() {
            clearInterval(this.timer);
            clearTimeout(this.retrying);
            this.dropping = 0;
            this.ctx.close();
            this.ctx = this.player = this.band = null;
        }
    }

    const parts = {TUNES, parse, FILES, PARTS, ROOM, LEAD_IN, INTRO_BARS, perform, evening, after, arrange, roles, unpack, Player, Band, House};
    if (typeof module !== "undefined") module.exports = parts;   // the tests, in Node
    else {
        window.TavernBand = parts;
        window.salemMusic = new House();
    }
})();
