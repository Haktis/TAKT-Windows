# Torrent-Assisted Kino Terminal

## Run on Windows 10 or 11 (x64)

1. Open **Releases** on the project page and download **TAKT-Windows-x64.zip** from the latest test release.
2. Extract the entire ZIP into a writable folder. Keep **TAKT.exe** and **runtime** together.
3. Run **TAKT.exe**. Use the tray icon or launch the EXE again to reopen the interface in your default browser.
4. Enter an HTTP or SOCKS5 proxy on first launch, or select **Direct only**. Wait for the indexers to load.

## Configure networking

- Open **Settings → Services → Network → Proxy**, or right-click the tray icon and choose **Proxy settings**.
- Enter `host:port`, `http://host:port` or `socks5://host:port`. For authentication use `scheme://username:password@host:port`. Keep the **data** folder private. It holds local settings, including any proxy credentials, and watch history.
- Use the **Indexer** dial to choose a service. Set **Search** and **Download** independently. Choose **Proxy** to require the proxy. **Auto** may retry directly. **Same** uses the route that found the result.
- With a proxy configured, catalogue requests, posters and online subtitles use it. Peer connections, tracker checks and playback stay direct. Use **Direct only** to clear the proxy.

## Watch

1. Type a title or press **/** to search. Press **Enter** to select a result. Use **↑ / ↓** to switch lists in Popular.
2. Open a source and select the file, audio and subtitles. Press **Enter** to play. Use media you have permission to access.
3. Right-click for the player dial, or press **Tab** to centre it. Scroll over a control to adjust it. Press **Escape** to step back. Press **Q** to leave playback.

## Manage the tray

- Close the browser tab to leave TAKT running. Right-click the tray icon and select **Exit TAKT** before moving or updating the folder.
- To start at sign-in, press **Win+R**, enter `shell:startup` and place a shortcut to **TAKT.exe** there. Append ` --no-open` to the shortcut target to start in the tray.
- To update, extract the new build into a fresh folder and move only your **data** folder into it.
- When reporting a problem, include your Windows version, release tag and steps to reproduce it. Remove credentials, private links and personal paths from screenshots and logs.

## Build from source

On a Linux build host with Go 1.27 or newer, Node.js 26, npm, Python 3.11+ and bsdtar, run from the project root

```sh
go install github.com/akavel/rsrc@v0.10.2
export PATH="$(go env GOPATH)/bin:$PATH"
python3 windows/package.py
```

Open **dist** for the portable ZIP, dependency sources and checksums.
