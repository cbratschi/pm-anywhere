'use strict';

/**
 * Shows compiler setup on the desktop task button without changing VP2's screen.
 * @param {string} name Last completed unit reported by VPC.
 * @param {number} count Number of units built in this session.
 * @param {number} seconds Elapsed time since the synchronous compiler call.
 */
function showIDEProgress(name, count, seconds) {
    const stage = name ? count + ' · ' + name : local('Compiling', 'Kompilieren');

    notifyDesktop('title', { title: 'VP · ' + seconds + ' s · ' + stage, compiling: true });
}

/**
 * Shares the 80-column grid and keyboard focus across terminal sessions.
 * Only ordinary VIO programs have a host scrollback bar.
 */
class VIOWindow {
    /** Uses this session's own terminal surface. */
    constructor() {
        this.screen = el('vio');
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
        const cell = (client.clientWidth - (this.bar?.clientWidth || 0)) / vioColumns;
        //reserve exactly 25 rows and measure the active browser's monospace face
        const probeSize = 16; // CSS pixels when measuring the browser's monospace font.
        const textHeight = 0.88; // Reserve leading between adjacent rows.

        this.screen.style.fontSize = probeSize + 'px';

        const advance = this.screen.getBoundingClientRect().width / vioColumns;

        this.screen.style.fontSize =
            Math.min(row * textHeight, (probeSize * cell) / advance) + 'px';
        this.screen.style.height = row * vioRows + 'px';
        this.screen.style.lineHeight = row + 'px';
    }

    /**
     * Restores keyboard input to the terminal.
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
}

/** Runs an installed VIO application in the session's own offline engine. */
class InstalledTerminal extends VIOWindow {
    /** Starts the selected guest with a new set of handles and permissions. */
    start(selection) {
        this.queue = [];
        this.title = selection.title;
        this.prompt = selection.mode === 'prompt';
        this.bar = document.createElement('canvas');
        this.bar.id = 'terminalBar';

        client.append(this.bar);

        el('empty').hidden = true;
        el('menus').hidden = true;
        el('toolbar').hidden = true;
        frame.hidden = false;
        this.screen.hidden = false;

        this.observer = new ResizeObserver(() => this.fit());

        this.observer.observe(client);
        bindVIOMouse(this.screen, (input) => this.submit(input));
        this.advance('loadInstalled', selection);
    }

    /** Maps one browser key to an OS/2 terminal input. */
    key(event) {
        this.submit(vioKey(event));
    }

    /** Keeps mouse and keyboard input ordered over cooperative yields. */
    submit(input) {
        if (!input || this.closed || this.waiting) {
            return;
        }

        if (this.busy) {
            if (this.queue.length < vioQueueLimit) {
                this.queue.push(input);
            }

            return;
        }

        if (input.op === 'mouse') {
            this.advance('vio-mouse', input.x, input.y, input.buttons);
        } else {
            this.advance('vio-key', input.key, input.mods);
        }
    }

    /** Paints each completed turn. Only a normal exit can replace shared C:. */
    advance(...args) {
        if (this.closed) {
            return;
        }

        clearTimeout(this.timer);

        this.paint(pmAction(...args));
    }

    /** Continues a synchronous command after its PM frame has closed. */
    commandResult(view) {
        if (this.waiting && !this.closed) {
            this.waiting = false;

            this.paint(view);
            this.focus();
        }
    }

    /** Presents one terminal turn, suspending input while a PM program owns the command. */
    paint(view) {
        if (typeof view === 'string') {
            notifyDesktop('error', { message: view });

            return;
        }

        const firstExitCode = 0; // A live guest reports a negative status.

        if (view.code >= firstExitCode) {
            this.close(true);

            return;
        }

        this.busy = view.busy;
        guest = { title: view.title || this.title };
        this.bar.style.width = view.barWidth + 'px';

        paintVIO(this.screen, view.runs);

        if (!this.history) {
            this.history = bindVIOHistory(this.screen, this.bar, (...values) =>
                pmAction('vio-scroll', ...values),
            );

            this.fit();
            notifyDesktop('present');
            this.focus();
        }

        if (guest.title !== this.lastTitle) {
            this.lastTitle = guest.title;

            drawCaption();
            notifyDesktop('title', { title: guest.title });
        }

        this.history.refresh();

        if (view.help) {
            notifyDesktop('terminalHelp', { book: view.help });
        }

        if (view.foreground) {
            this.waiting = true;

            notifyDesktop('commandProgram', { name: view.foreground });
        } else if (this.busy) {
            this.timer = setTimeout(() => this.advance('resume'), view.workerDelay);
        } else if (this.queue.length) {
            this.submit(this.queue.shift());
        } else if (view.workerDelay > 0) {
            this.timer = setTimeout(() => this.advance('workerWake'), view.workerDelay);
        }
    }

