'use strict';

// Keep the editor and its worker within the guest source and build limits.
const sourceByteLimit = 256 * 1024;
const compileTimeoutMS = 7 * 60 * 1000;
const distribution = '../pascal/vp21b279.zip';
const preparation = new VPBuildProgress(showBuildProgress);

/** Finds a control in the playground by ID. */
const $ = (id) => document.getElementById(id);
const source = $('source'),
    example = $('example'),
    preview = $('preview');
/** Chooses a message in the current editor language. */
const text = (en, de) => ($('language').value === 'de' ? de : en);
const samples = new Map(),
    drafts = new Map();

let active = 'COAST',
    compiler,
    kit,
    cachedCompiler,
    built,
    installed,
    busy,
    viewReady;
let started, submitted, watchdog;

/**
 * Sends a message to the embedded PM preview.
 */
function tellPreview(message) {
    if (viewReady) {
        pmPost(preview.contentWindow, message);
    }
}

/**
 * Updates the editor's source position indicator.
 */
function locate() {
    const lines = source.value.slice(0, source.selectionStart).split('\n');

    $('position').textContent =
        'MAIN.PAS   ·   ' + lines.length + ' : ' + (lines.at(-1).length + 1);
}

/**
 * Keeps syntax highlighting aligned with the editing surface.
 */
function syncScroll() {
    $('highlight').scrollTop = $('numbers').scrollTop = source.scrollTop;
    $('highlight').scrollLeft = source.scrollLeft;
}

// Render the syntax layer with text nodes. Source strings are never HTML.
/**
 * Highlights Pascal source while preserving the editable text.
 */
