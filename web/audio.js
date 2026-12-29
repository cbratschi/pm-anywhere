'use strict';

/**
 * Owns a session's Web Audio output. Waveform and sequencer buffers advance
 * independently, so a long effect never delays the next notes.
 */
class PMPlayback {
    context = null;
    requested = false;
    effects = new PMAudioTrack();
    music = new PMAudioTrack();

    /**
     * Starts or resumes playback when the browser permits it. A frame that
     * has never requested sound needs no audio context.
     */
    enable() {
        if (!this.requested || !globalThis.AudioContext) {
            return;
        }

        try {
            this.context ??= new AudioContext();

            if (this.context.state === 'suspended') {
                this.context.resume().catch(() => {});
            }
        } catch {
            //a missing output device must not block the guest
        }
    }

    /**
     * Copies fresh signed PCM to Web Audio. Never accumulate stale packets
     * while the browser requires another user gesture.
     * @param {object[]} packets Waveform or music packets from the runtime.
     */
    play(packets) {
        if (!this.requested) {
            this.requested = true;

            this.enable();
        }

        for (const packet of packets) {
            const track = packet.music ? this.music : this.effects;

            if (packet.reset) {
                track.stop();
            } else if (this.context?.state === 'running') {
                track.enqueue(this.context, packet);
            }
        }
    }

    /**
     * Waits for the final queued Web Audio samples of a windowless player.
     * @returns {Promise<void>} Resolves once both timelines have drained.
     */
    async drain() {
        const sources = [...this.effects.sources, ...this.music.sources];

        await Promise.all(
            sources.map(
                (source) =>
                    new Promise((resolve) =>
                        source.addEventListener('ended', resolve, { once: true }),
                    ),
            ),
        );
    }

    /** Cancels both timelines before another guest can use this frame. */
    stop() {
        this.effects.stop();
        this.music.stop();

        this.requested = false;
    }
}

/** Tracks scheduled audio sources belonging to one virtual OS/2 device. */
class PMAudioTrack {
    next = 0;
    sources = new Set();

    /**
     * Schedules one interleaved packet at the guest sample rate.
     * @param {BaseAudioContext} context Running playback context.
     * @param {object} packet Interleaved signed little-endian PCM.
     */
    enqueue(context, packet) {
        const sampleBytes = Int16Array.BYTES_PER_ELEMENT;
        const fullScale = 32768; // Absolute value of the lowest signed PCM sample.
        const startLead = 0.01; // Seconds of margin for the first browser audio quantum.
        const maxLead = 0.25; // Seconds allowed ahead of playback after resuming a tab.
        const { pcm, channels, rate } = packet;
        const frames = pcm.byteLength / (channels * sampleBytes);
        const data = new DataView(pcm.buffer, pcm.byteOffset, pcm.byteLength);
        const buffer = context.createBuffer(channels, frames, rate);

        for (let channel = 0; channel < channels; channel++) {
            const samples = buffer.getChannelData(channel);

            for (let i = 0; i < frames; i++) {
                const offset = (i * channels + channel) * sampleBytes;

                samples[i] = data.getInt16(offset, true) / fullScale;
            }
        }

        const now = context.currentTime;

        if (this.next > now + maxLead) {
            this.stop();
        }

        if (this.next <= now) {
            this.next = now + startLead;
        }

        const source = context.createBufferSource();

        source.buffer = buffer;
        source.onended = () => this.sources.delete(source);

        source.connect(context.destination);
        this.sources.add(source);
        source.start(this.next);

        this.next += buffer.duration;
    }

    /** Cancels even sources whose scheduled start time is in the future. */
    stop() {
        for (const source of this.sources) {
            source.stop();
        }

        this.sources.clear();

        this.next = 0;
    }
}
