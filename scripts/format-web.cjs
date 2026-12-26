'use strict';

const fs = require('node:fs/promises');
const path = require('node:path');
const prettier = require('prettier');
const { parsers } = require('prettier/plugins/babel');

const root = path.resolve(__dirname, '..');
const flow = /^(If|For|ForIn|ForOf|While|DoWhile|Try|Switch)Statement$/;

// Only traverse syntax nodes. Literal text, comments and type metadata are
// never scanned for patterns that happen to look like control statements.
/**
 * Visits every syntax node without scanning strings or comments.
 * @param {object} node Root of the parsed program.
 * @param {(node: object) => void} visit Callback invoked before walking child nodes.
 */
function walk(node, visit) {
    if (!node?.type) {
        return;
    }

    visit(node);

    for (const value of Object.values(node)) {
        if (Array.isArray(value)) {
            for (const child of value) {
                walk(child, visit);
            }
        } else if (value?.type) {
            walk(value, visit);
        }
    }
}

// Insert outer braces without rebuilding expressions or changing else binding.
/**
 * Adds braces around single-statement bodies without changing else binding.
 * @param {string} code Formatted source text.
 * @param {object} tree Syntax tree with offsets into the source.
 * @returns {string} Source with explicit bodies.
 */
function expandBodies(code, tree) {
    const edits = [];

    /**
     * Wraps a single statement in braces while preserving its source text.
     */
    function wrap(body) {
        if (!body || body.type === 'BlockStatement' || body.type === 'EmptyStatement') {
            return;
        }

        edits.push([body.start, '{\n'], [body.end, '\n}']);
    }

    walk(tree.program, (node) => {
        if (node.type === 'IfStatement') {
            wrap(node.consequent);

            if (node.alternate?.type !== 'IfStatement') {
                wrap(node.alternate);
            }
        } else if (/^(For|ForIn|ForOf|While|DoWhile)Statement$/.test(node.type)) {
            wrap(node.body);
        }
    });

    for (const [at, text] of edits.sort((a, b) => b[0] - a[0])) {
        code = code.slice(0, at) + text + code.slice(at);
    }

    return code;
}

/**
 * Classifies adjacent declarations and assignments for vertical spacing.
 * @param {object} node A statement in a block.
 * @returns {string} Declaration kind, assignment or an empty string.
 */
function group(node) {
    if (node.type === 'VariableDeclaration') {
        return node.kind;
    }

    if (node.expression?.type === 'AssignmentExpression') {
        return 'assignment';
    }

    return '';
}

// Edit whitespace between statements only. Attach leading standalone comments
// to the following step, keeping trailing comments with their statement.
/**
 * Separates independent steps and switch clauses, keeping comments attached.
 * @param {string} code Expanded source text.
 * @param {object} tree Parsed source with original ranges.
 * @returns {string} Text with project spacing.
 */
function groupStatements(code, tree) {
    const lines = code.split('\n');
    const comments = new Map(tree.comments.map((c) => [c.loc.end.line - 1, c]));

    /**
     * Adjusts the gap between two statements without detaching comments.
     */
    function separate(previous, current, blank) {
        const end = previous.loc.end.line - 1;

        let start = current.loc.start.line - 1;

        while (start > end + 1) {
            const comment = comments.get(start - 1);

            if (!comment || comment.loc.start.line - 1 <= end) {
                break;
            }

            start = comment.loc.start.line - 1;
        }

        if (start <= end || lines.slice(end + 1, start).some((line) => line?.trim())) {
            return;
        }

        for (let index = end + 1; index < start; index++) {
            lines[index] = null;
        }

        if (blank) {
            lines[start] = '\n' + lines[start];
        }
    }

    /**
     * Groups sequential statements and separates adjacent switch clauses.
     */
    walk(tree.program, (node) => {
        const clauses = node.type === 'SwitchStatement';
        const body = clauses
            ? node.cases
            : node.type === 'SwitchCase'
              ? node.consequent
              : node.body;

        if (!Array.isArray(body)) {
            return;
        }

        for (let i = 1; i < body.length; i++) {
            const previous = body[i - 1],
                current = body[i];
            const left = group(previous),
                right = group(current);

            if (
                clauses ||
                flow.test(previous.type) ||
                flow.test(current.type) ||
                previous.type === 'FunctionDeclaration' ||
                current.type === 'ReturnStatement'
            ) {
                separate(previous, current, true);
            } else if (left !== right && (left || right)) {
                separate(previous, current, true);
            } else if (left === 'const' && right === 'const' && node.type !== 'Program') {
                separate(previous, current, false);
            }
        }
    });

    return lines.filter((line) => line !== null).join('\n');
}

/**
 * Applies Prettier and the PM Anywhere layout to one source file.
 * @param {string} code Input text.
 * @param {string} filepath File name used to select the parser.
 * @returns {Promise<string>} Formatted source.
 */
async function formatWeb(code, filepath) {
    const options = { ...(await prettier.resolveConfig(filepath)), filepath };
    const original = await prettier.format(code, options);

    if (filepath.endsWith('.html')) {
        return original;
    }

    const parser = parsers[/\.[cm]?tsx?$/.test(filepath) ? 'babel-ts' : 'babel'];
    const expanded = expandBodies(original, parser.parse(original));
    const formatted = expanded === original ? original : await prettier.format(expanded, options);

    return groupStatements(formatted, parser.parse(formatted));
}

/**
 * Enumerates hand-written web sources, skipping staged and vendored assets.
 * @param {string} folder Directory to descend into.
 * @yields {string} A source path.
 */
async function* sources(folder) {
    for (const entry of await fs.readdir(folder, { withFileTypes: true })) {
        const file = path.join(folder, entry.name);

        if (entry.isDirectory() && !['vendor', 'node_modules', 'demos'].includes(entry.name)) {
            yield* sources(file);
        } else if (entry.isFile() && /\.(?:html|[cm]?[jt]sx?)$/.test(entry.name)) {
            yield file;
        }
    }
}

/**
 * Checks the project sources or updates them when --write is specified.
 * @returns {Promise<void>} Resolves after all files have been checked.
 */
async function main() {
    const write = process.argv.includes('--write');

    for (const folder of ['cmd/packweb', 'scripts', 'web']) {
        for await (const file of sources(path.join(root, folder))) {
            const code = await fs.readFile(file, 'utf8');
            const formatted = await formatWeb(code, file);

            if (formatted === code) {
                continue;
            }

            console.log(path.relative(root, file));

            if (write) {
                await fs.writeFile(file, formatted);
            } else {
                process.exitCode = 1;
            }
        }
    }
}

module.exports = { formatWeb };

if (require.main === module) {
    main().catch((error) => {
        console.error(error);

        process.exitCode = 1;
    });
}
