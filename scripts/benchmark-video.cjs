/**
 * @file Measures a private OS/2 DIVE session on the offline browser desktop.
 * The benchmark neither downloads the guest nor saves frames or audio.
 */
'use strict';

const assert = require('node:assert/strict');
const { createHash } = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const { setTimeout: wait } = require('node:timers/promises');
const { pathToFileURL } = require('node:url');
const { parseArgs } = require('node:util');

const usage =
    'node scripts/benchmark-video.cjs --archive dmos219s.zip ' +
    '[--slowdown 1] [--cycles 4] [--stationary]';
// Desktop size in CSS pixels keeps the doubled client fully visible.
const viewport = { width: 1512, height: 940 };
const normalSpeed = 1;
const defaultCycles = 4; // About seven seconds of measured play.
const failure = 1; // A failed run must not print plausible measurements.

/** Validates the timing options and reads only the exact local 1.9b fixture. */
function settings(args) {
    const { values } = parseArgs({
        args,
        options: {
            archive: { type: 'string' },
            slowdown: { type: 'string' },
            cycles: { type: 'string' },
            stationary: { type: 'boolean', default: false },
        },
    });
    const rate = Number(values.slowdown ?? normalSpeed);
    const cycles = Number(values.cycles ?? defaultCycles);

    assert.ok(Number.isFinite(rate) && rate >= normalSpeed, 'Use a slowdown of at least one');
    assert.ok(Number.isSafeInteger(cycles) && cycles > 0, 'Use a positive integer cycle count');
    assert.ok(values.archive, usage);

    //the guest command IDs below refer to this version of the OS/2 beta
    const archiveBytes = 2437561;
    const digest = 'cb2f8ef6e806dc7b05d156c5f0a148966e5d49e4b4b6e990fd654238f4bc81d5';
    const file = fs.statSync(values.archive);

    assert.ok(file.isFile() && file.size === archiveBytes, 'Expected the original dmos219s.zip');

    const buffer = fs.readFileSync(values.archive);

    assert.equal(createHash('sha256').update(buffer).digest('hex'), digest, 'Archive mismatch');

    return { rate, cycles, stationary: values.stationary, buffer };
}

/** Runs Web Audio on a real browser clock without opening a speaker output. */
function useSilentAudio() {
    const Output = globalThis.AudioContext;

    if (!Output || !('sinkId' in Output.prototype)) {
        globalThis.AudioContext = undefined;

        return;
    }

    /** Forces every audio context in the test desktop to use the silent sink. */
    class SilentOutput extends Output {
        /** Preserves browser settings while redirecting playback to the silent output. */
        constructor(options) {
            super({ ...options, sinkId: { type: 'none' } });
        }
    }

    globalThis.AudioContext = SilentOutput;
}

/** Installs counters on the session frame once the guest has warmed up. */
function startMeasurement() {
    const context = playback.context;
    const music = playback.music;
    const enqueue = music.enqueue.bind(music);
    const play = playback.play.bind(playback);
    const draw = paint;
    const intervals = [];
    const clock = context.currentTime;
    const started = performance.now();

    let submitted = 0;
    let previous = 0;
    let shown = 0;
    let late = 0;
    let lead = Infinity;
    let effects = false;
    let score = false;
    let last;

    /** Counts completed client uploads, excluding toolbar and icon paints. */
    paint = function recordUpload(canvas, pixels) {
        draw(canvas, pixels);

        if (canvas === bitmap) {
            submitted++;
        }
    };

    /** Only one new image can be visible per browser frame. */
    function presented(now) {
        if (!bitmap.hidden && submitted !== previous) {
            if (last !== undefined) {
                intervals.push(now - last);
            }

            last = now;
            previous = submitted;

            shown++;
        }

        requestAnimationFrame(presented);
    }

    /** Counts gaps between successive sequencer packets on the Web Audio clock. */
    music.enqueue = function schedule(output, packet) {
        if (music.next > 0) {
            const available = music.next - output.currentTime;

            lead = Math.min(lead, available);

            if (available <= 0) {
                late++;
            }
        }

        enqueue(output, packet);
    };

    /** Checks for nonzero PCM on both paths without retaining any samples. */
    playback.play = function checkPackets(packets) {
        for (const packet of packets) {
            if (packet.music) {
                score ||= packet.pcm.some(Boolean);
            } else {
                effects ||= packet.pcm.some(Boolean);
            }
        }

        play(packets);
    };

    requestAnimationFrame(presented);

    /** Reports intervals between displayed updates and the actual elapsed time. */
    globalThis.finishMeasurement = () => {
        const second = 1000; // Milliseconds in a second.
        const percentile = 0.95;
        const precision = 10; // Round timing summaries to tenths.
        const elapsedMS = performance.now() - started;
        const rank = Math.ceil(percentile * intervals.length);

        intervals.sort((a, b) => a - b);

        return {
            elapsedMS: Math.round(elapsedMS),
            submitted,
            shown,
            fps: Math.round((shown * second * precision) / elapsedMS) / precision,
            p95MS: Math.round(intervals[rank - 1]),
            maxMS: Math.round(intervals.at(-1)),
            musicGaps: late,
            minimumLeadMS: Math.round(lead * second * precision) / precision,
            audioMS: Math.round((context.currentTime - clock) * second),
            effects,
            score,
            size: [bitmap.clientWidth, bitmap.clientHeight],
            visible: document.visibilityState === 'visible',
        };
    };
}

