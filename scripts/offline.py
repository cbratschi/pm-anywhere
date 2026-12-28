"""Build a file-URL desktop using the same HTML, scripts and Wasm as the HTTP host."""

import base64
import json
import subprocess
import tempfile
import zipfile
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
OPTIONAL_DOWNLOADS = (
    'https://archive.org/cors/hobbes-archive-2020-02/os2/util/benchmark/sysb095d.zip',
    'https://archive.org/cors/hobbes-archive-2020-02/os2/games/action/doom/dmos219s.zip',
    'https://cbratschi.github.io/pm-anywhere/downloads/pmvos2e_323.exe',
)
DEMOS = {
    'bitmapViewer': ['bitmap-viewer/bitmap.zip', 'bitmap-viewer/spiral.bmp', 'bitmap-viewer/julia.bmp'],
    'fileBrowser': ['file-browser/fbrowser.zip', 'file-browser/notes.txt', 'file-browser/hello.xml'],
    'editor': ['launcher/edp101b2.zip'],
    'mixomat': ['launcher/mixom200.zip'],
    'sysbench': ['launcher/sysb095d.zip'],
}


def offline_page(path, prefix=None):
    """Restrict networking in file mode and load the data before application scripts."""
    page = path.read_text(encoding='utf-8')
    policy = (
        "default-src 'none'; script-src 'self' file: 'wasm-unsafe-eval'; "
        "style-src 'self' file: 'unsafe-inline'; img-src 'self' file: data:; "
        "connect-src 'none'; worker-src blob:; frame-src 'self' about:; "
        "base-uri 'none'; form-action 'none'"
    )
    # Only an explicit host shortcut can contact these archive URLs.
    # Guest sessions, the playground and its compiler keep the offline policy.
    if prefix == '':
        connection = page.split('connect-src ', 1)[1].split(';', 1)[0]
        mirrors = ' '.join(OPTIONAL_DOWNLOADS)

        if connection != "'self' " + mirrors:
            raise ValueError('Unexpected optional download URL')

        policy = policy.replace("connect-src 'none'", f'connect-src {mirrors}')

    start = page.index("default-src 'none'")
    end = page.index('"', start)
    page = page[:start] + policy + page[end:]

    if prefix is not None:
        tag = f'<script src="{prefix}offline-data.js"></script>'
        page = page.replace('</head>', f'    {tag}\n    </head>', 1)

    return page


def offline_files(inputs, output):
    """Create two entry points and a single data file from an explicit input map."""
    session = offline_page(inputs['session.html'])
    preview = session.replace('src="', 'src="../').replace('href="', 'href="../')
    scripts = ('vendor/wasm_exec.js', 'vendor/cpu.js', 'wasm.js', 'playground/compiler.js')
    worker = '\n;\n'.join(inputs[name].read_text(encoding='utf-8') for name in scripts)
    processor_scripts = ('vendor/cpu.js', 'processors.js', 'cpu-worker.js')
    processor = '\n;\n'.join(inputs[name].read_text(encoding='utf-8') for name in processor_scripts)
    unpack_scripts = ('vendor/wasm_exec.js', 'wasm.js', 'unpack.js')
    unpack = '\n;\n'.join(inputs[name].read_text(encoding='utf-8') for name in unpack_scripts)
    assets = {}
    result = {}

    for name, path in inputs.items():
        if name in ('index.html', 'playground/index.html'):
            prefix = '../' if name.startswith('playground/') else ''
            page = offline_page(path, prefix)
            dest = output / name
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_text(page, encoding='utf-8', newline='\n')
            result[name] = dest
        elif name.startswith('source/') or (name.startswith('vendor/') and name.endswith('.txt')):
            result[name] = path
        elif name == 'pascal/vp21b279.zip':
            assets[name] = base64.b64encode(path.read_bytes()).decode('ascii')

            result[name] = path
        elif name.endswith('.wasm') or (
            name.startswith(('demos/', 'local/')) and not name.endswith('.png')
        ):
            assets[name] = base64.b64encode(path.read_bytes()).decode('ascii')
        elif name not in ('session.html', 'playground/compiler.js', 'cpu-worker.js', 'unpack.js'):
            result[name] = path

    ide = False

    if 'local/vp' in inputs:
        with zipfile.ZipFile(inputs['local/vp']) as kit:
            ide = 'VP2.EXE' in kit.namelist()

    bundle = {
        'session': session,
        'preview': preview,
        'worker': worker,
        'processor': processor,
        'unpack': unpack,
        'files': assets,
        'ide': ide,
    }
    script = 'globalThis.pmOffline = ' + json.dumps(bundle, separators=(',', ':')) + ';\n'
    result['offline-data.js'] = output / 'offline-data.js'
    result['offline-data.js'].write_text(script, encoding='utf-8', newline='\n')

    return result


def private_files(web, temp):
    """Add installed local demos only for an explicitly requested private desktop."""
    from package import STATIC

    files = {name: web / name for name in STATIC}
    files['demos/index.json'] = web / 'demos/index.json'
    demos = json.loads(files['demos/index.json'].read_text(encoding='utf-8'))

    for program, resources in DEMOS.items():
        if demos.get(program):
            for name in [*resources, f'launcher/{program}.png']:
                files['demos/' + name] = web / 'demos' / name

    kit = ROOT / 'apps/vp21-local.zip'

    if kit.is_file():
        files['local/vp'] = kit

    if demos.get('bitmapViewer') and (ROOT / 'apps/pmvos2e_323.exe').is_file():
        subprocess.run(
            ['go', 'run', './cmd/packweb', '-private-trial', str(temp)], cwd=ROOT, check=True,
        )
        files['local/pmview'] = temp / 'pmview'
        files['local/pmview.tip'] = temp / 'pmview.tip'
        files['local/pmview.hlp'] = temp / 'pmview.hlp'
        files['demos/launcher/pmview.png'] = temp / 'pmview.png'

    return files


def main():
    """Build a private desktop outside the release archive and website directories."""
    private = ROOT / 'release/private'
    private.mkdir(parents=True, exist_ok=True)
    archive = private / 'PM-Anywhere-Offline-Private.zip'

    with tempfile.TemporaryDirectory() as temp:
        build = Path(temp)
        files = offline_files(private_files(ROOT / 'web', build), build)

        with zipfile.ZipFile(archive, 'w', zipfile.ZIP_DEFLATED) as target:
            for key, path in files.items():
                target.write(path, key)

    print(archive)


if __name__ == '__main__':
    main()
