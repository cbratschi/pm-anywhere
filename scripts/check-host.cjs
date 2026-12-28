'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

/**
 * Mixes two synthetic stereo streams in the real browser engine, cancels
 * a scheduled track and returns the samples halfway through each packet.
 * The offline graph never sends samples to the user's speakers.
 */
async function renderAudio() {
    const rate = 44100; // CD sample rate, in frames per second.
    const channels = 2;
    const frames = rate / 10; // 100 ms packets leave room for the scheduling lead.
    const sampleBytes = Int16Array.BYTES_PER_ELEMENT;
    const fullScale = 32768;
    const packets = 3; // Two packets of audio followed by silence.
    const context = new OfflineAudioContext(channels, frames * packets, rate);
    const output = new PMPlayback();

    /** Constructs a signed, little-endian PCM fixture. */
    function packet(left, right) {
        const pcm = new Uint8Array(frames * channels * sampleBytes);
        const data = new DataView(pcm.buffer);

        for (let i = 0; i < frames; i++) {
            const offset = i * channels * sampleBytes;

            data.setInt16(offset, left, true);
            data.setInt16(offset + sampleBytes, right, true);
        }

        return { rate, channels, pcm };
    }

    output.effects.enqueue(context, packet(12000, -9000));
    output.effects.enqueue(context, packet(-3000, 5000));
    output.music.enqueue(context, packet(8000, 9000));
    output.music.stop();
    output.music.enqueue(context, packet(1000, 2000));

    const result = await context.startRendering();
    const samples = [];

    for (let i = 0; i < packets; i++) {
        const middle = i * frames + frames / 2;
        const row = [];

        for (let channel = 0; channel < channels; channel++) {
            row.push(Math.round(result.getChannelData(channel)[middle] * fullScale));
        }

        samples.push(row);
    }

    return samples;
}

/** Checks channel order, concurrent playback, replacement and final silence. */
async function checkPlayback(frame) {
    const samples = await frame.evaluate(renderAudio);

    assert.deepEqual(samples, [
        [13000, -7000],
        [-3000, 5000],
        [0, 0],
    ]);
}

/**
 * Runs both Pascal samples in an offline frame with the packaged CPU worker.
 * Use the root process for each launch. The startup window belongs to the
 * previous executable and must not select its frame inside the next guest.
 */
async function runWorkers({ consoleImage, windowImage }) {
    const serial = 1;
    const parallel = 4; // PMTHREAD.PAS starts four concurrent jobs.
    const hostCount = globalThis.pmProcessors;
    const none = 0; // No frame selection while running a new process.
    const maxTurns = 4096; // Bound even a test that never reaches its last event.
    const [width, height] = [500, 320]; // Initial PMTHREAD progress bars.
    const [wider, taller] = [590, 370]; // Force layout again during execution.
    const engine = frameElement.engine;

    let turns = 0;

    /** Waits for a CPU group or the next scheduled guest wake. */
    async function dispatch(...args) {
        let reply = engine.invoke(none, args);

        while (reply?.busy) {
            if (++turns > maxTurns) {
                throw Error('Worker sample did not reach its next input wait');
            }

            const pool = globalThis.pmActivePool;

            if (pool?.pending) {
                await new Promise((resolve) => pool.whenReady(resolve));
            } else {
                await new Promise((resolve) => setTimeout(resolve, reply.delay));
            }

            reply = engine.invoke(none, ['resume']);
        }

        if (typeof reply === 'string') {
            throw Error(reply);
        }

        return reply;
    }

    /** Runs a decoded image inside the session's private virtual drive. */
    function start(name, image, count) {
        globalThis.pmProcessors = count;

        return dispatch(
            'load',
            name,
            Uint8Array.from(atob(image), (c) => c.charCodeAt(0)),
            '',
        );
    }

    /** Reports only guest-visible results and accepted worker counts. */
    function measurement(reply) {
        return {
            processors: reply.processors,
            code: reply.code,
            output: reply.output,
            peak: reply.peakWorkers,
            committed: reply.committedTurns,
            replays: reply.replayedTurns,
        };
    }

    const consoleRuns = [];

    try {
        for (const count of [serial, parallel]) {
            const result = await start('THREADS.EXE', consoleImage, count);

            consoleRuns.push(measurement(result));
        }

        await start('PMTHREAD.EXE', windowImage, parallel);
        await dispatch('resize', width, height);

        const initial = await dispatch('click', width / 2, height / 2);
        const clicked = await dispatch('click', width / 2, height / 2);
        const resized = await dispatch('resize', wider, taller);

        let result = resized;

        while (result.background && ++turns <= maxTurns) {
            result = await dispatch('workerWake');
        }

        return {
            hostCount,
            consoleRuns,
            accepted: initial.background && clicked.background,
            response: resized.canvas?.runs[0]?.[3],
            size: [resized.canvas?.width, resized.canvas?.height],
            completed: result.canvas?.runs[0]?.[3],
            window: measurement(result),
        };
    } finally {
        globalThis.pmProcessors = hostCount;

        engine.invoke(none, ['release']);
    }
}

/**
 * Checks serial and parallel results and verifies PM input during work.
 * PMANYWHERE_TEST_THREADS points at the two locally built example programs.
 */
async function pmWorkers(page, frame) {
    const folder = process.env.PMANYWHERE_TEST_THREADS;
    const serial = 1;
    const parallel = 4;
    const workerPair = 2; // Host scheduling can prevent all four calls from overlapping.
    const jobs = 8; // THREADS.PAS splits each job into sixteen compute blocks.
    const blocks = 16;
    const successfulExit = 0;
    const noReplays = 0;
    /** Encodes an explicitly provided local Pascal example for the frame. */
    const sample = (name) => fs.readFileSync(path.join(folder, name), 'base64');
    const report = await frame.evaluate(runWorkers, {
        consoleImage: sample('THREADS.EXE'),
        windowImage: sample('PMTHREAD.EXE'),
    });
    const [single, group] = report.consoleRuns;
    const available = await page.evaluate(() => navigator.hardwareConcurrency);

    assert.equal(report.hostCount, Math.min(parallel, available || serial));
    assert.equal(single.processors, serial);
    assert.equal(single.code, successfulExit);
    assert.match(single.output, /Checksum: 438575873/);
    assert.equal(group.processors, parallel);
    assert.equal(group.code, successfulExit);
    assert.equal(group.output, single.output.replace('Processors: 1', 'Processors: 4'));
    assert.ok(group.peak >= workerPair);
    assert.equal(group.committed, jobs * blocks);
    assert.equal(group.replays, noReplays);
    assert.ok(report.accepted);
    assert.equal(report.response, 'Click received while computing');
    assert.deepEqual(report.size, [590, 370]);
    assert.equal(report.completed, 'Checksum verified. Click to run again');
    assert.ok(report.window.peak >= workerPair);
    assert.ok(report.window.committed > 0);
}

module.exports = { checkPlayback, pmWorkers };
