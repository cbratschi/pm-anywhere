"""Measure API demand with an isolated pm process per application workflow."""

import argparse
import collections
import json
import os
import pathlib
import subprocess
import sys
import zipfile


ROOT = pathlib.Path(__file__).resolve().parents[1]


def runtime_path():
    """Locate the packaged host or the checkout's native build."""
    name = 'PMAnywhere.exe' if os.name == 'nt' else 'pm'
    folder = ROOT / 'release' if (ROOT / 'go.mod').exists() else ROOT

    return folder / name


def scenario(value):
    """Parse one named sequence of decimal PM command IDs."""
    label, separator, sequence = value.partition('=')
    parts = sequence.split(',')

    if (not separator or not label or
            not all(item.isascii() and item.isdecimal() and len(item) <= 5
                    and int(item) <= 65535 for item in parts)):
        raise argparse.ArgumentTypeError('Use NAME=ID or NAME=ID,ID with decimal command IDs')

    return label, sequence


def probe(args, commands):
    """Collect a JSON report or retain a timeout or loader error as evidence."""
    command = [str(args.pm)]

    if args.pm.name.casefold() == 'pmanywhere.exe':
        command.append('-console')

    command.append('-audit')

    if args.member:
        command.extend(['-member', args.member])

    for path in args.files:
        command.extend(['-import', path])

    if commands is not None:
        command.append('-headless')

        if commands:
            command.extend(['-commands', commands])

    command.extend(['--', str(args.program.resolve())])

    try:
        process = subprocess.run(
            command, stdin=subprocess.DEVNULL, capture_output=True, timeout=args.timeout, check=False,
        )
    except subprocess.TimeoutExpired:
        return {'stage': 'timeout', 'failure': f'Exceeded {args.timeout} s'}
    except OSError as error:
        return {'stage': 'host', 'failure': str(error)}

    try:
        result = json.loads(process.stdout)
    except (ValueError, UnicodeError):
        detail = process.stderr.decode('utf-8', errors='replace').strip()[:512]

        return {'stage': 'host', 'failure': detail or f'Host exited with {process.returncode}'}

    if process.returncode and not result.get('failure'):
        result['failure'] = f'Process exited with {process.returncode}'

    return result


def summarize(runs):
    """Count unique import keys across runs, preserving the workflow for every failure."""
    catalog = {}
    reached = set()
    failed = {}
    lookups = set()
    resolved = set()
    invoked = set()

    for label, report in runs.items():
        if report.get('failure'):
            failed[label] = report['failure']

        for item in report.get('imports', []):
            catalog[item['key']] = item.get('name')

            if item['calls']:
                reached.add(item['key'])

        for item in report.get('dynamic', []):
            resolved.add(item['key'])

            if item['calls']:
                invoked.add(item['key'])

        for request in report.get('lookups', {}):
            if not request.endswith(' rc=0'):
                lookups.add(request)

    unmapped = {key for key, name in catalog.items() if not name}
    pending = unmapped - reached
    groups = collections.Counter(key.partition('.')[0] for key in pending)

    return {
        'static': len(catalog),
        'reached': len(reached),
        'unobserved': len(catalog) - len(reached),
        'reachedUnmapped': sorted(reached & unmapped),
        'otherUnmapped': sorted(pending),
        'otherUnmappedByModule': dict(sorted(groups.items())),
        'dynamicResolved': sorted(resolved),
        'dynamicReached': sorted(invoked),
        'lookupFailures': sorted(lookups),
        'failedRuns': failed,
    }


def show(runs, summary):
    """Print the measured work queue without extrapolating a compatibility score."""
    for label, report in runs.items():
        status = report.get('failure') or report.get('title') or report['stage']
        if report.get('waitingForKey') and not report.get('failure'):
            status = 'waiting for console input'

        last = report.get('lastAPI', '-')

        print(f"{label}: {status} (last API {last})")

    print(f"Reached {summary['reached']} of {summary['static']} distinct static host imports.")
    print('Reached without a mapping:', ', '.join(summary['reachedUnmapped']) or 'none')
    if summary['dynamicResolved']:
        print(f"Called {len(summary['dynamicReached'])} of "
              f"{len(summary['dynamicResolved'])} distinct late-bound system imports.")

    print('Failed dynamic lookups:', ', '.join(summary['lookupFailures']) or 'none')
    groups = summary['otherUnmappedByModule']
    detail = ', '.join(f'{key} {count}' for key, count in groups.items())

    print('Unmapped outside tested paths:', detail or 'none')
    print('An idle guest can be waiting for a PM message or keyboard input. Inspect the UI separately.')


def members(path):
    """Read only the central directory. Member names never become host paths."""
    if path.suffix.lower() in ('.exe', '.run'):
        return [None]

    if path.stat().st_size > 16 << 20:
        raise ValueError('Archive exceeds the 16 MiB input limit')

    with zipfile.ZipFile(path) as archive:
        names = [item.filename for item in archive.infolist()
                 if not item.is_dir() and item.filename.lower().endswith(('.exe', '.run'))]

    return sorted(names)