function paint() {
    const s = source.value;
    const tokens =
        /\{[^}]*\}|\(\*[\s\S]*?\*\)|\/\/[^\n]*|'(?:''|[^'\n])*'|\$[\da-f]+|\b\d+\b|\b(?:program|uses|type|const|var|object|virtual|function|procedure|if|then|else|for|to|do|while|repeat|until|begin|end|or|and|div|mod|not|array|of|nil|true|false|shl|shr)\b/gi;
    const layer = document.createDocumentFragment();

    let start = 0;

    for (const match of s.matchAll(tokens)) {
        layer.append(s.slice(start, match.index));

        const token = document.createElement('span');

        token.textContent = match[0];
        token.className = /^[{(/]/.test(match[0])
            ? 'comment'
            : match[0][0] === "'"
              ? 'literal'
              : /^[$\d]/.test(match[0])
                ? 'number'
                : 'key';

        layer.append(token);

        start = match.index + match[0].length;
    }

    layer.append(s.slice(start) + '\n');
    $('highlight').replaceChildren(layer);

    $('numbers').textContent =
        s
            .split('\n')
            .map((_, i) => i + 1)
            .join('\n') + '\n';

    syncScroll();
    locate();
}

/**
 * Retains both translations so a language change can update a live label.
 * @param {HTMLElement} item Text-only editor control.
 * @param {string} en English label.
 * @param {string} de German label.
 */
function setLabel(item, en, de) {
    item.dataset.en = en;
    item.dataset.de = de;
    item.textContent = text(en, de);
}

/**
 * Displays the current build status separately from Virtual Pascal's own output.
 * @param {string} en English message or language-independent build metrics.
 * @param {string} [de=en] German translation, if needed.
 * @param {boolean} [error=false] Highlight a failed operation.
 */
function status(en, de = en, error = false) {
    const item = $('status');

    setLabel(item, en, de);
    item.classList.toggle('error', error);
}

/**
 * Reports completed units without obscuring a running program or the source.
 * @param {string} name Last interface produced by the guest compiler.
 * @param {number} count Interfaces built in this pass.
 * @param {number} seconds Time since the build started.
 */
function showBuildProgress(name, count, seconds) {
    const detail = count + ' · ' + name + ' · ' + seconds + ' s';

    if (terminal.open) {
        $('note').textContent = name
            ? text('Building units · ', 'Units erstellen · ') + detail
            : text('Compiling MAIN.PAS · ', 'Kompiliere MAIN.PAS · ') + seconds + ' s';

        return;
    }

    status('Building units · ' + detail, 'Units erstellen · ' + detail);

    if (!built) {
        $('loading').textContent = $('status').textContent;
    }
}

/**
 * Handles compiler output and runs a successful build in the preview.
 */
function finish(result) {
    busy = false;

    clearTimeout(watchdog);

    $('run').disabled = !installed;
    $('original').disabled = !compiler;
    $('loading').textContent = '';
    $('log').textContent = result.log;
    $('log').scrollTop = $('log').scrollHeight;

    // An edit made during compilation supersedes this job, including its error line.
    if (source.value !== submitted) {
        status('Edited', 'Geändert');

        return;
    }

    if (result.code !== 0) {
        status('Build failed', 'Fehler', true);

        const error = /MAIN\.PAS\((\d+)\): Error/i.exec(result.log);

        if (error) {
            const line = Number(error[1]);

            setLabel($('goto'), 'Line ' + line, 'Zeile ' + line);

            $('goto').hidden = false;
            $('goto').onclick = () => {
                const lines = source.value.split('\n');
                const pos = lines.slice(0, line - 1).join('\n').length + (line > 1 ? 1 : 0);

                source.focus();
                source.setSelectionRange(pos, pos + (lines[line - 1] || '').length);

                source.scrollTop = Math.max(0, (line - 4) * 22);

                locate();
            };
        }

        return;
    }

    built = result.exe;
    $('download').disabled = false;

    status(
        (built.length / 1024).toFixed(1) +
            ' KiB · ' +
            ((performance.now() - started) / 1000).toFixed(2) +
            ' s',
    );
    tellPreview({ type: 'run', exe: built });
}

/**
 * Stops compilation and reports the failure.
 */
function abort(message) {
    preparation.stop();

    if (compiler) {
        compiler.onmessage = null;

        compiler.terminate();

        compiler = null;
    }

    finish({ code: -1, log: message });
}

/**
 * Handles preparation separately so it cannot replace an interactive preview.
 * @param {MessageEvent} event Worker response for the active tool.
 */
function receiveCompilerMessage({ data }) {
    if (data.unit) {
        preparation.update(data.unit, data.completed);

        return;
    }

    if (data.kit && (cachedCompiler || kit?.length > preparedKitBytes)) {
        kit = data.kit;
        cachedCompiler = false;

        void saveCompiler(distribution, kit);
    }

    if (!data.progress) {
        preparation.stop();
    }

    if (data.prepared === false) {
        if (terminal.open) {
            terminal.close();
        }

        idePending = false;

        abort(data.log);
        status('Compiler setup failed', 'Compilerstart fehlgeschlagen', true);

        return;
    }

    if (data.prepared) {
        clearTimeout(watchdog);

        if (busy) {
            status('Compiling MAIN.PAS…', 'Kompiliere MAIN.PAS…');

            if (!built) {
                $('loading').textContent = $('status').textContent;
            }

            watchCompiler();
        } else if (!terminal.open) {
            status('Compiler ready', 'Compiler bereit');
        }

        return;
    }

    if (terminal.open) {
        ideResult(data);
    } else {
        finish(data);
    }
}

/**
 * Connects the editor to an isolated compiler worker.
 */
function createCompiler() {
    compiler = pmCompiler('compiler.js');
    compiler.onmessage = receiveCompilerMessage;
    compiler.onerror = (e) => {
        if (terminal.open) {
            terminal.close();
        }

        idePending = false;

        abort(e.message || 'Compiler worker failed');
    };
}

// A direct #ide link opens VP2 without compiling the sample first.
/**
 * Starts a compiler session with the selected toolkit.
 */
function startTools() {
    if (location.hash !== '#ide') {
        if (built && active === 'COAST' && source.value === samples.get(active)) {
            createCompiler();
            watchCompiler();
            compiler.postMessage({ op: 'prepare', pack: kit, cachedCompiler });

            $('run').disabled = false;
            $('original').disabled = false;

            status('Preparing compiler…', 'Compiler wird vorbereitet…');

            return;
        }

        compile();

        return;
    }

    createCompiler();

    $('original').disabled = false;
    $('run').disabled = false;
    $('loading').textContent = '';

    startIDE(kit);
}

/**
 * Allows a productive six-minute toolkit build to finish on slower engines.
 * A queued source compile gets its own timeout after preparation.
 */
function watchCompiler() {
    clearTimeout(watchdog);

    watchdog = setTimeout(() => abort('VPC.EXE timed out'), compileTimeoutMS);
}

/**
 * Submits the current Pascal source for compilation.
 */
function compile() {
    if (busy || !installed || !viewReady) {
        return;
    }

    busy = true;
    $('original').disabled = true;
    $('run').disabled = $('goto').hidden = $('download').disabled = true;
    started = performance.now();
    submitted = source.value;

    status('Compiling…', 'Kompilieren…');

    if (!built) {
        $('loading').textContent = $('status').textContent;
    }

    $('log').textContent = 'VPC.EXE  MAIN.PAS';

    watchCompiler();

    const job = { source: submitted };

    if (!compiler) {
        createCompiler();

        job.pack = kit;
        job.cachedCompiler = cachedCompiler;
    }

    compiler.postMessage(job);
}

/**
 * Marks the source as changed and schedules a rebuild.
 */
function edited() {
    $('download').disabled = $('goto').hidden = true;

    if (!busy) {
        status('Edited', 'Geändert');
    }

    paint();
}

/**
 * Replaces the source shown in the editor.
 */
function show(value) {
    source.value = value;
    source.scrollTop = source.scrollLeft = 0;

    source.setSelectionRange(0, 0);
    edited();
}

/**
 * Downloads the supplied bytes under the selected filename.
 */
function save(data, name) {
    const link = document.createElement('a');

    link.href = URL.createObjectURL(new Blob([data], { type: 'application/octet-stream' }));
    link.download = name;

    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

/**
 * Applies the selected language to the editor or a newly inserted sample note.
 * @param {Document|HTMLElement} root Container with bilingual labels.
 */
function localize(root) {
    for (const item of root.querySelectorAll('[data-de]')) {
        item.dataset.en ??= item.textContent;
        item.textContent = text(item.dataset.en, item.dataset.de);
    }
}

/** Updates the editor and guest language without replacing compiler output. */
function changeLanguage() {
    document.documentElement.lang = $('language').value;

    terminalKeyboard.render();

    localize(document);

    if (busy && !built) {
        $('loading').textContent = $('status').textContent;
    }

    tellPreview({ type: 'language', language: $('language').value });
}

/**
 * Launches the shipped LX and shows the PMApp note until the first compilation.
 * The worker builds subsequent edits with the original compiler.
 */
function showAfterglow() {
    if (!viewReady || !built || location.hash === '#ide') {
        return;
    }

    $('loading').textContent = '';
    $('download').disabled = false;

    const note = $('afterglowNote').content.firstElementChild.cloneNode(true);

    localize(note);
    $('log').replaceChildren(note);

    tellPreview({ type: 'run', exe: built });
}

/**
 * Installs a local VP toolkit for the current playground.
 * @param {ArrayBuffer} pack Original distribution or prepared compiler kit.
 * @param {boolean} cached Require the active PMApp recipe for automatic reuse.
 */
function install(pack, cached = false) {
    kit = new Uint8Array(pack);
    cachedCompiler = cached;
    installed = true;
    $('manual').hidden = true;

    if (viewReady) {
        startTools();
    }
}

example.onchange = () => {
    drafts.set(active, source.value);

    active = example.value;

    show(drafts.get(active) ?? samples.get(active));

    if (busy) {
        abort('');
    }

    compile();
};
$('reset').onclick = () => {
    if (
        source.value !== samples.get(active) &&
        !confirm(text('Discard edits to this sample?', 'Änderungen verwerfen?'))
    ) {
        return;
    }

    show(samples.get(active));
    compile();
};
$('open').onclick = () => $('file').click();
/**
 * Reads a selected Pascal file and refreshes the editor.
 */
$('file').onchange = async (e) => {
    const file = e.target.files[0];

    e.target.value = '';

    if (!file) {
        return;
    }

    if (file.size > sourceByteLimit) {
        return status('File exceeds 256 KiB', 'Datei grösser als 256 KiB', true);
    }

    if (
        source.value !== samples.get(active) &&
        !confirm(text('Replace current edits?', 'Änderungen ersetzen?'))
    ) {
        return;
    }

    show(await file.text());
};
$('run').onclick = compile;
$('save').onclick = () => save(source.value, active + '.PAS');
$('download').onclick = () => save(built, active + '.EXE');
$('pack').onchange = async (e) => {
    const file = e.target.files[0];

    if (file && file.size <= preparedKitBytes) {
        install(await file.arrayBuffer());
    }
};
$('theme').onchange = () => tellPreview({ type: 'theme', theme: $('theme').value });
$('language').onchange = changeLanguage;
source.oninput = edited;
source.onscroll = syncScroll;
source.onselect = source.onkeyup = source.onclick = locate;

document.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
        e.preventDefault();
        compile();
    }
});
/**
 * Starts the preview only when its own frame reports that it is ready.
 */
