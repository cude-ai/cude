# cude workspace rules

Cude is a source-available development workspace. Preserve the Cude Personal Use License and independent third-party notices. Follow [the product boundary](docs/roadmap.md). A local approval cannot complete a feature. Require every development step and verified merges of all required changes into their intended branches. Never add external pipeline or deployment execution or management. Owners handle those operations manually outside Cude.

Write source code, comments, tests, documentation and interface copy in English.

## Feature navigation

Apply this rule to every feature and every design preview. Each distinct task or content area belongs to an independently addressable page. Mount only the selected page and scope its controls, requests, loading state and errors to that page.

Use the shared [feature layout](ui/feature-layout.tsx) when a feature has several pages. Attach the secondary sidebar directly to the organization sidebar. It starts underneath the workspace header and occupies the remaining viewport height. Only the right column may be centered or width-limited. The right column owns the selected page title, description, actions and content. On small screens, provide the same destinations in a labeled sheet that opens from the left. Retain the organization sidebar as the parent navigation.

Direct links, refresh, browser history and provider callbacks must open the intended page. Include regression coverage for keyboard navigation, active state and separation of sibling content. See the [contribution guide](CONTRIBUTING.md) for the UI and test requirements.

## Record lists

Use [ListTable](ui/list-table.tsx) for record collections in every page, subpage and dialog. Provide a clear search label, filters derived from the domain, stable row keys, semantic column headings, result counts and a recovery path for empty searches. Apply page actions to original record identifiers. Filter changes must preserve selections and drafts, including hidden rows. Never put temporary dialog state in the URL. Keep the sidebar for navigation and controls for editing.

Check the compiled CSS of both builds. Include every source file that contributes shared Tailwind utilities. Test rail position, page separation, filters, keyboard focus and both narrow and wide layouts before release.

## UI change handoff

Whenever a change affects the interface, show desktop and mobile screenshots of the changed state inline in the final reply. Capture the current build with synthetic data. Label the screen and viewport, and include the relevant interaction state for changes inside dialogs or menus. Keep credentials, private records and session details out of captures.

For local offline previews, Puppeteer with Chromium Headless Shell, pipe transport and the flags `--single-process` and `--disable-gpu` worked in the macOS workspace. Use 1440 × 940 and 390 × 844 as reference viewports. Inspect each image before sharing. If capture fails, try another available renderer. Clearly report any missing screenshots and the cause. Never substitute an older screenshot or a generated mockup for the current build.
