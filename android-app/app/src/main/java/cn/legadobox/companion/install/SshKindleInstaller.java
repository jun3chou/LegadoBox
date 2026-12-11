package cn.legadobox.companion.install;

import cn.legadobox.companion.install.InstallPackageManager.PackageEntry;
import cn.legadobox.companion.install.InstallPackageManager.PreseedTrust;
import cn.legadobox.companion.install.InstallPackageManager.ProgressCallback;
import cn.legadobox.companion.net.LanDiscoveryEngine;
import com.jcraft.jsch.ChannelExec;
import com.jcraft.jsch.ChannelSftp;
import com.jcraft.jsch.JSch;
import com.jcraft.jsch.Session;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.Properties;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

public final class SshKindleInstaller {
    private static final String REMOTE_ROOT = "/mnt/us";

    private SshKindleInstaller() {}

    public static final class SshTarget {
        public final String ip;
        public final int port;
        public final String banner;
        public final boolean looksLikeKindle;

        public SshTarget(String ip, int port, String banner, boolean looksLikeKindle) {
            this.ip = ip;
            this.port = port;
            this.banner = banner;
            this.looksLikeKindle = looksLikeKindle;
        }
    }

    public static List<SshTarget> scanSshKindles() {
        List<String> hosts = LanDiscoveryEngine.collectLanHosts(254);
        if (hosts.isEmpty()) {
            return Collections.emptyList();
        }
        final List<SshTarget> found = new CopyOnWriteArrayList<>();
        ExecutorService pool = Executors.newFixedThreadPool(32);
        int[] ports = new int[]{2222, 22};
        for (final String ip : hosts) {
            for (final int port : ports) {
                pool.submit(new Runnable() {
                    @Override
                    public void run() {
                        SshTarget target = probeSshBanner(ip, port);
                        if (target != null) {
                            found.add(target);
                        }
                    }
                });
            }
        }
        pool.shutdown();
        try {
            pool.awaitTermination(3200, TimeUnit.MILLISECONDS);
        } catch (InterruptedException ignored) {
        }
        pool.shutdownNow();

        List<SshTarget> sorted = new ArrayList<>(found);
        Collections.sort(sorted, new Comparator<SshTarget>() {
            @Override
            public int compare(SshTarget a, SshTarget b) {
                int scoreA = (a.port == 2222 ? 4 : 0) + (a.looksLikeKindle ? 2 : 0);
                int scoreB = (b.port == 2222 ? 4 : 0) + (b.looksLikeKindle ? 2 : 0);
                if (scoreA != scoreB) return Integer.compare(scoreB, scoreA);
                return a.ip.compareTo(b.ip);
            }
        });
        return sorted;
    }

    private static SshTarget probeSshBanner(String ip, int port) {
        try (Socket sock = new Socket()) {
            sock.connect(new InetSocketAddress(ip, port), 350);
            sock.setSoTimeout(450);
            InputStream is = sock.getInputStream();
            byte[] buf = new byte[128];
            int n = is.read(buf);
            if (n <= 0) return null;
            String banner = new String(buf, 0, n, StandardCharsets.US_ASCII).trim();
            if (!banner.startsWith("SSH-")) return null;
            String low = banner.toLowerCase(Locale.ROOT);
            boolean kindleHint = port == 2222 || low.contains("dropbear");
            return new SshTarget(ip, port, banner, kindleHint);
        } catch (Exception ignored) {
            return null;
        }
    }

    public static final class OfflineProbeResult {
        public static final int STATE_SLEEPING = 0;
        public static final int STATE_BOX_STOPPED = 1;
        public static final int STATE_SSH_READY = 2;

        public final int state;
        public final int sshPort;

        public OfflineProbeResult(int state, int sshPort) {
            this.state = state;
            this.sshPort = sshPort;
        }
    }

    public static OfflineProbeResult probeOfflineHost(String ip, int preferredPort) {
        if (ip == null || ip.trim().isEmpty()) {
            return new OfflineProbeResult(OfflineProbeResult.STATE_SLEEPING, 0);
        }
        String host = ip.trim();
        int[] cands = preferredPort > 0
                ? new int[]{preferredPort, 2222, 22}
                : new int[]{2222, 22};
        for (int i = 0; i < cands.length; i++) {
            int p = cands[i];
            boolean dup = false;
            for (int j = 0; j < i; j++) {
                if (cands[j] == p) {
                    dup = true;
                    break;
                }
            }
            if (dup) continue;
            if (probeSshBanner(host, p) != null) {
                return new OfflineProbeResult(OfflineProbeResult.STATE_SSH_READY, p);
            }
        }
        try {
            if (InetAddress.getByName(host).isReachable(700)) {
                return new OfflineProbeResult(OfflineProbeResult.STATE_BOX_STOPPED, 0);
            }
        } catch (Exception ignored) {
        }
        return new OfflineProbeResult(OfflineProbeResult.STATE_SLEEPING, 0);
    }

