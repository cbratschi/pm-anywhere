'use strict';

const assert = require('node:assert/strict');

/**
 * Exercises the real desktop indicators and bounded response reader in the
 * browser without requesting a third-party program or touching the guest.
 * @returns {Promise<object>} Two launch handles for later cleanup.
 */
async function beginTransfers() {
    const quick = new LaunchProgress('Cached');
    const known = new LaunchProgress('First');
    const unknown = new LaunchProgress('Second');
    const response = new Response(new Uint8Array([1, 2]));

    quick.finish();
    unknown.update('downloading', 2048);

    //a truncated response must never look like a completed download
    await readArchive(response, 4, known);

    return { known, unknown };
}

/**
 * Checks simultaneous transfers, language changes, accessible progress,
 * cleanup and the absence of a progress flash on an immediate cache hit.
 * @param {import('playwright').Page} page Idle PM Anywhere desktop.
 */
async function checkProgress(page) {
    const jobs = await page.evaluateHandle(beginTransfers);
    const panels = page.locator('#launches section');
    const first = panels.filter({ hasText: 'First' });
    const second = panels.filter({ hasText: 'Second' });

    try {
        await first.waitFor();
        await second.waitFor();
        assert.equal(await panels.count(), 2);
        assert.match(await first.innerText(), /50%/);
        assert.match(await second.innerText(), /2 KiB/);

        const bar = first.getByRole('progressbar', { name: 'First · Downloading' });

        assert.equal(await bar.evaluate((element) => element.position), 0.5);
        assert.equal(await second.locator('progress').getAttribute('value'), null);

        await page.locator('#languageButton').click();
        await page.locator('#languageList-de').click();
        assert.equal(await first.getByRole('status').innerText(), 'First · Herunterladen');

        await jobs.evaluate(({ known }) => known.finish());
        assert.equal(await panels.count(), 1);

        await jobs.evaluate(({ unknown }) => unknown.update('verifying'));
        assert.equal(await second.getByRole('status').innerText(), 'Second · Prüfen');
        assert.doesNotMatch(await second.innerText(), /KiB/);
    } finally {
        await jobs.evaluate(({ known, unknown }) => {
            known.finish();
            unknown.finish();
        });
        await jobs.dispose();
        await page.locator('#languageButton').click();
        await page.locator('#languageList-en').click();
    }

    assert.equal(await panels.count(), 0);
}

module.exports = { checkProgress };
