/**
 * @file Checks JavaScript and TypeScript layout with nested clauses and comments.
 */
'use strict';

const assert = require('node:assert/strict');
const test = require('node:test');
const { formatWeb } = require('./format-web.cjs');

for (const ext of ['js', 'ts']) {
    test('format nested switches and guards in ' + ext, async () => {
        const path = 'web/example.' + ext;
        const type = ext === 'ts' ? ': number' : '';
        const input = [
            'function demo(n' + type + ') {',
            '',
            'const a=1;',
            '',
            'const b=2; if (n<a) return;',
            '// keep with the switch',
            'switch(n){case 1: switch(b){case 2: break; default: return;} break;',
            'case 3:default: return `case 1:  ok`;} }',
        ].join('\n');
        const out = await formatWeb(input, path);

        assert.match(out, /\{\n    const a = 1;\n    const b = 2;\n\n    if/);
        assert.match(out, /\{\n        return;\n    \}\n\n    \/\/ keep/);
        assert.match(
            out,
            /switch \(n\) \{\n        case 1:\n            switch \(b\) \{\n                case 2:\n                    break;\n\n                default:/,
        );
        assert.match(out, /case 3:\n\n        default:\n            return `case 1:  ok`;/);
        assert.equal(await formatWeb(out, path), out);
    });
}

test('separate guards and retain their comments', async () => {
    const input = 'function f(){ read();\n// skip empty\nif (!value) return; save(); }';
    const out = await formatWeb(input, 'web/example.js');

    assert.match(out, /read\(\);\n\n    \/\/ skip empty\n    if/);
    assert.match(out, /\}\n\n    save\(\);/);
});

test('uses single quotes for JavaScript literals', async () => {
    const source = 'const version = "Warp 4";';
    const formatted = await formatWeb(source, 'web/example.js');

    assert.equal(formatted, `const version = 'Warp 4';\n`);
});
