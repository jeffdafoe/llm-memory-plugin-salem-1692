// The loading screen's lamp (LLM-1539). It flickers over the page while the game
// loads. When the game is ready it sets window.salemGameReady and calls
// window.salemLamp.out(): the flame goes out, the screen goes black, and the game
// fades in. The flag is for a game that is ready before this script has come.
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
#salem-dark { background: #000; opacity: 0; }
#salem-lamp .picture { position: relative; flex: none; width: min(100vw, 100vh, 1024px); aspect-ratio: 1; }
#salem-lamp .layer { position: absolute; left: 0; top: 0; width: 100%; height: 100%; display: block; }
#salem-lamp .light, #salem-lamp .flame { will-change: opacity, transform; }
#salem-lamp .flame { position: absolute; display: block; }
#salem-lamp .smoke {
    position: absolute; left: 49.3%; top: 41%; width: 1.4%; height: 10%; border-radius: 50%;
    background: linear-gradient(to top, rgba(170, 190, 210, .75), rgba(170, 190, 210, 0));
    filter: blur(4px); opacity: 0; transform-origin: 50% 100%;
}
#salem-lamp .bar {
    position: absolute; left: 30%; width: 40%; bottom: 9%; height: 6px; border-radius: 3px;
    background: #2a3138; overflow: hidden;
}
#salem-lamp .fill {
    height: 100%; background: #d9a24a; transform: scaleX(0); transform-origin: 0 50%;
    transition: transform .3s linear;
}`;

    // [milliseconds, value] pairs. The light is uneven, and once in a round it
    // sinks until it almost goes out.
    const FLICKER_LIGHT = [
        [0, 1], [220, .86], [330, .97], [700, .9], [790, .72], [880, .95], [1500, 1], [1900, .88],
        [2050, .98], [2700, .8], [3000, .42], [3120, .55], [3260, .3], [3420, .34], [3560, .85],
        [3650, .7], [3800, 1], [4500, .9], [4600, .78], [4700, .96], [5300, 1],
    ];
    const FLICKER_FLAME = [
        [0, 'scale(1, 1) skewX(0deg)'], [260, 'scale(.96, 1.08) skewX(-4deg)'],
        [600, 'scale(1.03, .93) skewX(3deg)'], [800, 'scale(.94, .8) skewX(9deg)'],
        [1000, 'scale(.98, 1.08) skewX(-3deg)'], [1700, 'scale(1, 1) skewX(2deg)'],
        [2300, 'scale(.96, 1.1) skewX(-2deg)'], [2700, 'scale(.95, .82) skewX(-8deg)'],
        [3000, 'scale(.75, .5) skewX(-14deg)'], [3260, 'scale(.62, .36) skewX(10deg)'],
        [3420, 'scale(.66, .42) skewX(4deg)'], [3600, 'scale(.92, 1.14) skewX(-3deg)'],
        [4000, 'scale(1, 1) skewX(2deg)'], [4600, 'scale(.96, .86) skewX(7deg)'],
        [4900, 'scale(.98, 1.06) skewX(-2deg)'], [5300, 'scale(1, 1) skewX(0deg)'],
    ];
    // The end, from the call to out(): two jumps, dark lantern, black, the game.
    const LIGHT_GOES = [[0, 1], [80, .35], [170, .95], [300, .2], [430, .8], [560, .7], [600, 0]];
    const LIGHT_GOES_CALMLY = [[0, 1], [600, 0]];
    const SMOKE_AT = 620;
    const SMOKE_SHOWS = [[0, 0], [250, .5], [1300, 0]];
    const SMOKE_RISES = [
        [0, 'translateY(30%) scale(.7, .3)'], [1300, 'translateY(-70%) scale(1.8, 1.3) skewX(-8deg)'],
    ];
    // Black is solid from 500 to 850 ms of its own time, and the lamp leaves
    // inside that.
    const DARK_AT = 1500;
    const DARK_COMES_AND_GOES = [[0, 0], [500, 1], [850, 1], [2350, 0]];
    const LAMP_LEAVES_AT = DARK_AT + 550;
    const LAMP_LEAVES = [[0, 1], [200, 0]];

    const art = window.salemLampArt;
    const progress = document.getElementById('status-progress');
    const notice = document.getElementById('status-notice');
    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const watchers = [];
    let lamp = null;
    let dark = null;
    let ended = false;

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
        add(picture, 'smoke');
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

    function part(name) {
        return lamp.querySelector('.' + name);
    }

    function watch(element, options, callback) {
        const watcher = new MutationObserver(callback);
        watcher.observe(element, options);
        watchers.push(watcher);
    }

    function showProgress() {
        if (progress.max > 0 && progress.hasAttribute('value')) {
            part('fill').style.transform = `scaleX(${progress.value / progress.max})`;
        }
    }

    function remove() {
        ended = true;
        watchers.forEach((watcher) => watcher.disconnect());
        lamp.remove();
        dark.remove();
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
            animate(part('flickers'), 'opacity', FLICKER_LIGHT, { iterations: Infinity });
            animate(part('flame'), 'transform', FLICKER_FLAME, { iterations: Infinity });
        }
        showProgress();
        watch(progress, { attributes: true }, showProgress);
        // Godot writes here only when the game cannot start.
        watch(notice, { childList: true }, remove);
    }

    function out() {
        if (ended) return;
        ended = true;
        if (!lamp || !lamp.isConnected) return;
        orRemove(goOut);
    }

    function goOut() {
        animate(part('goes'), 'opacity', calm ? LIGHT_GOES_CALMLY : LIGHT_GOES);
        if (!calm) {
            animate(part('smoke'), 'opacity', SMOKE_SHOWS, { delay: SMOKE_AT });
            animate(part('smoke'), 'transform', SMOKE_RISES, { delay: SMOKE_AT });
        }
        animate(lamp, 'opacity', LAMP_LEAVES, { delay: LAMP_LEAVES_AT });
        const darkness = animate(dark, 'opacity', DARK_COMES_AND_GOES, { delay: DARK_AT });
        // Taps reach the game again as soon as it begins to show.
        setTimeout(() => {
            lamp.style.pointerEvents = 'none';
            dark.style.pointerEvents = 'none';
        }, DARK_AT + DARK_COMES_AND_GOES[2][0]);
        darkness.finished.then(remove, remove);
    }

    window.salemLamp = { out };
    if (!art || !progress || !notice) return;
    build();
    Promise.all(Array.from(lamp.querySelectorAll('img'), (img) => img.decode())).then(() => orRemove(light), () => { ended = true; });
})();
