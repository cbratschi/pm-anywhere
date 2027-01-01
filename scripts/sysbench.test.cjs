/**
 * @file Checks result validation, row matching and CSV output without a guest.
 */
'use strict';

const assert = require('node:assert/strict');
const test = require('node:test');

const { scores, compare } = require('./sysbench.cjs');

/**
 * Builds a small synthetic tree with the same group sizes as the guest.
 * Identical labels in different groups and units must stay distinct.
 * @returns {{title: string, seconds: number, rows: string[]}} One expanded run.
 */
function fixture() {
    const groups = [
        ['Graphics', 8],
        ['CPU integer', 4],
        ['CPU float', 3],
        ['Direct Interface to video extensions - DIVE', 3],
        ['File I/O - Drive C: local', 40],
        ['Memory', 27],
        ['Simultaneous Disk I/O', 2],
        ['Disk I/O disk 39-1: first', 7],
        ['Disk I/O disk 39-2: second', 7],
        ['CD-ROM I/O disk 39-1: virtual', 4],
    ];
    const rows = [];

    for (const [label, size] of groups) {
        rows.push(' ' + label + ' ');

        for (let i = 0; i < size; i++) {
            rows.push('Item ' + i + '   :    ' + i + '.000   points');
        }

        rows.push('────', 'Total   :    8.000    marks', '  ¯¯¯¯ ');
    }

    rows[1] = 'Image "red, green"  :    0.000    pixels';
    rows[rows.length - 5] = 'Outer sectors rate   :  6313.000    Kilobytes/second (~42.1X)';

    return { title: 'SysBench 0.9.5d - Ready', seconds: 15, rows };
}

/**
 * Checks label alignment and correct CSV output for quoted labels and zero scores.
 */
function checkRowMatching() {
    const native = fixture();
    const offline = fixture();
    const rows = offline.rows;

    [rows[1], rows[3]] = [rows[3], rows[1]];
    rows[1] = 'Item    2 :  1.000   points';
    rows[rows.length - 5] = 'Outer sectors rate :  7000.000   Kilobytes/second (~46.7X)';

    const lines = compare(native, offline).trimEnd().split('\n');

    assert.equal(scores(native.rows).size, 115);
    assert.equal(lines.length, 116);
    assert.equal(
        lines[1],
        '"PM Graphics","Image ""red, green""","pixels",0.000,0.000,,unspecified',
    );
    assert.equal(lines[3], '"PM Graphics","Item 2","points",2.000,1.000,50.000,unspecified');
    assert.match(lines.at(-3), /"Kilobytes\/second",6313\.000,7000\.000,/);
}

/**
 * Exercises incomplete groups and invalid numbers even when the title reports Ready.
 */
function checkMissingScores() {
    const { rows } = fixture();

    assert.throws(() => scores(rows.slice(0, -2)), /Missing total/);
    assert.throws(() => scores(rows.slice(0, -8)), /Missing groups/);

    const missing = rows.slice();

    missing.splice(1, 1);
    assert.throws(() => scores(missing), /Incomplete group/);

    rows[1] = rows[2];

    assert.throws(() => scores(rows), /Duplicate result/);

    for (const value of ['NaN', 'Infinity', '--.---', '9'.repeat(400) + '.000']) {
        rows[1] = 'Item 0  :  ' + value + '   points';

        assert.throws(() => scores(rows), /Invalid result/);
    }

    rows[1] = 'Unable to run SBCPUSE.RUN';

    assert.throws(() => scores(rows), /Invalid result/);

    rows[0] = 'Memory';

    assert.throws(() => scores(rows), /Unexpected group/);
}

/**
 * Uses the disk rows produced when the helper reaches the last cylinder
 * before its timer expires. A positive rate and an idle CPU remain valid.
 */
function checkDiskFailures() {
    const { rows } = fixture();
    const group = rows.findIndex((row) => row.trim() === 'Simultaneous Disk I/O');
    const first = group + 1;
    const second = first + 1;
    const total = rows.findIndex((row, index) => index > group && row.startsWith('Total'));
    const lastMeasurement = rows.findLastIndex((row) => row.startsWith('Item '));

    rows[first] = 'Disk 39-1:  1024 MB   :       23.633    Megabytes/second';
    rows[second] = 'Disk 39-2:  1024 MB   :       23.633    Megabytes/second';
    rows[total] = 'Total                 :       47.266    Simultaneous I/O-marks';
    rows[lastMeasurement] = 'CD-ROM use CPU load   :        0.000    percent';

    const valid = { ...fixture(), rows };

    assert.doesNotThrow(() => compare(valid, valid));

    for (const index of [first, second, total]) {
        const failed = { ...valid, rows: rows.slice() };

        failed.rows[index] = rows[index].replace(/\d+\.\d+/, '0.000');

        assert.throws(() => scores(failed.rows), /Invalid simultaneous disk/);
        assert.throws(() => compare(valid, failed), /Invalid simultaneous disk/);
        assert.throws(() => compare(failed, valid), /Invalid simultaneous disk/);
    }
}

/**
 * Rejects mismatched units, nonpositive durations and unfinished sessions.
 */
function checkInvalidPairs() {
    const native = fixture();
    const offline = fixture();

    offline.rows[2] = 'Item 1 :  1.000   milliseconds';

    assert.throws(() => compare(native, offline), /Missing browser result/);
    assert.throws(() => compare(native, { ...native, title: 'Running' }));
    assert.throws(() => compare({ ...native, seconds: 0 }, native), /Invalid run duration/);
}

/**
 * Verifies that a recorded mode survives export and cannot be silently
 * combined with the other setting or an older unmarked result.
 */
function checkMediaPacing() {
    const legacy = fixture();
    const unpaced = { ...legacy, mediaPacing: false };
    const paced = { ...legacy, mediaPacing: true };
    const invalid = { ...legacy, mediaPacing: 'false' };

    assert.match(compare(unpaced, unpaced), /,unpaced\n$/);
    assert.match(compare(paced, paced), /,paced\n$/);
    assert.throws(() => compare(unpaced, paced), /Incompatible virtual media/);
    assert.throws(() => compare(legacy, unpaced), /Incompatible virtual media/);
    assert.throws(() => compare(invalid, invalid), /Invalid virtual media/);
}

test('identify pacing and keep simulated device speeds separate', checkMediaPacing);
test('compare by group, name and unit while preserving zeroes and CSV fields', checkRowMatching);
test('reject incomplete or ambiguous measurements even at Ready', checkMissingScores);
test('reject failed disk measurements even at Ready', checkDiskFailures);
test('reject incompatible units, unfinished runs and missing durations', checkInvalidPairs);
