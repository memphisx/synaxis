# Synaxis design review

[Open the 12-page design review](Synaxis.pdf). Page 2 maps six journeys. Page 12 shows the phone layouts.

## Try the prototype

From the repository root, run the following with the same Node version as the web app. Skip the first command if web dependencies are installed.

```sh
npm ci --prefix web
node web/design/build.mjs
```

Open `web/design/dist/Synaxis.html` directly in a browser. The generated file works offline and stays out of Git. Use **User flows** to jump to a screen. Reload to reset the sample state.

- Start in **Profiles**, simulate sign-in and launch a session with that profile.
- In **Inbox**, answer a question. Compare that experience with typing directly in **Sessions**.
- In **Delegations**, approve a handoff and configure the receiving run. Check whether the separate start action feels clear.
- Inspect a quiet session and review **Supervision**. Consider when a notification is enough and when another agent should act.
- In **Factory**, inspect the review gate and approve the next stage.

These are proposed interactions with scripted examples. No clients, credentials, paid runs or notification services are involved. The prototype uses Etesian components and the web project's dependencies in a separate Vite build. The PDF captures desktop screens at 1440 × 1000 and phone screens at 390 × 844.
