package io.github.memphisx.synaxis;

public class ServerAddressTest {
    public static void main(String[] args) {
        for (String value : new String[]{"https://server.local", "http://192.0.2.1:8080", "http://[::1]:8888"}) {
            if (!value.equals(ServerAddress.origin(value + "/"))) throw new AssertionError(value);
        }
        for (String value : new String[]{"", "host", "file:///tmp", "https://host/other", "http://host?x",
                "https://host#key", "https://key@host", "http://host:65536", "https://host:0", "http://host:"}) {
            if (ServerAddress.origin(value) != null) throw new AssertionError(value);
        }
    }
}
