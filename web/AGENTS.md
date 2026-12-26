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

Leave generated vendor files alone. The desktop opens Bitmap Viewer and
offers File Browser, Editor+ and Mixomat from verified original ZIPs.
PMView and SysBench use original shortcut icons and load only on request.
The PMView shortcut fetches the complete, verified English trial from Pages.
Keep both optional archives, local compiler kits and WarpSans data out of
Git and packages. Never fetch an optional app on a normal desktop visit.
An explicit launch link may request a same-site archive from the fixed catalog.
Require a desktop click before contacting any third-party download host.
Regenerate demo/ with `python -B scripts/demo.py` and check the prepared apps
with `node scripts/test-offline.cjs demo --desktop`. Build the public site
using [the release guide](../docs/release.md).