window.addEventListener('message', (event) => {
    if (
        event.source !== preview.contentWindow ||
        event.origin !== window.origin ||
        event.data?.type !== 'ready'
    ) {
        return;
    }

    viewReady = true;

    showAfterglow();

    $('theme').onchange();
    changeLanguage();

    if (installed) {
        startTools();
    }
});

// VP2 and VPC use the worker's emulated CPU. Render only the guest's own
// character cells. A separate PM session runs the last linked MAIN.EXE.
const terminal = $('terminal'),
    screenText = $('vio');
const terminalKeyboard = new PMKeyboard(terminal, screenText);

let idePending = false;

const ideQueue = [];

/**
 * Sends an input message to the IDE worker.
 */
function ideMessage(data) {
    idePending = true;
    $('note').textContent = text('Working…', 'Bitte warten…');

    compiler.postMessage(data);
}

/**
 * Starts a terminal session with the original VP IDE.
 */
function startIDE(pack) {
    if (!compiler || busy || !installed) {
        return;
    }

    ideQueue.length = 0;

    terminal.showModal();
    screenText.replaceChildren();
    ideMessage({
        op: 'ide',
        source: source.value,
        pack: pack instanceof Uint8Array ? pack : undefined,
        cachedCompiler,
    });
}

/**
 * Returns from the terminal to the source editor.
 */
