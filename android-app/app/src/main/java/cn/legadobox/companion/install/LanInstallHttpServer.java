package cn.legadobox.companion.install;

import cn.legadobox.companion.install.InstallPackageManager.PreseedTrust;
import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class LanInstallHttpServer {
    public interface StageListener {
        void onStageChanged(String stage);
    }

    private final byte[] tarBytes;
    private final PreseedTrust trust;
    private final String bindHostHint;
    private final StageListener listener;

    private ServerSocket serverSocket;
    private ExecutorService workers;
    private Thread acceptThread;
    private volatile boolean running = false;
    private int boundPort = 9528;

    public LanInstallHttpServer(byte[] tarBytes, PreseedTrust trust, String bindHostHint, StageListener listener) {
        this.tarBytes = tarBytes != null ? tarBytes : new byte[0];
        this.trust = trust;
        this.bindHostHint = bindHostHint != null ? bindHostHint.trim() : "";
        this.listener = listener;
    }

    public int start() throws IOException {
        if (running) return boundPort;
        ServerSocket ss = new ServerSocket();
        ss.setReuseAddress(true);
        try {
            ss.bind(new InetSocketAddress(9528), 16);
        } catch (IOException e) {
            ss.bind(new InetSocketAddress(0), 16);
        }
        this.serverSocket = ss;
        this.boundPort = ss.getLocalPort();
        this.workers = Executors.newCachedThreadPool();
        this.running = true;

        this.acceptThread = new Thread(new Runnable() {
            @Override
            public void run() {
                while (running) {
                    try {
                        final Socket sock = serverSocket.accept();
                        workers.submit(new Runnable() {
                            @Override
                            public void run() {
                                handleClient(sock);
                            }
                        });
                    } catch (IOException e) {
                        if (running) {
                            break;
                        }
                    }
                }
            }
        }, "lb-kterm-http");
        this.acceptThread.start();
        return boundPort;
    }

    public int getPort() {
        return boundPort;
    }

    public String buildShellCommand(String hostIp) {
        String ip = (hostIp != null && !hostIp.trim().isEmpty()) ? hostIp.trim() : bindHostHint;
        if (ip.isEmpty()) ip = "192.168.43.1";
        return "curl -sL " + ip + ":" + boundPort + "/i | sh";
    }

    public void stop() {
        running = false;
        if (serverSocket != null) {
            try {
                serverSocket.close();
            } catch (Exception ignored) {
            }
            serverSocket = null;
        }
        if (acceptThread != null) {
            acceptThread.interrupt();
            acceptThread = null;
        }
        if (workers != null) {
            workers.shutdownNow();
            workers = null;
        }
    }

    private void handleClient(Socket sock) {
        try (Socket s = sock) {
            s.setSoTimeout(15000);
            BufferedInputStream in = new BufferedInputStream(s.getInputStream());
            OutputStream out = s.getOutputStream();

            String requestLine = readLine(in);
            if (requestLine.isEmpty()) return;
            String[] reqParts = requestLine.split(" ");
            String method = reqParts.length >= 1 ? reqParts[0].toUpperCase(Locale.ROOT) : "GET";
            String rawTarget = reqParts.length >= 2 ? reqParts[1] : "/";

            int contentLen = 0;
            String hostHeader = "";
            String hdr;
            while (!(hdr = readLine(in)).isEmpty()) {
                int colon = hdr.indexOf(':');
                if (colon > 0) {
                    String k = hdr.substring(0, colon).trim().toLowerCase(Locale.ROOT);
                    String v = hdr.substring(colon + 1).trim();
                    if ("content-length".equals(k)) {
                        try {
                            contentLen = Integer.parseInt(v);
                        } catch (Exception ignored) {
                        }
                    } else if ("host".equals(k)) {
                        hostHeader = v;
                    }
                }
            }

            byte[] reqBody = new byte[0];
            if (contentLen > 0 && contentLen <= 512 * 1024) {
                reqBody = new byte[contentLen];
                int off = 0;
                while (off < contentLen) {
                    int n = in.read(reqBody, off, contentLen - off);
                    if (n <= 0) break;
                    off += n;
                }
            }

            String path = rawTarget;
            String query = "";
            int q = rawTarget.indexOf('?');
            if (q >= 0) {
                path = rawTarget.substring(0, q);
                query = rawTarget.substring(q + 1);
            }

            if ("/i".equals(path)) {
                notifyStage("script");
                String baseUrl = resolveBaseUrl(hostHeader, s);
                String script = buildInstallScript(baseUrl);
                writeHttp(out, 200, "text/plain; charset=utf-8", script.getBytes(StandardCharsets.UTF_8));
            } else if ("/pkg.tar".equals(path)) {
                notifyStage("downloading");
                writeHttp(out, 200, "application/x-tar", tarBytes);
            } else if ("/cfg".equals(path)) {
                notifyStage("configuring");
                String cfg = InstallPackageManager.mergePreseedIntoConfigJson("", trust);
                writeHttp(out, 200, "application/json; charset=utf-8", cfg.getBytes(StandardCharsets.UTF_8));
            } else if ("/merge-cfg".equals(path) && "POST".equals(method)) {
                notifyStage("configuring");
                String existing = new String(reqBody, StandardCharsets.UTF_8);
                String merged = InstallPackageManager.mergePreseedIntoConfigJson(existing, trust);
                writeHttp(out, 200, "application/json; charset=utf-8", merged.getBytes(StandardCharsets.UTF_8));
            } else if ("/p".equals(path)) {
                String stage = extractQueryParam(query, "s");
                if (!stage.isEmpty()) {
                    notifyStage(stage);
                }
                writeHttp(out, 200, "text/plain; charset=utf-8", "ok\n".getBytes(StandardCharsets.UTF_8));
            } else {
                writeHttp(out, 404, "text/plain; charset=utf-8", "not found\n".getBytes(StandardCharsets.UTF_8));
            }
        } catch (Exception ignored) {
        }
    }

    private String resolveBaseUrl(String hostHeader, Socket sock) {
        if (hostHeader != null && !hostHeader.trim().isEmpty()) {
            return "http://" + hostHeader.trim();
        }
        String ip = bindHostHint;
        if (ip.isEmpty() && sock.getLocalAddress() != null) {
            ip = sock.getLocalAddress().getHostAddress();
        }
        if (ip == null || ip.isEmpty()) ip = "192.168.43.1";
        return "http://" + ip + ":" + boundPort;
    }

    private static String buildInstallScript(String baseUrl) {
        return "#!/bin/sh\n"
                + "set -e\n"
                + "BASE=\"" + baseUrl + "\"\n"
                + "ROOT=\"/mnt/us\"\n"
                + "fetch() {\n"
                + "  if command -v curl >/dev/null 2>&1; then curl -fsSL \"$1\";\n"
                + "  else wget -qO- \"$1\"; fi\n"
                + "}\n"
                + "ping_stage() {\n"
                + "  fetch \"$BASE/p?s=$1\" >/dev/null 2>&1 || :\n"
                + "}\n"
                + "echo '[LegadoBox] Downloading package...'\n"
                + "ping_stage downloading\n"
                + "mkdir -p \"$ROOT/legado-box/bin\" \"$ROOT/legado-box/assets\" \"$ROOT/extensions/legado-box\" \"$ROOT/documents\"\n"
                + "fetch \"$BASE/pkg.tar\" | tar -xf - -C \"$ROOT\"\n"
                + "ping_stage configuring\n"
                + "if [ -f \"$ROOT/legado-box/config.json\" ] && command -v curl >/dev/null 2>&1; then\n"
                + "  curl -fsSL -X POST --data-binary \"@$ROOT/legado-box/config.json\" \"$BASE/merge-cfg\" > \"$ROOT/legado-box/config.json.tmp\" && mv -f \"$ROOT/legado-box/config.json.tmp\" \"$ROOT/legado-box/config.json\"\n"
                + "else\n"
                + "  fetch \"$BASE/cfg\" > \"$ROOT/legado-box/config.json\"\n"
                + "fi\n"
                + "chmod +x \"$ROOT/legado-box/bin/legado-box\" \"$ROOT/legado-box/start.sh\" \"$ROOT/documents/LegadoBox.sh\"\n"
                + "ping_stage starting\n"
                + "nohup /bin/sh \"$ROOT/legado-box/start.sh\" restart manual </dev/null >/dev/null 2>&1 &\n"
                + "sleep 1\n"
                + "ping_stage done\n"
                + "echo '[LegadoBox] Ready!'\n";
    }

    private void notifyStage(String stage) {
        if (listener != null && stage != null && !stage.isEmpty()) {
            listener.onStageChanged(stage);
        }
    }

    private static void writeHttp(OutputStream out, int code, String contentType, byte[] body) throws IOException {
        String statusText = code == 200 ? "OK" : "Not Found";
        String hdr = "HTTP/1.1 " + code + " " + statusText + "\r\n"
                + "Content-Type: " + contentType + "\r\n"
                + "Content-Length: " + body.length + "\r\n"
                + "Connection: close\r\n\r\n";
        out.write(hdr.getBytes(StandardCharsets.US_ASCII));
        out.write(body);
        out.flush();
    }

    private static String readLine(InputStream in) throws IOException {
        ByteArrayOutputStream bos = new ByteArrayOutputStream(128);
        int b;
        while ((b = in.read()) != -1) {
            if (b == '\n') break;
            if (b != '\r') bos.write(b);
            if (bos.size() > 8192) break;
        }
        return new String(bos.toByteArray(), StandardCharsets.US_ASCII);
    }

    private static String extractQueryParam(String query, String key) {
        if (query == null || query.isEmpty()) return "";
        for (String pair : query.split("&")) {
            int eq = pair.indexOf('=');
            if (eq > 0 && key.equals(pair.substring(0, eq))) {
                return pair.substring(eq + 1).trim();
            }
        }
        return "";
    }
}