/** Loads the guest through the normal ZIP picker and starts the default episode. */
async function startSession(page, buffer) {
    const newGame = 4097; // New Game command in the verified OS/2 executable.
    const start = 112; // Start button in the New Game dialog.
    const width = 640;
    const height = 400;
    const warmupMS = 3500; // Let the renderer and audio queues reach steady playback.
    const root = path.resolve(__dirname, '../demo/index.html');

    await page.goto(pathToFileURL(root).href);
    assert.ok(
        await page.evaluate(() => !!globalThis.AudioContext),
        'Select a Chromium browser with silent Web Audio support',
    );

    await page.waitForFunction(() => document.querySelector('.window:not(.starting) iframe'));

    const [frame] = await Promise.all([
        page.waitForEvent('frameattached'),
        page.locator('#file').setInputFiles({
            name: 'dmos219s.zip',
            mimeType: 'application/zip',
            buffer,
        }),
    ]);

    await frame.locator('#members').selectOption('doom.exe');
    await frame.locator('#programs [value="open"]').click();
    await frame.waitForFunction(() => guest?.videoInput && guest.rect && !guest.busy);
    await frame.evaluate((id) => send('command', id), newGame);
    await frame.waitForFunction(() => guest.modal && guest.title === 'New Game');
    await frame.evaluate((id) => send('command', id), start);
    await frame.waitForFunction(() => guest.videoInput && !guest.busy && !guest.modal);
    await frame.evaluate(([w, h]) => send('resize', w, h), [width, height]);
    await frame.waitForFunction(
        ([w, h]) => bitmap.clientWidth === w && bitmap.clientHeight === h,
        [width, height],
    );
    await frame.evaluate(() => window.focus());
    await wait(warmupMS);
    await frame.waitForFunction(
        () => playback.context?.state === 'running' && playback.context.sinkId?.type === 'none',
    );

    return frame;
}

/** Sends trusted make and break events for a turn, a short walk and a pause. */
async function cycle(keyboard, stationary) {
    const turnMS = 670;
    const walkMS = 230;
    const restMS = 760;

    if (stationary) {
        await wait(turnMS + walkMS + restMS);

        return;
    }

    await keyboard.down('ArrowRight');
    await keyboard.down('Control');
    await wait(turnMS);
    await keyboard.up('ArrowRight');
    await keyboard.down('ArrowUp');
    await wait(walkMS);
    await keyboard.up('ArrowUp');
    await keyboard.up('Control');
    await wait(restMS);
}

/** Runs a single isolated, offline Chromium session and prints one JSON report. */
async function main(args) {
    if (args.includes('--help')) {
        console.log(usage);

        return;
    }

    const options = settings(args);
    const { chromium } = require('playwright');
    const channel = process.env.PM_BROWSER || (process.platform === 'win32' ? 'msedge' : 'chrome');
    const browser = await chromium.launch({
        channel: channel === 'chromium' ? undefined : channel,
        args: ['--mute-audio'],
    });

    try {
        const page = await browser.newPage({
            viewport,
            locale: 'en-US',
            offline: true,
            serviceWorkers: 'block',
        });
        const errors = [];

        page.on('pageerror', (error) => errors.push(error.message));
        await page.context().route(/^https?:/i, (route) => route.abort());
        await page.context().routeWebSocket(/^wss?:/i, (socket) => socket.close());
        await page.addInitScript(useSilentAudio);

        const frame = await startSession(page, options.buffer);
        const devtools = await page.context().newCDPSession(page);

        await devtools.send('Emulation.setCPUThrottlingRate', { rate: options.rate });
        await frame.evaluate(startMeasurement);

        for (let i = 0; i < options.cycles; i++) {
            await cycle(page.keyboard, options.stationary);
        }

        const report = await frame.evaluate(() => finishMeasurement());

        assert.deepEqual(errors, []);
        assert.ok(report.visible && Number.isFinite(report.p95MS), 'No visible guest frames');
        assert.ok(report.score && report.audioMS > 0, 'Missing music or Web Audio clock');
        assert.ok(Number.isFinite(report.minimumLeadMS), 'No queued sequencer packets');
        assert.ok(options.stationary || report.effects, 'No digital effects during movement');

        console.log(
            JSON.stringify({
                browser: browser.version(),
                slowdown: options.rate,
                cycles: options.cycles,
                stationary: options.stationary,
                ...report,
            }),
        );
    } finally {
        await browser.close();
    }
}

main(process.argv.slice(2)).catch((error) => {
    console.error(error.message);

    process.exitCode = failure;
});
