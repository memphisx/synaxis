# Synaxis client

Run this binary on the machine where you use Codex, Claude Code or Hermes. Open your Synaxis dashboard and select **Clients → Pair a client**.

For a server running on this same machine, open a terminal in the extracted directory and run the following command.

```sh
./synaxis -client desk -server http://127.0.0.1:8080
```

For a remote server, copy the command from the dashboard and use `./synaxis` for the extracted binary. Give each machine a unique name. Approve the request only if the eight characters in the dashboard match the terminal. Keep the client running.

Open **Profiles** to sign in, then choose **New session**. Your client runs with your local user's permissions. Only pair with a server you trust.

[Server setup](https://github.com/memphisx/synaxis/blob/main/docs/start.md) · [Client services](https://github.com/memphisx/synaxis/blob/main/docs/install/clients.md) · [Manual](https://github.com/memphisx/synaxis/blob/main/docs/README.md)
