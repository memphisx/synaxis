[Manual](README.md) / Getting started

# Run your first session

You need Docker and a macOS or Linux machine with at least one of `codex`, `claude` or `hermes` on your PATH. The example runs everything on one machine. The dashboard runs in Docker and the client runs as your normal user on the host.

## 1. Start the dashboard

```sh
docker run -d --pull=always --name synaxis -p 127.0.0.1:8080:8080 \
  -v synaxis-data:/data ghcr.io/memphisx/synaxis:latest
```

If you already started the container from the README, go straight to [the dashboard](http://127.0.0.1:8080). Create your owner account with a password of at least 12 characters. The first account controls all connected machines. Keep the server private until setup is complete.

For an existing installation that requests an operator key, see [upgrading a key-based installation](install/accounts.md#upgrade-from-an-operator-key).

## 2. Install the client

Download the archive for your machine and `SHA256SUMS` from the [latest release](https://github.com/memphisx/synaxis/releases/latest). Keep both files together in a new directory. If you use another server version, download that release instead.

| Machine | Archive |
| --- | --- |
| Apple Silicon Mac | `synaxis-darwin-arm64.tar.gz` |
| Intel Mac | `synaxis-darwin-amd64.tar.gz` |
| Linux x86-64 | `synaxis-linux-amd64.tar.gz` |
| Linux ARM64 | `synaxis-linux-arm64.tar.gz` |

In that directory, set `archive` to the filename you downloaded. Verify the checksum before extracting. On Linux you can substitute `sha256sum -c -` for `shasum -a 256 -c -`.

```sh
archive=synaxis-darwin-arm64.tar.gz
grep -F "  $archive" SHA256SUMS | shasum -a 256 -c - &&
  tar -xzf "$archive" synaxis
```

## 3. Pair the machine

In **Clients → Pair a client**, use a unique machine name. For this local example, run the following in the directory where you extracted the client.

```sh
./synaxis -client desk -server http://127.0.0.1:8080
```

Compare the eight characters printed in the terminal with the request in **Clients**. Approve the matching request within five minutes. Leave the client running. The machine should now appear online with its available tools.

## 4. Start a conversation

1. In **Profiles**, select **desk**, choose a tool and [sign in or link an existing profile](workspace/profiles.md).
2. Choose **New session**. Select the machine, tool and profile. Set the working directory to an existing absolute path on the client.
3. In **Structured chat**, enter a prompt and select **Start session**. Try asking, “What does this project do, and how do I run its tests? Please leave the files unchanged.”
4. Send a follow-up when the conversation shows **Ready**. For native menus and keyboard input, choose **Terminal** when starting a session.

## Find a task

Press **Ctrl+K** or **⌘K** to search the dashboard. Try “sign in” to find Profiles or “pair a machine” to find Clients. Use the arrow keys to choose a result and Enter to open it. Esc closes the search. When the terminal owns the keyboard, use the **Search** button.

## Where to go next

[Start the client at login](install/clients.md#start-the-client-at-login) · [Connect over a LAN](install/docker.md#connect-over-a-lan) · [Import projects](workspace/projects.md) · [Troubleshooting](operations/troubleshooting.md)

To stop the dashboard, run `docker stop synaxis`. Resume with `docker start synaxis`. The named volume survives container removal.
