[Manual](../README.md#installation) / Installation

# Android and the web app

Connect a phone to your server using the release APK or an installed web app.

[Android](#android) · [Install the web app](#install-the-web-app) · [Connect to a server](#connect-to-a-server)

## Android

Download `synaxis-android.apk` and `SHA256SUMS` from the same GitHub release. Verify the checksum and install the APK on Android 11 or newer. Enter the control plane's LAN address, including the scheme and port. The app displays the server's Quasar dashboard in Android WebView. **Servers** changes the address and **Browser** opens the same server in your browser for features such as file transfers. Use HTTP only on a trusted network. The app needs a running server.

Switching from a preview certificate requires uninstalling the old app once, which clears app-local data.

### Pair a phone over HTTPS

Open **Settings → Open on phone** on an owner dashboard. Scan the address QR code or enter the same HTTPS address on your phone. Complete any gateway sign-in first. Choose **Create phone code** on the dashboard, then **Use a phone code** on the phone. Enter the displayed code and, if enabled, a fresh authenticator code. Recovery codes require password sign-in.

The code grants one new owner session. It expires after two minutes or when you cancel, replace it or sign out of the issuing dashboard. A failed second factor consumes the code. The QR image contains only the server address. Keep the original Host header when proxying HTTPS. For HTTP installations use password sign-in.

### Android alerts

On the server screen, enable **Allow Android notifications** and allow notifications when prompted. Open the dashboard and choose **Settings → Background notifications → Enable on this device**. Select which events may interrupt you. The app displays a fixed message per category and groups repeated alerts. Tapping one returns to the relevant dashboard page while the session is connected. App lock still applies.

Android may suspend the connection or close the WebView. For alerts independent of the app process, use [Web Push](../operations/notifications.md#web-push) in a supported browser, Pushover or a webhook.

### Find nearby servers

To offer a control plane to Android devices on the same trusted LAN, set `SYNAXIS_DISCOVERY_ORIGIN` to the address phones should open, for example `https://synaxis.example.org`. Restart the server. Only enable this on a host where multicast DNS can reach the phones. Bridged Docker networks and networks with client isolation may block multicast. The address, advertising host name and host addresses become visible on local multicast interfaces. Leave the variable unset to keep discovery off.

Choose **Find nearby servers** on the Android server screen. The app listens for `_synaxis._tcp` services for ten seconds. Selecting a result fills in the address. Check it against **Settings → Open on phone** before opening it. Other machines can advertise arbitrary names. Use HTTPS and verify the exact host before entering credentials. You can always enter the address manually.

### Lock the Android app

Choose **Enable app lock** on the server screen and confirm with a strong biometric or your Android screen lock. When you return after the app has left the foreground, tap **Unlock Synaxis**. The app hides its contents from screenshots while this setting is enabled. Choose **Disable app lock** and confirm again to turn it off.

This setting protects the native app window. Browser tabs have their own access controls. Synaxis still requires server sign-in. Keep a screen lock configured on the device.

## Install the web app

[Configure HTTPS](docker.md#install-the-web-app-over-https) for access from other devices.

Open the URL in a browser and use Install or Add to Home Screen. The service worker caches only static UI files. Reloading offline shows the connection screen.

**Overview → Save offline summary** optionally saves the time and counts of known clients, online clients, running sessions and quiet sessions in this browser. Anyone using the browser can see these counts before signing in. The summary stays unchanged until manually replaced or deleted. Delete it from Overview or the connection screen, including while offline. Live operations need the server.

### Checks while the Android app is closed

Connect to an HTTPS server in the app, allow Android notifications and sign in as the owner. Choose **Settings → Android background checks → Enable background checks**. Android schedules checks roughly every 15 minutes and may delay them to save power. Each category shows at most one notification per check. The feed contains timestamps for watched exits and session problems. It carries no session text.

Checks use a separate read-only key tied to the current sign-in. They stop on sign-out, session expiry, a server switch or phone restart. If prompted, sign in again and re-enable checks. Choose **Stop background checks** to remove the scheduled job and local key. These checks run independently of connected notification preferences and quiet hours.

**Settings** can enable generic background notifications for new inbox activity while the app is running and connected. A suspended or closed app cannot receive these WebSocket events. For notifications with the dashboard closed, use [Web Push](../operations/notifications.md#web-push) in a supported browser or a server-side delivery service.

## Connect to a server

In **Settings → Open on phone**, confirm the server address your phone can reach, then choose **Show QR code**. If you opened Synaxis on localhost, enter the control plane’s LAN address instead. The browser generates the code locally using only the displayed origin. Scan it with your phone, verify the destination and sign in separately. The code does not grant access, change network settings or check reachability.

On the connection screen, open **Saved connections** to keep up to 12 control-plane addresses. Use a bare HTTP or HTTPS origin such as `http://server.local:8080`. Credentials, paths, queries and fragments are rejected. Selecting an address opens that server for a fresh sign-in. The list is stored in this browser for the current origin and visible before sign-in. Login credentials are never included. Remove entries from the same screen, even while offline.

See [notification settings](../operations/notifications.md) for delivery while the dashboard is in the background.
