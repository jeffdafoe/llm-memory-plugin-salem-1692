// The loading screen's lamp (LLM-1539). It flickers over the page while the game
// loads. When the game is ready it sets window.salemGameReady and calls
// window.salemLamp.out(): the flame is gone at once, the screen goes black,
// lightning strikes, and the game fades in. The flag is for a game that is ready
// before this script has come.
//
// The bar is for the whole load. Godot knows only its own download, which is the
// first part; the game reports the rest with window.salemLamp.loaded(share).
//
// out(volume) takes the player's volume, 0 to 1, for the thunder. A browser may
// refuse sound until the player has tapped the page; then the lightning is silent.
//
// It lies over Godot's own loading page, which shows the same lantern as a still
// picture (boot_splash/image). That page stays if this script or its art
// (loading-art.js) does not load, and shows again if the game cannot start, with
// Godot's message.
//
// Only opacity and transform move. The browser animates those apart from the
// page's main thread, which the engine keeps busy for seconds while it starts.
(function () {
    'use strict';

    const CSS = `
#salem-lamp, #salem-dark { position: fixed; inset: 0; z-index: 10; }
#salem-lamp { background: #111921; display: flex; align-items: center; justify-content: center; }
#salem-dark { background: #000; opacity: 0; overflow: hidden; }
#salem-dark .strike, #salem-dark .sky, #salem-dark .bolt { position: absolute; left: 0; top: 0; width: 100%; height: 100%; }
#salem-dark .strike { opacity: 0; will-change: opacity; }
#salem-dark .bolt { fill: none; stroke-linejoin: round; stroke-linecap: round; }
#salem-lamp .picture { position: relative; flex: none; width: min(100vw, 100vh, 1024px); aspect-ratio: 1; }
#salem-lamp .layer { position: absolute; left: 0; top: 0; width: 100%; height: 100%; display: block; }
#salem-lamp .light, #salem-lamp .flame { will-change: opacity, transform; }
#salem-lamp .flame { position: absolute; display: block; }
#salem-lamp .bar {
    position: absolute; left: 30%; width: 40%; bottom: 9%; height: 6px; border-radius: 3px;
    background: #2a3138; overflow: hidden;
}
#salem-lamp .fill {
    height: 100%; background: #d9a24a; transform: scaleX(0); transform-origin: 0 50%;
}`;

    // The flame is on two springs, one for its lean and one for its height. Gusts
    // push it from its place and it bounces back, past the middle and back again.
    // Once in a round it sinks until it almost goes out, then leaps up. Each load
    // has its own gusts. The round ends at rest, as it starts, so it can repeat.
    const FLAME_ROUND = 9000;
    const FLAME_STEP = 40;
    const FLAME_SINKS = [4600, 5500];
    const FLAME_STARTS = 200;
    const FLAME_SETTLES = 700;
    // The end, from the call to out(). It is meant to startle: the bar fills, and
    // with no sign before it the flame is gone in one frame. The dark lantern
    // shows for a moment, the screen cuts to black, lightning strikes twice, the
    // second time nearer, and after three quarters of a second of black the game
    // fades in, very quickly. Nothing else fades: each thing is there or not. All
    // parts run for the same time, so that none ends before the others.
    //
    // Two flashes, and no more: three in one second can start a seizure.
    const BAR_FILLS = 150;
    const BLACK_AT = 400;
    const GAME_SHOWS_AT = 1930;
    const END = GAME_SHOWS_AT + 250;
    const LIGHT_GOES = [[0, 1], [BAR_FILLS, 1], [BAR_FILLS + 1, 0], [END, 0]];
    const DARK_COMES_AND_GOES = [[0, 0], [BLACK_AT, 0], [BLACK_AT + 1, 1], [GAME_SHOWS_AT, 1], [END, 0]];
    // The lamp leaves while the black is solid.
    const LAMP_LEAVES = [[0, 1], [500, 1], [600, 0], [END, 0]];
    // Each has its clap at the same moment: the far one higher and quieter.
    const STRIKES = [
        { at: 900, shown: shownBetween(900, 980), left: .2, sky: .5, thick: 1, pitch: 1.25, loud: .4 },
        { at: 1070, shown: shownBetween(1070, 1180), left: .55, sky: 1, thick: 2.2, pitch: .92, loud: .8 },
    ];

    // The download's part of the bar. After it the engine starts, which nothing
    // reports, so the bar creeps on to the second share. It sets off a little
    // before the download's end: Godot's last report can come after the engine has
    // stopped the page's main thread, too late to be drawn.
    const DOWNLOADED = 0.7;
    const NEARLY_DOWNLOADED = 0.9;
    const STARTING = 0.78;

    const art = window.salemLampArt;
    const progress = document.getElementById('status-progress');
    const notice = document.getElementById('status-notice');
    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const watchers = [];
    let lamp = null;
    let dark = null;
    let ended = false;
    let shown = 0;
    let audio = null;
    let thunder = null;
    let thundering = false;

    function shownBetween(start, end) {
        return [[0, 0], [start, 0], [start + 1, 1], [end, 1], [end + 1, 0], [END, 0]];
    }

    function animate(element, property, points, options) {
        const length = points[points.length - 1][0];
        const frames = points.map(([time, value]) => ({ offset: time / length, [property]: value }));
        return element.animate(frames, Object.assign({ duration: length, fill: 'both' }, options));
    }

    function add(parent, className, tag) {
        const element = document.createElement(tag || 'div');
        element.className = className;
        parent.appendChild(element);
        return element;
    }

    // The game takes no taps through the lamp: they stop at this layer.
    function build() {
        lamp = document.createElement('div');
        lamp.id = 'salem-lamp';
        lamp.setAttribute('aria-hidden', 'true');
        const picture = add(lamp, 'picture');
        add(picture, 'layer', 'img').src = art.unlit;
        const goes = add(picture, 'layer light goes');
        const flickers = add(goes, 'layer light flickers');
        add(flickers, 'layer', 'img').src = art.lit;
        const flame = add(flickers, 'flame', 'img');
        flame.src = art.flame;
        Object.assign(flame.style, art.flameBox);
        add(add(goes, 'bar'), 'fill');

        dark = document.createElement('div');
        dark.id = 'salem-dark';
        dark.setAttribute('aria-hidden', 'true');
    }

    // A jagged line of points from one place to another: the middle of each piece
    // is pushed aside, by less each time.
    function jagged(from, to, push) {
        if (push < 2) return [from, to];
        const middle = [
            (from[0] + to[0]) / 2 + (Math.random() - .5) * push,
            (from[1] + to[1]) / 2 + (Math.random() - .5) * push * .5,
        ];
        return jagged(from, middle, push / 2).concat(jagged(middle, to, push / 2).slice(1));
    }

    // Lightning from the top of the screen to near its foot, with branches: a new
    // one each time. The sky is brightest where it comes from.
    function buildStrike({ left, sky: brightness, thick: nearness }) {
        const [width, height] = [window.innerWidth, window.innerHeight];
        const top = width * (left + Math.random() * .25);
        const trunk = jagged([top, -10], [top + (Math.random() - .5) * width * .3, height * .92], height * .28);
        const lines = [[trunk, 1]];
        for (let i = 0; i < 5; i++) {
            const start = trunk[Math.floor(trunk.length * (.12 + .15 * i))];
            const side = Math.random() < .5 ? -1 : 1;
            const reach = height * (.12 + Math.random() * .2);
            lines.push([jagged(start, [start[0] + side * reach, start[1] + reach * 1.1], reach * .4), .45]);
        }

        const strike = add(dark, 'strike');
        const sky = add(strike, 'sky');
        sky.style.opacity = brightness;
        sky.style.background = `radial-gradient(ellipse 90% 110% at ${top}px 0, #e6ecff, #7486c8 45%, #1d2650)`;
        const bolt = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
        bolt.setAttribute('class', 'bolt');
        const thick = Math.max(3, height / 170) * nearness;
        // A wide faint line, a narrower one and a white core make the glow.
        [['#7f9bff', 6, .18], ['#b9c8ff', 2.6, .45], ['#ffffff', 1, 1]].forEach(([colour, wide, strength]) => {
            lines.forEach(([points, share]) => {
                const line = document.createElementNS('http://www.w3.org/2000/svg', 'polyline');
                line.setAttribute('points', points.map((point) => point.map(Math.round).join()).join(' '));
                line.setAttribute('stroke', colour);
                line.setAttribute('stroke-width', thick * wide * share);
                line.setAttribute('stroke-opacity', strength);
                bolt.appendChild(line);
            });
        });
        strike.appendChild(bolt);
        return strike;
    }

    // Sound is an extra: whatever goes wrong with it, the show goes on.
    function wakeAudio() {
        if (audio && audio.state === 'suspended') audio.resume().catch(() => {});
    }

    function listenForTaps(listen) {
        const change = listen ? 'addEventListener' : 'removeEventListener';
        ['pointerdown', 'pointerup', 'keydown'].forEach((name) => window[change](name, wakeAudio, true));
    }

    // One round of the flame, as points for animate(). The light follows the
    // flame's height, but only a little: a whole screen that flashes with every
    // bounce could start a seizure.
    function blowFlame() {
        const between = (low, high) => low + Math.random() * (high - low);
        const seconds = FLAME_STEP / 1000;
        const light = [];
        const flame = [];
        let lean = 0;
        let leanSpeed = 0;
        let height = 1;
        let heightSpeed = 0;
        let glow = 1;
        let nextGust = FLAME_STARTS;
        for (let time = 0; time <= FLAME_ROUND; time += FLAME_STEP) {
            const sinks = time >= FLAME_SINKS[0] && time < FLAME_SINKS[1];
            if (time >= nextGust && time < FLAME_ROUND - 2 * FLAME_SETTLES) {
                // Mostly against the last lean, so that it is thrown from side to side.
                const side = Math.random() < .75 ? -Math.sign(lean || between(-1, 1)) : Math.sign(lean);
                leanSpeed += side * between(200, 460);
                heightSpeed += between(-9, 13);
                nextGust = time + between(220, 750);
            }
            leanSpeed += (-110 * lean - 4 * leanSpeed) * seconds;
            lean += leanSpeed * seconds;
            heightSpeed += (260 * ((sinks ? .4 : 1) - height) - 8 * heightSpeed) * seconds;
            height += heightSpeed * seconds;
            glow += ((sinks ? .38 : 1) - glow) * .3;

            const free = Math.min(1, time / FLAME_STARTS, (FLAME_ROUND - time) / FLAME_SETTLES);
            const tall = 1 + (Math.min(1.55, Math.max(.32, height)) - 1 + between(-.05, .05)) * free;
            const wide = Math.min(1.2, Math.max(.7, 1 / Math.sqrt(tall)));
            const skew = Math.min(30, Math.max(-30, lean)) * free;
            flame.push([time, `scale(${wide.toFixed(3)}, ${tall.toFixed(3)}) skewX(${skew.toFixed(1)}deg)`]);
            light.push([time, Math.min(1, glow * (.95 + .16 * (tall - 1)))]);
        }
        return { light, flame };
    }

    function prepareThunder() {
        try {
            audio = new (window.AudioContext || window.webkitAudioContext)();
            const bytes = Uint8Array.from(atob(art.thunder), (letter) => letter.charCodeAt(0));
            audio.decodeAudioData(bytes.buffer).then((sound) => { thunder = sound; }, () => {});
            // A tap while the lamp burns lets the browser play sound.
            listenForTaps(true);
        } catch (error) {
            closeAudio();
        }
    }

    function closeAudio() {
        listenForTaps(false);
        if (audio) audio.close().catch(() => {});
        audio = null;
    }

    // Only on audio that runs now: a sound started on audio that the browser holds
    // back would come later, at the player's first tap in the game.
    //
    // started is when the ending began, on performance.now()'s clock. The page is
    // busy at that moment, so it can be well before now; the sound's own way to the
    // speaker also takes time.
    function clap(volume, started) {
        if (!audio || audio.state !== 'running' || !thunder || !(volume > 0)) return;
        try {
            // An MP3 begins with a little silence; the clap must be on the flash.
            const begins = thunder.getChannelData(0).findIndex((level) => Math.abs(level) > .05);
            const offset = Math.max(0, begins) / thunder.sampleRate;
            const start = audio.currentTime + (started - performance.now()) / 1000 - (audio.outputLatency || 0);
            STRIKES.forEach((strike) => {
                const source = audio.createBufferSource();
                source.buffer = thunder;
                source.playbackRate.value = strike.pitch;
                const gain = audio.createGain();
                gain.gain.value = strike.loud * Math.min(volume, 1);
                source.connect(gain).connect(audio.destination);
                source.start(Math.max(audio.currentTime, start + strike.at / 1000), offset);
            });
            // The thunder rolls on into the game, and is over by then.
            thundering = true;
            setTimeout(closeAudio, 6000);
        } catch (error) {
            console.warn('loading lamp, thunder:', error);
        }
    }

    function part(name) {
        return lamp.querySelector('.' + name);
    }

    function watch(element, options, callback) {
        const watcher = new MutationObserver(callback);
        watcher.observe(element, options);
        watchers.push(watcher);
    }

    // The bar only goes forward.
    function fillBar(share, time, easing) {
        if (!lamp || share <= shown) return;
        shown = Math.min(share, 1);
        const fill = part('fill');
        fill.style.transition = `transform ${time}ms ${easing}`;
        fill.style.transform = `scaleX(${shown})`;
    }

    function showProgress() {
        if (!progress.hasAttribute('value') || !(progress.max > 0)) return;
        const share = progress.value / progress.max;
        if (share < NEARLY_DOWNLOADED) {
            fillBar(DOWNLOADED * share, 300, 'linear');
        } else {
            fillBar(STARTING, 8000, 'ease-out');
        }
    }

    function loaded(share) {
        if (!ended) fillBar(share, 800, 'ease-out');
    }

    function remove() {
        ended = true;
        watchers.forEach((watcher) => watcher.disconnect());
        lamp.remove();
        dark.remove();
        if (!thundering) closeAudio();
    }

    // Runs a step of the show. If the browser cannot do it, the lamp leaves: it
    // must never stay over the game or over Godot's message.
    function orRemove(step) {
        try {
            step();
        } catch (error) {
            console.warn('loading lamp:', error);
            remove();
        }
    }

    function light() {
        // The game was ready, or could not start, before the pictures were.
        if (ended || window.salemGameReady || notice.hasChildNodes()) {
            ended = true;
            return;
        }
        const style = document.createElement('style');
        style.textContent = CSS;
        document.head.appendChild(style);
        document.body.append(lamp, dark);
        if (!calm) {
            prepareThunder();
            const { light, flame } = blowFlame();
            animate(part('flickers'), 'opacity', light, { iterations: Infinity });
            animate(part('flame'), 'transform', flame, { iterations: Infinity });
        }
        showProgress();
        watch(progress, { attributes: true }, showProgress);
        // Godot writes here only when the game cannot start.
        watch(notice, { childList: true }, remove);
    }

    function out(volume) {
        if (ended) return;
        ended = true;
        // From here a tap is for the game, and must not start the thunder.
        listenForTaps(false);
        if (!lamp || !lamp.isConnected) return;
        orRemove(() => goOut(volume));
    }

    function goOut(volume) {
        fillBar(1, BAR_FILLS, 'linear');
        animate(part('goes'), 'opacity', LIGHT_GOES);
        animate(lamp, 'opacity', LAMP_LEAVES);
        if (!calm) {
            STRIKES.forEach((strike) => animate(buildStrike(strike), 'opacity', strike.shown));
        }
        const darkness = animate(dark, 'opacity', DARK_COMES_AND_GOES);
        if (!calm) darkness.ready.then(() => clap(volume, darkness.startTime), () => {});
        // Taps reach the game again when the layers are gone.
        darkness.finished.then(remove, remove);
    }

    window.salemLamp = { loaded, out };
    if (!art || !progress || !notice) return;
    build();
    Promise.all(Array.from(lamp.querySelectorAll('img'), (img) => img.decode())).then(() => orRemove(light), () => { ended = true; });
})();
