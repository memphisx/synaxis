package io.github.memphisx.synaxis;

public class ServerAddressTest {
    public static void main(String[] args) {
        if (!"https://desk.local".equals(ServerAddress.discovered("https://desk.local", 443))
                || ServerAddress.discovered("https://desk.local", 80) != null
                || ServerAddress.discovered("http://localhost", 80) != null
                || ServerAddress.discovered("https://other.invalid/login", 443) != null
                || ServerAddress.discovered("http://user@desk.local", 80) != null)
            throw new AssertionError("Invalid discovery handling");
        String login = ServerAddress.origin("https://login.example.org");
        if (!ServerAddress.offerBrowser(login, true, true)
                || ServerAddress.offerBrowser(login, false, true)
                || ServerAddress.offerBrowser(login, true, false)
                || ServerAddress.offerBrowser(null, true, true)
                || ServerAddress.offerBrowser("http://login.example.org", true, true))
            throw new AssertionError("Unexpected browser sign-in prompt");
        for (String value : new String[]{"https://server.local", "http://192.0.2.1:8080", "http://[::1]:8888"}) {
            if (!value.equals(ServerAddress.origin(value + "/"))) throw new AssertionError(value);
        }
        for (String value : new String[]{"", "host", "file:///tmp", "https://host/other", "http://host?x",
                "https://host#key", "https://key@host", "http://host:65536", "https://host:0", "http://host:"}) {
            if (ServerAddress.origin(value) != null) throw new AssertionError(value);
        }
    }
}