def inventory_entries(source):
    """Yield a stable display key, owning file, ZIP member and any scan failure."""
    if source.is_dir():
        paths = sorted(path for path in source.iterdir()
                       if path.suffix.lower() in ('.exe', '.run', '.zip') and
                       not path.is_symlink() and path.is_file())
    else:
        paths = [source]

    for path in paths:
        try:
            names = members(path)
        except (OSError, ValueError, zipfile.BadZipFile, NotImplementedError) as error:
            yield path.name, path, None, str(error)
            continue

        for name in names:
            label = path.name if name is None else path.name + '/' + name

            yield label, path, name, None


def inventory(args, parser):
    """Audit each executable independently, preserving missing imports by caller."""
    if args.member or args.files or args.scenario or args.run or args.expect:
        parser.error('Inventory only scans static imports. Use --companion for extra DLLs.')

    try:
        entries = list(inventory_entries(args.program))
    except OSError as error:
        parser.error(str(error))

    selected = {label for label, *_ in entries}

    if not entries:
        parser.error('No EXE or RUN files found in this folder or archive')

    if len(entries) != len(selected):
        parser.error('Duplicate inventory entry. Check the ZIP member names.')

    companions = collections.defaultdict(list)

    for item in args.companion:
        label, _, path = item.partition('=')

        if label not in selected or pathlib.Path(path).suffix.lower() != '.dll':
            parser.error('Use --companion PROGRAM=PATH.dll with an exact inventory key')

        companions[label].append(path)

    runs = {}
    missing = collections.defaultdict(list)
    total = 0

    for label, path, member, failure in entries:
        if failure:
            runs[label] = {'stage': 'load', 'failure': failure}
            continue

        job = argparse.Namespace(pm=args.pm, timeout=args.timeout, program=path,
                                 member=member, files=companions[label])
        result = probe(job, None)
        runs[label] = result

        for entry in result.get('imports', []):
            total += 1

            if not entry.get('name'):
                missing[entry['key']].append(label)

    summary = summarize(runs)
    summary.update(programs=len(runs), references=total, missingByImport=dict(sorted(missing.items())))

    if args.json:
        print(json.dumps({'summary': summary, 'runs': runs}, indent=2))
    else:
        for label, report in runs.items():
            if 'failure' in report:
                print(f"{label!r} failed with {report['failure']!r}")
            else:
                print(f"{label!r} has {report['static']} imports, {report['unmapped']} unmapped")

        print(f"{len(runs)} entries, {total} references, {summary['static']} distinct imports, "
              f"{len(missing)} unmapped, {len(summary['failedRuns'])} failed loads")

        for key, callers in summary['missingByImport'].items():
            print(f'{key!r} is required by {", ".join(map(repr, callers))}')

    return int(bool(missing or summary['failedRuns']))


def main():
    """Default to static analysis. Run guest code only when explicitly requested."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('program', type=pathlib.Path)
    parser.add_argument('--pm', type=pathlib.Path, default=runtime_path())
    parser.add_argument('--member', help='EXE or RUN member inside a ZIP')
    parser.add_argument('--import', dest='files', action='append', default=[])
    parser.add_argument('--inventory', action='store_true', help='audit EXE and RUN files in a folder or archive')
    parser.add_argument('--companion', action='append', default=[], metavar='PROGRAM=PATH.dll',
                        help='supply a local application DLL to one inventory entry')
    parser.add_argument('--run', action='store_true', help='also probe startup')
    parser.add_argument('--scenario', type=scenario, action='append', default=[])
    parser.add_argument('--expect', action='append', default=[], metavar='NAME=TEXT',
                        help='require the final guest title to contain TEXT, ignoring case')
    parser.add_argument('--timeout', type=int, default=60, help='seconds per process')
    parser.add_argument('--json', action='store_true', help='include every raw observation')
    args = parser.parse_args()

    if args.timeout <= 0:
        parser.error('Timeout must be positive')

    if args.inventory:
        return inventory(args, parser)

    if args.companion:
        parser.error('Use --companion with --inventory or --import for one program')

    plan = {'imports': None}

    if args.run or args.scenario:
        plan['startup'] = ''

    for label, commands in args.scenario:
        if label in plan:
            parser.error(f'Duplicate or reserved scenario name {label!r}')

        plan[label] = commands

    expected = {}

    for item in args.expect:
        label, _, title = item.partition('=')

        if not title or label not in plan or label == 'imports' or label in expected:
            parser.error('Use one --expect NAME=TEXT per startup or named scenario')

        expected[label] = title

    runs = {label: probe(args, commands) for label, commands in plan.items()}

    for label, title in expected.items():
        result = runs[label]
        observed = result.get('title', '')

        if title.casefold() not in observed.casefold():
            result.setdefault('failure', f'Expected title containing {title!r}, got {observed!r}')

    summary = summarize(runs)

    if args.json:
        print(json.dumps({'summary': summary, 'runs': runs}, indent=2))
    else:
        show(runs, summary)

    return int(bool(summary['failedRuns']))


if __name__ == '__main__':
    sys.exit(main())
