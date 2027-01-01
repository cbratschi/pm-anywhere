"""Regression tests for the independent application probes and their summary."""

import contextlib
import io
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest
import zipfile
from unittest import mock

import assess


class AssessmentTests(unittest.TestCase):
    """Run the scenario planner without an OS/2 guest or CPU dependency."""

    @mock.patch('assess.subprocess.run')
    def test_inventory(self, run):
        """Inspect EXE and RUN imports without a CPU, extraction or DLL search."""
        report = {
            'stage': 'static',
            'imports': [
                {'key': 'PMWIN.920', 'name': 'WinSendMsg', 'calls': 0},
                {'key': 'MISSING.1', 'calls': 0},
            ],
            'static': 2,
            'unmapped': 1,
        }
        run.return_value = subprocess.CompletedProcess([], 0, json.dumps(report).encode())

        with tempfile.TemporaryDirectory() as folder:
            root = pathlib.Path(folder)
            archive = root / 'a.zip'

            with zipfile.ZipFile(archive, 'w') as bundle:
                bundle.writestr('SDK/Tool.Exe', b'one')
                bundle.writestr('Other.EXE', b'two')
                bundle.writestr('helper.Run', b'three')
                bundle.writestr('X.DLL', b'unused')

            (root / 'b.exe').write_bytes(b'standalone')
            (root / 'c.zip').write_bytes(b'corrupt')
            (root / 'd.run').write_bytes(b'helper')

            args = [
                'assess.py', '--inventory', folder, '--json',
                '--companion', 'a.zip/SDK/Tool.Exe=local/X.DLL',
            ]
            output = io.StringIO()

            with mock.patch.object(sys, 'argv', args), contextlib.redirect_stdout(output):
                self.assertEqual(assess.main(), 1)

            self.assertFalse((root / 'SDK').exists())

        summary = json.loads(output.getvalue())['summary']
        callers = [
            'a.zip/Other.EXE', 'a.zip/SDK/Tool.Exe', 'a.zip/helper.Run',
            'b.exe', 'd.run',
        ]

        self.assertEqual(run.call_count, 5)
        self.assertEqual(summary['references'], 10)
        self.assertEqual(summary['static'], 2)
        self.assertEqual(summary['missingByImport'], {'MISSING.1': callers})
        self.assertEqual(list(summary['failedRuns']), ['c.zip'])

        for index, call in enumerate(run.call_args_list):
            command = call.args[0]

            self.assertNotIn('-headless', command)
            self.assertIn('-audit', command)
            self.assertEqual('local/X.DLL' in command, index == 1)
            self.assertEqual(call.kwargs['stdin'], subprocess.DEVNULL)

    @mock.patch('assess.subprocess.run')
    def test_static_inventory_only(self, run):
        """Reject execution and misspelled companion keys before launching pm."""
        for option in (['--run'], ['--scenario', 'open=10'], ['--companion', 'typo=X.DLL']):
            args = ['assess.py', '--inventory', 'program.exe', *option]

            with mock.patch.object(sys, 'argv', args), contextlib.redirect_stderr(io.StringIO()):
                with self.assertRaises(SystemExit):
                    assess.main()

        run.assert_not_called()

    def test_late_bindings(self):
        """Separate resolved and invoked exports without inflating static coverage."""
        send = {'key': 'PMWIN.920', 'name': 'WinSendMsg', 'calls': 0}
        query = {'key': 'PMWIN.829', 'name': 'WinQuerySysValue', 'calls': 0}
        runs = {
            'static': {'imports': [send]},
            'load': {'dynamic': [query, send]},
            'invoke': {'dynamic': [{**send, 'calls': 3}]},
        }

        result = assess.summarize(runs)

        self.assertEqual(result['static'], 1)
        self.assertEqual(result['reached'], 0)
        self.assertEqual(result['unobserved'], 1)
        self.assertEqual(result['dynamicResolved'], ['PMWIN.829', 'PMWIN.920'])
        self.assertEqual(result['dynamicReached'], ['PMWIN.920'])

    def test_union(self):
        """Keep failed dispatches while counting each static import only once."""
        data = {
            'imports': [
                {'key': 'PMWIN.920', 'name': 'WinSendMsg', 'calls': 10},
                {'key': 'PMWIN.751', 'calls': 1},
                {'key': 'PMGPI.599', 'calls': 0},
            ],
            'lookups': {'DosLoadModule "test" rc=126': 1, 'DosLoadModule "ok" rc=0': 1},
        }
        result = assess.summarize({'open': data, 'save': data})

        self.assertEqual(result['static'], 3)
        self.assertEqual(result['reached'], 2)
        self.assertEqual(result['reachedUnmapped'], ['PMWIN.751'])
        self.assertEqual(result['otherUnmappedByModule'], {'PMGPI': 1})
        self.assertEqual(result['lookupFailures'], ['DosLoadModule "test" rc=126'])

    @mock.patch('assess.subprocess.run')
    def test_console_mode(self, run):
        """The combined Windows host must return its diagnostics to the caller."""
        success = 0

        run.return_value = subprocess.CompletedProcess([], success, b'{"stage":"static"}')

        for host, mode in [('PMAnywhere.exe', ['-console']), ('pm', [])]:
            args = ['assess.py', 'test.exe', '--pm', host, '--json']

            with mock.patch.object(sys, 'argv', args), contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(assess.main(), success)

            command = run.call_args.args[0]

            self.assertEqual(command[:command.index('--')], [host, *mode, '-audit'])

    @mock.patch('assess.subprocess.run')
    def test_static_default(self, run):
        """Inspect only unless the caller requests execution."""
        run.return_value = subprocess.CompletedProcess([], 0, b'{"stage":"static"}')
        output = io.StringIO()

        with mock.patch.object(sys, 'argv', ['assess.py', 'test.exe', '--json']):
            with contextlib.redirect_stdout(output):
                self.assertEqual(assess.main(), 0)

        self.assertNotIn('-headless', run.call_args.args[0])
        self.assertEqual(list(json.loads(output.getvalue())['runs']), ['imports'])

    @mock.patch('assess.subprocess.run')
    def test_failures_are_independent(self, run):
        """Continue after a timeout and flag idle runs with a wrong title."""
        args = [
            'assess.py', 'test.exe', '--json', '--scenario', 'first=100',
            '--scenario', 'second=200,201', '--expect', 'second=Settings',
        ]
        output = io.StringIO()
        idle = subprocess.CompletedProcess([], 0, b'{"stage":"idle","title":"Main"}')
        run.side_effect = [idle, idle, subprocess.TimeoutExpired('pm', 60), idle]

        with mock.patch.object(sys, 'argv', args):
            with contextlib.redirect_stdout(output):
                self.assertEqual(assess.main(), 1)

        failures = json.loads(output.getvalue())['summary']['failedRuns']

        self.assertEqual(run.call_count, 4)
        self.assertIn('Exceeded', failures['first'])
        self.assertIn('Settings', failures['second'])
        self.assertIn('200,201', run.call_args.args[0])


if __name__ == '__main__':
    unittest.main()
