package io.github.memphisx.synaxis;

import java.net.URI;
import java.util.Locale;

final class ServerAddress {
    static boolean offerBrowser(String target, boolean mainFrame, boolean redirect) {
        return mainFrame && redirect && target != null && target.startsWith("https://");
    }

    static String discovered(String raw, int advertisedPort) {
        String address = origin(raw);
        if (address == null || !raw.equals(raw.trim()) || raw.length() > 240) return null;
        URI uri = URI.create(address);
        String host = uri.getHost();
        if (host.equals("localhost") || host.endsWith(".localhost") || host.startsWith("127.")
                || host.equals("0.0.0.0") || host.equals("[::1]") || host.equals("[::]")) return null;
        int port = uri.getPort();
        if (port == -1) port = uri.getScheme().equals("https") ? 443 : 80;
        return port == advertisedPort ? address : null;
    }

    static String origin(String text) {
        try {
            if (text.length() > 512) return null;
            String input = text.trim();
            URI uri = new URI(input);
            String scheme = uri.getScheme();
            String host = uri.getHost();
            int port = uri.getPort();
            if (!("http".equalsIgnoreCase(scheme) || "https".equalsIgnoreCase(scheme))
                    || host == null || uri.getRawUserInfo() != null || host.contains("%")
                    || uri.getRawAuthority().endsWith(":") || port == 0 || port > 65535
                    || uri.getRawQuery() != null || uri.getRawFragment() != null
                    || !("".equals(uri.getRawPath()) || "/".equals(uri.getRawPath()))) return null;
            if (("http".equalsIgnoreCase(scheme) && port == 80)
                    || ("https".equalsIgnoreCase(scheme) && port == 443)) port = -1;
            return scheme.toLowerCase(Locale.ROOT) + "://" + host.toLowerCase(Locale.ROOT)
                    + (port == -1 ? "" : ":" + port);
        } catch (Exception invalid) {
            return null;
        }
    }
}