    public static void installViaSsh(
            String ip,
            int port,
            String customPassword,
            List<PackageEntry> entries,
            PreseedTrust trust,
            ProgressCallback cb
    ) throws IOException {
        if (ip == null || ip.trim().isEmpty()) {
            throw new IOException("请先填写或选择 Kindle 地址");
        }
        int p = port > 0 ? port : 2222;
        if (cb != null) cb.onProgress(28, "正在连接 Kindle…");

        Session session = openAuthenticatedSession(ip.trim(), p, customPassword);
        try {
            if (cb != null) cb.onProgress(36, "正在创建工具箱目录…");
            StringBuilder mkdirCmd = new StringBuilder("mkdir -p");
            for (String dir : InstallPackageManager.collectRequiredDirectories(entries)) {
                mkdirCmd.append(' ').append(shellQuote(REMOTE_ROOT + "/" + dir));
            }
            execCommand(session, mkdirCmd.toString(), 8000);

            String existingCfg = "";
            try {
                existingCfg = execCommand(session, "cat " + shellQuote(REMOTE_ROOT + "/legado-box/config.json") + " 2>/dev/null || true", 5000);
            } catch (Exception ignored) {
            }
            String mergedCfg = InstallPackageManager.mergePreseedIntoConfigJson(existingCfg, trust);
            byte[] cfgBytes = mergedCfg.getBytes(StandardCharsets.UTF_8);

            ChannelSftp sftp = null;
            try {
                sftp = (ChannelSftp) session.openChannel("sftp");
                sftp.connect(5000);
            } catch (Exception ignored) {
                if (sftp != null) sftp.disconnect();
                sftp = null;
            }

            try {
                int total = entries.size() + 1;
                int done = 0;
                for (PackageEntry pe : entries) {
                    String remotePath = REMOTE_ROOT + "/" + pe.relativePath;
                    uploadFile(session, sftp, remotePath, pe.data);
                    done++;
                    if (cb != null) {
                        int pct = 40 + Math.min(44, (done * 44) / Math.max(1, total));
                        cb.onProgress(pct, "正在无线传送文件…");
                    }
                }
                uploadFile(session, sftp, REMOTE_ROOT + "/legado-box/config.json", cfgBytes);
            } finally {
                if (sftp != null) {
                    try {
                        sftp.disconnect();
                    } catch (Exception ignored) {
                    }
                }
            }

            if (cb != null) cb.onProgress(88, "正在配置并自动启动工具箱…");
            execCommand(session,
                    "chmod +x "
                            + shellQuote(REMOTE_ROOT + "/legado-box/bin/legado-box") + " "
                            + shellQuote(REMOTE_ROOT + "/legado-box/start.sh") + " "
                            + shellQuote(REMOTE_ROOT + "/documents/LegadoBox.sh"),
                    5000);

            execCommand(session,
                    "nohup /bin/sh " + shellQuote(REMOTE_ROOT + "/legado-box/start.sh") + " restart manual </dev/null >/dev/null 2>&1 &",
                    5000);

            if (cb != null) cb.onProgress(100, "已安装并自动启动");
        } catch (Exception e) {
            if (e instanceof IOException) throw (IOException) e;
            throw new IOException("无线安装失败: " + e.getMessage(), e);
        } finally {
            session.disconnect();
        }
    }

    private static Session openAuthenticatedSession(String ip, int port, String customPassword) throws IOException {
        List<String> passwords = new ArrayList<>();
        if (customPassword != null && !customPassword.isEmpty()) {
            passwords.add(customPassword);
        }
        passwords.add("");
        passwords.add("root");

        JSch jsch = new JSch();
        Exception lastErr = null;
        for (String pwd : passwords) {
            Session s = null;
            try {
                s = jsch.getSession("root", ip, port);
                Properties cfg = new Properties();
                cfg.put("StrictHostKeyChecking", "no");
                cfg.put("PreferredAuthentications", "none,password,keyboard-interactive");
                s.setConfig(cfg);
                s.setPassword(pwd);
                s.connect(5000);
                return s;
            } catch (Exception e) {
                lastErr = e;
                if (s != null) {
                    try {
                        s.disconnect();
                    } catch (Exception ignored) {
                    }
                }
            }
        }
        String msg = lastErr != null && lastErr.getMessage() != null ? lastErr.getMessage() : "连接被拒绝";
        if (msg.toLowerCase(Locale.ROOT).contains("auth")) {
            throw new IOException("无线密码验证未通过，请在 KOReader 设置免密登录或输入正确密码");
        }
        throw new IOException("无法连接 Kindle 无线服务: " + msg);
    }