function leaveIDE() {
    ideQueue.length = 0;

    compiler.postMessage({ op: 'release' });
    terminal.close();
}

/**
 * Applies the latest IDE screen and process state.
 */
function ideResult(data) {
    if (data.progress) {
        ideQueue.length = 0;

        paintVIO(screenText, data.runs);
        screenText.setAttribute('aria-busy', 'true');
        preparation.update();

        return;
    }

    idePending = false;

    screenText.removeAttribute('aria-busy');

    if (typeof data === 'string' || data.log) {
        $('note').textContent = data.log || data;

        return;
    }

    if (data.saved !== undefined) {
        if (data.saved !== source.value) {
            show(data.saved);
        }

        $('note').textContent = text(
            'Saved MAIN.PAS to the playground editor.',
            'MAIN.PAS im Playground-Editor gespeichert.',
        );
    } else if (data.missing) {
        $('note').textContent = text(
            'Press F9 to build MAIN.EXE first.',
            'Zuerst mit F9 MAIN.EXE erstellen.',
        );
    } else if (data.exe || data.launch) {
        built = data.exe || data.launch;
        $('download').disabled = false;

        leaveIDE();
        status('MAIN.EXE · ' + (built.length / 1024).toFixed(1) + ' KiB');

        $('log').textContent = 'VP2.EXE · MAIN.EXE';

        tellPreview({ type: 'run', exe: built });
    } else if (data.code >= 0) {
        leaveIDE();
    } else {
        paintVIO(screenText, data.runs);

        $('note').textContent = text(
            'F2 copies MAIN.PAS back to the editor. Run EXE opens the last build and closes the IDE.',
            'F2 kopiert MAIN.PAS in den Editor. EXE starten öffnet den letzten Build und schliesst die IDE.',
        );
    }

    if (terminal.open) {
        screenText.focus();

        if (ideQueue.length) {
            ideMessage(ideQueue.shift());
        }
    }
}

