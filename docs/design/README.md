# Synaxis design review

## Conversation-first proposal

[View the six illustrated flows](Journeys.pdf) or [read the journeys and scope decisions](Journeys.md). With web dependencies installed, run `node web/design/build.mjs --journeys` and open `web/design/dist/Journeys.html` directly. Choose **Try a flow** to explore sample accounts, working conversations and agent reviews. The original prototype remains available below. With the browser dependencies and `CHROME` configured as described below, run `node tests/browser/journeys.js` to exercise the desktop and mobile paths.

[Open the 13-page design review](Synaxis.pdf). Page 2 maps six journeys. Pages 6 and 7 compare Terminal and Chat. Page 13 shows the phone layouts.

## Try the prototype

From the repository root, run the following with the same Node version as the web app. Skip the first command if web dependencies are installed.

```sh
npm ci --prefix web
node web/design/build.mjs
```

Open `web/design/dist/Synaxis.html` directly in a browser. The generated file works offline and stays out of Git. Use **User flows** to jump to a screen. Reload to reset the sample state.

- Start in **Profiles**, simulate sign-in and launch a session with that profile.
- In **Sessions**, switch from **Terminal** to **Chat**. Expand the file change, type a draft and switch back. Each session keeps its own draft. In Chat, Enter sends and Shift+Enter adds a line.
- In **Inbox**, answer a question. Compare that experience with typing directly in **Sessions**.
- In **Delegations**, approve a handoff and configure the receiving run. Check whether the separate start action feels clear.
- Inspect a quiet session and review **Supervision**. Consider when a notification is enough and when another agent should act.
- In **Factory**, inspect the review gate and approve the next stage.

These are proposed interactions with scripted examples. No clients, credentials, paid runs or notification services are involved. The prototype uses Etesian components and the web project's dependencies in a separate Vite build. The PDF captures desktop screens at 1440 × 1000 and phone screens at 390 × 844.

## Review the production UI

Build the dashboard and run the browser audit from the repository root. Set
`CHROME` to the executable path of a local Chrome or Chromium installation.

```sh
npm ci --prefix web
npm run build --prefix web
npm ci --prefix tests/browser --ignore-scripts
node tests/browser/visual.js
```

Set `SYNAXIS_TEST_ACCESSIBILITY=1` for an additional axe-core scan at each capture. Inspect the affected selectors in `results.json`. Automated checks cover a subset of WCAG and still need keyboard and screen reader review.

The audit serves the production bundle in a fresh browser context and
intercepts HTTP and the dashboard event stream. It uses fictional machines,
profiles, conversations and measurements. No running server or account is
needed. The optional first argument selects the output directory and the
second selects a different built dashboard.

Review the full-page PNGs and `results.json` in `.cache/visual/`. Each run
covers the populated dashboard, an empty installation and the first task
on a paired machine. It uses both themes at phone width, tablets at 820 and
1024 pixels, a 1440-pixel light desktop and a 1554-pixel dark desktop. Check the session
switch, split monitor, chat composer, charts, pairing actions and empty and
offline states. Full-page screenshots extend the navigation rail or move the bottom bar
to the end of the image after measuring the unmodified viewport.

The audit also checks that machine rows keep their height with CPU and RAM
trends visible. It starts a chat draft and changes both the harness and
machine to verify that the prompt survives. It opens individual requests in
Inbox and Approvals and selects a reply without sending it.

The packaged dashboard workflow checks page overflow, session controls,
desktop pane proportions, usage chart height, phone composer visibility and
browser exceptions. These checks complement the interactive tests in
`tests/browser/run.sh`. They cannot assess visual quality or reproduce the
terminal rendering of every installed harness.