    private static void uploadFile(Session session, ChannelSftp sftp, String remotePath, byte[] data) throws Exception {
        if (sftp != null && sftp.isConnected()) {
            sftp.put(new ByteArrayInputStream(data), remotePath, ChannelSftp.OVERWRITE);
            return;
        }
        ChannelExec exec = (ChannelExec) session.openChannel("exec");
        exec.setCommand("cat > " + shellQuote(remotePath));
        OutputStream out = exec.getOutputStream();
        exec.connect(5000);
        out.write(data);
        out.flush();
        out.close();
        long deadline = System.currentTimeMillis() + 15000L;
        while (!exec.isClosed() && System.currentTimeMillis() < deadline) {
            try {
                Thread.sleep(25);
            } catch (InterruptedException ignored) {
                break;
            }
        }
        int exit = exec.getExitStatus();
        exec.disconnect();
        if (exit != 0) {
            throw new IOException("写入文件失败: " + remotePath + " (exit=" + exit + ")");
        }
    }

    private static String execCommand(Session session, String command, int timeoutMs) throws Exception {
        ChannelExec exec = (ChannelExec) session.openChannel("exec");
        exec.setCommand(command);
        InputStream in = exec.getInputStream();
        InputStream err = exec.getErrStream();
        exec.connect(timeoutMs);
        ByteArrayOutputStream outBos = new ByteArrayOutputStream();
        byte[] buf = new byte[2048];
        long deadline = System.currentTimeMillis() + timeoutMs;
        while (true) {
            while (in.available() > 0) {
                int n = in.read(buf);
                if (n <= 0) break;
                outBos.write(buf, 0, n);
            }
            while (err.available() > 0) {
                if (err.read(buf) <= 0) break;
            }
            if (exec.isClosed()) {
                if (in.available() > 0) continue;
                break;
            }
            if (System.currentTimeMillis() > deadline) break;
            Thread.sleep(25);
        }
        exec.disconnect();
        return new String(outBos.toByteArray(), StandardCharsets.UTF_8);
    }

    public static void remoteStartLegadoBox(String ip, int port, String customPassword, String mode) throws Exception {
        if (ip == null || ip.trim().isEmpty()) {
            throw new IOException("请填写 Kindle 局域网 IP");
        }
        int p = port > 0 ? port : 2222;
        String safeMode = "start-quiet";
        if ("daemon".equals(mode)) {
            safeMode = "daemon";
        } else if ("start".equals(mode)) {
            safeMode = "start";
        }
        Session session = openAuthenticatedSession(ip.trim(), p, customPassword);
        try {
            String startPath = REMOTE_ROOT + "/legado-box/start.sh";
            String cmd = "if [ ! -f " + shellQuote(startPath) + " ]; then echo MISSING_START; exit 2; fi; "
                    + "chmod +x " + shellQuote(REMOTE_ROOT + "/legado-box/bin/legado-box") + " " + shellQuote(startPath) + " 2>/dev/null || :; "
                    + "arg=" + shellQuote(safeMode) + "; "
                    + "if [ \"$arg\" = \"start-quiet\" ] && ! grep -q 'start-quiet)' " + shellQuote(startPath) + " 2>/dev/null; then arg=start; fi; "
                    + "( trap '' HUP; /bin/sh " + shellQuote(startPath) + " \"$arg\" ) </dev/null >/dev/null 2>&1 &";
            String out = execCommand(session, cmd, 8000);
            if (out != null && out.contains("MISSING_START")) {
                throw new IOException("Kindle 上未安装 LegadoBox，请先通过「安装 LegadoBox」完成部署");
            }
        } finally {
            try {
                session.disconnect();
            } catch (Exception ignored) {
            }
        }
    }

    private static String shellQuote(String path) {
        return "'" + path.replace("'", "'\"'\"'") + "'";
    }
}
