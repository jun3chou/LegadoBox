package cn.legadobox.companion;

import cn.legadobox.companion.net.KindleBoxApi;
import cn.legadobox.companion.net.KindleBoxApi.TurnSetting;
import java.net.ServerSocket;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.net.InetSocketAddress;
import java.util.concurrent.atomic.AtomicReference;
import java.io.IOException;

import org.junit.Test;
import static org.junit.Assert.*;

public class TurnSettingsTest {
    @Test public void checkIdentityAndChangeOnlyOneSetting() throws Exception {
        ServerSocket server = new ServerSocket();
        server.bind(new InetSocketAddress("127.0.0.1", 0));
        AtomicReference<String> body = new AtomicReference<>();
        Thread worker = new Thread(() -> {
            while (!server.isClosed()) {
                try (var socket = server.accept()) {
                    BufferedReader in = new BufferedReader(new InputStreamReader(socket.getInputStream()));
                    boolean auth = in.readLine().contains("/api/auth/status");
                    int n = 0;
                    for (String line; !(line = in.readLine()).isEmpty();) {
                        if (line.toLowerCase().startsWith("content-length:"))
                            n = Integer.parseInt(line.substring(15).trim());
                    }
                    StringBuilder payload = new StringBuilder();
                    while (n-- > 0) payload.append((char) in.read());
                    if (!auth) body.set(payload.toString());
                    String data = auth ? "{\"deviceId\":\"one\",\"authenticated\":true}"
                            : "{\"supported\":true,\"enabled\":true,\"tapOnly\":false}";
                    socket.getOutputStream().write(("HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: "
                            + data.length() + "\r\n\r\n" + data).getBytes());
                } catch (IOException e) {
                    if (!server.isClosed()) throw new AssertionError(e);
                }
            }
        });
        worker.start();
        try {
            int port = server.getLocalPort();
            String host = "127.0.0.1";
            assertThrows(IOException.class, () -> KindleBoxApi.turnSettings(host, port, "", "two", TurnSetting.ENABLE));
            assertNull(body.get());
            KindleBoxApi.turnSettings(host, port, "", "one", TurnSetting.READ);
            assertEquals("", body.get());
            KindleBoxApi.turnSettings(host, port, "", "one", TurnSetting.ENABLE);
            assertEquals("{\"enabled\":true}", body.get());
            KindleBoxApi.turnSettings(host, port, "", "one", TurnSetting.KEY);
            assertEquals("{\"tapOnly\":false}", body.get());
            assertThrows(IOException.class, () -> KindleBoxApi.turnSettings(host, port, "", "one", TurnSetting.DISABLE));
            assertEquals("{\"enabled\":false}", body.get());
        } finally {
            server.close(); worker.join(2000);
        }
    }
}
