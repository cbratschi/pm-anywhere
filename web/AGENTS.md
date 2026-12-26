# Browser host

Follow [the project rules](../AGENTS.md). The desktop owns task switching,
grouped shortcuts, session windows and the system menu. The guest owns its
controls, commands, menus and paint operations. Preserve the distinction
when implementing input and high-DPI layout.

Use single quotes, four spaces and JSDoc. Format with `npm run format:web`.
Run `npm run check:web` and test the generated Wasm files with
`node scripts/test-web.cjs` after staging local demo fixtures.
Verify English and German, the four frame presets, a small viewport and
maximize/restore. Check that absent programs produce no shortcuts or
empty headings. Keep launcher changes out of the guest UI.

Never edit generated files in vendor or publish demo archives, extracted
icons, the VP toolkit, PMView or local WarpSans data. Build the public
site using [the release guide](../docs/release.md).