    /** A forced close cannot create a completed guest checkpoint. */
    close(completed = false) {
        this.closed = true;

        clearTimeout(this.timer);
        this.observer.disconnect();
        this.history?.close();
        notifyDesktop('close', { discard: !completed });
    }
}

// One VP2 process lives in the compiler worker for the lifetime of this frame.
// The host paints its original VIO cells and forwards keyboard scan codes.
/**
 * Owns a single Virtual Pascal IDE worker and its VIO screen.
 */
class VPWindow extends VIOWindow {
    /**
     * Connects the VIO surface to a dedicated compiler worker.
     */
    constructor() {
        super();

        this.worker = pmCompiler('playground/compiler.js', true);
        this.worker.onmessage = (event) => this.receive(event.data);
        this.worker.onerror = (event) =>
            this.fail(
                event.message ||
                    local('Compiler worker failed', 'Compiler konnte nicht gestartet werden'),
            );
        this.pending = false;
        this.queue = [];
        this.ready = false;
        this.build = new VPBuildProgress(showIDEProgress);

        bindVIOMouse(this.screen, (input) => this.submit(input));
    }

    /**
     * Starts VP with the selected toolkit and example source.
     * @param {Uint8Array} pack Original distribution or a private compiler kit.
     * @param {boolean} cachedCompiler Require the active PMApp recipe for automatic reuse.
     */
    async start(pack, cachedCompiler = false) {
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

        this.worker.postMessage({ op: 'ide', pack, cachedCompiler, source, runtime, cpuModule }, [
            pack.buffer,
        ]);
    }

    /**
     * Reports an IDE worker failure to the session.
     * @param {string} reason Worker diagnostic or failed startup message.
     */
    fail(reason) {
        clearTimeout(this.timer);
        this.build.stop();
        this.worker.terminate();

        const retry = this.ready
            ? ''
            : local('\nChoose VP IDE to retry.', '\nZum Wiederholen VP IDE wählen.');

        notifyDesktop('error', { message: 'VP2.EXE · ' + reason + retry });
    }

    /**
     * Ends the worker and closes its frame.
     */
    close() {
        clearTimeout(this.timer);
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
     * Sends one input at a time. A synchronous compiler call can then discard
     * queued keystrokes before they reach the next dialog or the source file.
     * @param {object} input Keyboard or mouse message for the guest.
     */
    submit(input) {
        if (!input || !this.ready || this.build.active) {
            return;
        }

        if (this.pending) {
            if (this.queue.length < vioQueueLimit) {
                this.queue.push(input);
            }

            return;
        }

        clearTimeout(this.timer);

        this.pending = true;

        this.worker.postMessage(input);
    }

    /**
     * Applies a worker response to the terminal and command state.
     * @param {object|string} data Worker event, guest view or error message.
     */
    receive(data) {
        if (data.unit) {
            this.build.update(data.unit, data.completed);

            return;
        }

        if (data.progress) {
            this.queue.length = 0;

            paintVIO(this.screen, data.runs);
            this.screen.setAttribute('aria-busy', 'true');
            this.build.update();

            return;
        }

        if (this.build.stop()) {
            this.screen.removeAttribute('aria-busy');
            notifyDesktop('title', { title: guest.title, compiling: false });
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
            this.pending = false;

            if (this.queue.length) {
                this.submit(this.queue.shift());
            }
        }

        if (!this.pending && data.workerDelay > 0) {
            this.timer = setTimeout(() => this.submit({ op: 'timer' }), data.workerDelay);
        }
    }

    /**
     * Saves a copy of the current Pascal source.
     */
    exportSource(text) {
        downloadDocument('MAIN.PAS', text, 'text/plain;charset=utf-8');
    }

    /**
     * Provides host commands for the active IDE session.
     */
    actions() {
        return [
            {
                label: local('~Run EXE', 'EXE ~starten'),
                enabled: this.ready && !this.pending,
                action: () => this.worker.postMessage({ op: 'read', name: 'MAIN.EXE' }),
            },
            {
                label: local('~Export saved MAIN.PAS…', 'Gespeicherte MAIN.PAS ~exportieren…'),
                enabled: this.ready && !this.pending,
                action: () => this.worker.postMessage({ op: 'read', name: 'MAIN.PAS' }),
            },
            {},
        ];
    }
}