/**
 * Sends a key and modifier mask to the IDE.
 */
function ideKey(key, mods = 0) {
    if (preparation.active || ideQueue.length >= vioQueueLimit) {
        return;
    }

    ideQueue.push({ op: 'key', key, mods });

    if (key === 'F2' && mods === 0) {
        ideQueue.push({ op: 'read', name: 'MAIN.PAS' });
    }

    if (!idePending) {
        ideMessage(ideQueue.shift());
    }
}

/**
 * Queues mouse events while the IDE processes input and ignores them during a build.
 * @param {{op: string, x: number, y: number, buttons: number}} input VIO cell and button mask.
 */
function ideMouse(input) {
    if (preparation.active || ideQueue.length >= vioQueueLimit) {
        return;
    }

    if (idePending) {
        ideQueue.push(input);
    } else {
        ideMessage(input);
    }
}

bindVIOMouse(screenText, ideMouse);

$('original').onclick = startIDE;
$('leave').onclick = () => {
    if (!idePending) {
        leaveIDE();
    }
};

terminalKeyboard.bindTerminal();

$('ideKeyboard').onclick = () => terminalKeyboard.toggle();
terminal.onclose = () => terminalKeyboard.toggle(false);
terminal.oncancel = (e) => e.preventDefault();

for (const button of terminal.querySelectorAll('[data-key]')) {
    button.onclick = () => ideKey(button.dataset.key);
}

$('runBuilt').onclick = () => {
    if (!idePending) {
        ideMessage({ op: 'read', name: 'MAIN.EXE' });
    }
};
terminal.onkeydown = (e) => {
    if (e.key === 'Tab' && e.target !== screenText) {
        return;
    }

    const input = vioKey(e);

    if (input) {
        ideKey(input.key, input.mods);
    }
};

/**
 * Initializes the playground and selects an available toolkit.
 */
async function start() {
    if (pmOpenDemo()) {
        return;
    }

    $('loading').textContent = 'OS/2 · WebAssembly';

    if (new URLSearchParams(location.search).get('lang') === 'de') {
        $('language').value = 'de';
    }

    pmSession(preview, '../session.html#preview');

    await Promise.all(
        Array.from(example.options, async ({ value }) => {
            const r = await pmRead('../demos/pascal/' + value + '.PAS');

            if (!r.ok) {
                throw Error(value + '.PAS');
            }

            samples.set(value, (await r.text()).replaceAll('\r\n', '\n'));
        }),
    );
    show(samples.get(active));

    source.readOnly = false;

    const direct = location.hash === '#ide';

    if (!direct) {
        const previewFile = await pmRead('../demos/pascal/COAST.EXE');

        if (previewFile.ok && active === 'COAST' && source.value === samples.get(active)) {
            built = new Uint8Array(await previewFile.arrayBuffer());

            showAfterglow();
        }
    }

    const manifest = await pmRead('../demos/index.json');
    const localKit = manifest.headers.get('X-PM-VP') === 'VP2';
    const response = localKit
        ? await pmRead('../local/vp', {
              method: direct ? 'POST' : 'GET',
              headers: { 'X-PM-Compiler': direct ? 'install' : 'VP2' },
          })
        : await readCompiler(distribution);

    if (response.ok) {
        install(
            await response.arrayBuffer(),
            !localKit && response.headers.has(compilerCacheHeader),
        );
    } else {
        $('manual').hidden = false;
        $('loading').textContent = '';
        $('log').textContent = text(
            'The VP files are missing. Extract the full demo or select a local compiler kit.',
            'Die VP-Dateien fehlen. Bitte die ganze Demo entpacken oder ein lokales Paket wählen.',
        );
    }
}

/**
 * Shows the original startup error alongside a localized failure message.
 * @param {unknown} error Rejection from the initial playground setup.
 */
function showStartupError(error) {
    $('loading').textContent = '';
    $('log').textContent = String(error);

    status('Startup failed', 'Start fehlgeschlagen', true);
}

start().catch(showStartupError);
