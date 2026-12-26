'use strict';

/**
 * Shows compiler setup on the desktop task button without changing VP2's screen.
 * @param {string} name Last completed unit reported by VPC.
 * @param {number} count Number of units built in this session.
 * @param {number} seconds Elapsed time since the first unit completed.
 */
function showIDEProgress(name, count, seconds) {
    notifyDesktop('title', { title: 'VP · ' + seconds + ' s · ' + count + ' · ' + name });
}

// One VP2 process lives in the compiler worker for the lifetime of this frame.
// The host paints its original VIO cells and forwards keyboard scan codes.
/**
 * Owns a single Virtual Pascal IDE worker and its VIO screen.
 */
class VPWindow {
    /**
     * Connects the VIO surface to a dedicated compiler worker.
     */
    constructor() {
        this.screen = el('vio');
        this.worker = pmCompiler('playground/compiler.js', true);
        this.worker.onmessage = (event) => this.receive(event.data);
        this.worker.onerror = (event) =>
            this.fail(
                event.message ||
                    local('Compiler worker failed', 'Compiler konnte nicht gestartet werden'),
            );
        this.pending = 0;
        this.ready = false;
        this.build = new VPBuildProgress(showIDEProgress);

        bindVIOMouse(this.screen, (input) => this.submit(input));
    }

    /**
     * Starts VP with the selected toolkit and example source.
     */
    async start(pack) {
        const source = new TextDecoder().decode(await asset('demos/pascal/COAST.PAS'));

        guest = { title: 'Virtual Pascal' };

        session++;

        el('empty').hidden = true;
        el('menus').hidden = true;
        el('toolbar').hidden = true;
        frame.hidden = false;
        this.screen.hidden = false;
        this.screen.textContent = local('Starting VP2.EXE…', 'VP2.EXE wird gestartet…');

        drawCaption();
        notifyDesktop('title', { title: guest.title });
        new ResizeObserver(() => this.fit()).observe(client);

        const runtime = await frameElement.compiledModule('vendor/pm.wasm');

        this.worker.postMessage({ op: 'ide', pack, source, runtime, cpuModule }, [pack.buffer]);
    }

    /**
     * Fits exactly 25 terminal rows into the current client height.
     */
    fit() {
        if (!client.clientWidth || !client.clientHeight) {
            return;
        }

        const row =
            Math.floor((client.clientHeight * devicePixelRatio) / vioRows) / devicePixelRatio;
        const cell = client.clientWidth / vioColumns;
        //reserve exactly 25 rows and measure the active browser's monospace face
        const probeSize = 16;

        this.screen.style.fontSize = probeSize + 'px';

        const advance = this.screen.getBoundingClientRect().width / vioColumns;

        this.screen.style.fontSize = Math.min(row * 0.88, (probeSize * cell) / advance) + 'px';
        this.screen.style.height = row * vioRows + 'px';
        this.screen.style.lineHeight = row + 'px';
    }

    /**
     * Restores keyboard input to the IDE.
     */
    focus() {
        if (
            !document.body.classList.contains('inactive') &&
            !menu &&
            !document.querySelector('dialog[open]')
        ) {
            this.screen.focus({ preventScroll: true });
        }
    }

    /**
     * Reports an IDE worker failure to the session.
     */
    fail(reason) {
        this.build.stop();
        this.worker.terminate();
        notifyDesktop('error', { message: 'VP2.EXE · ' + reason });
    }

    /**
     * Ends the worker and closes its frame.
     */
    close() {
        this.build.stop();
        this.worker.terminate();
        notifyDesktop('close');
    }

    /**
     * Translates a key event for the IDE.
     */
    key(event) {
        this.submit(vioKey(event));
    }

    /**
     * Queues terminal input for the running worker.
     */
    submit(input) {
        if (input && this.ready && this.pending < vioQueueLimit) {
            this.pending++;

            this.worker.postMessage(input);
        }
    }

    /**
     * Applies a worker response to the terminal and command state.
     */
    receive(data) {
        if (data.unit) {
            this.build.update(data.unit, data.completed);

            return;
        }

        if (!data.progress && this.build.stop()) {
            notifyDesktop('title', { title: guest.title });
        }

        if (typeof data === 'string' || data.log) {
            this.fail(data.log || data);

            return;
        }

        if (data.missing) {
            message(
                'Virtual Pascal',
                local('Press F9 to build MAIN.EXE first.', 'Zuerst mit F9 MAIN.EXE erstellen.'),
            );

            return;
        }

        if (data.exe) {
            notifyDesktop('runBuilt', { exe: data.exe });

            return;
        }

        if (data.saved !== undefined) {
            this.exportSource(data.saved);

            return;
        }

        if (data.code >= 0) {
            this.close();

            return;
        }

        paintVIO(this.screen, data.runs);

        if (data.progress) {
            return;
        }

        if (data.kit) {
            notifyDesktop('ideKit', { kit: data.kit });
        }

        if (data.launch) {
            notifyDesktop('runBuilt', { exe: data.launch });
        }

        if (!this.ready) {
            this.ready = true;

            notifyDesktop('present');
            notifyDesktop('ideReady');
            this.focus();
        } else {
            this.pending--;
        }
    }

    /**
     * Saves a copy of the current Pascal source.
     */
    exportSource(text) {
        const link = document.createElement('a');

        link.href = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }));
        link.download = 'MAIN.PAS';

        link.click();
        setTimeout(() => URL.revokeObjectURL(link.href), 1000);
    }

    /**
     * Provides host commands for the active IDE session.
     */
    actions() {
        return [
            {
                label: local('~Run EXE', 'EXE ~starten'),
                enabled: this.ready,
                action: () => this.worker.postMessage({ op: 'read', name: 'MAIN.EXE' }),
            },
            {
                label: local('~Export saved MAIN.PAS…', 'Gespeicherte MAIN.PAS ~exportieren…'),
                enabled: this.ready,
                action: () => this.worker.postMessage({ op: 'read', name: 'MAIN.PAS' }),
            },
            {},
        ];
    }
}
