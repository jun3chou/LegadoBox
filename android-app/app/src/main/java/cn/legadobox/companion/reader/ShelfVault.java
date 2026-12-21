package cn.legadobox.companion.reader;

import android.content.Context;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.security.KeyStore;
import java.util.Arrays;
import javax.crypto.*;
import javax.crypto.spec.GCMParameterSpec;
import org.json.JSONObject;

/** One encrypted document for profiles and device links. Never export passwords to the view. */
final class ShelfVault {
    private static final String ALIAS = "legadobox.reader.webdav.v1";
    private final File file;
    private static final java.util.Set<String> enabledDevices=java.util.concurrent.ConcurrentHashMap.newKeySet();

    boolean enabled(String device) { return enabledDevices.contains(device); }

    private static void remember(JSONObject doc) throws Exception {
        JSONObject links=doc.getJSONObject("links"), profiles=doc.getJSONObject("profiles");
        java.util.Set<String> active=new java.util.HashSet<>();
        for (java.util.Iterator<String> i=links.keys();i.hasNext();) {
            String device=i.next();
            JSONObject cfg=profiles.optJSONObject(links.optString(device));
            if (cfg!=null && cfg.optBoolean("dual")) active.add(device);
        }
        enabledDevices.addAll(active);
        enabledDevices.retainAll(active);
    }

    ShelfVault(Context context) {
        file = new File(context.getNoBackupFilesDir(), "reader-dav.bin");
    }

    private SecretKey key() throws Exception {
        KeyStore store = KeyStore.getInstance("AndroidKeyStore");
        store.load(null);
        if (store.containsAlias(ALIAS)) return (SecretKey) store.getKey(ALIAS, null);
        KeyGenerator gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
        gen.init(new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
        return gen.generateKey();
    }

    JSONObject syncConfig(String device) throws Exception {
        JSONObject doc=load();
        String id=doc.getJSONObject("links").optString(device);
        JSONObject cfg=doc.getJSONObject("profiles").optJSONObject(id);
        if (cfg==null || !cfg.optBoolean("dual")) return null;
        return cfg;
    }

    JSONObject load() throws Exception {
        if (!file.isFile()) return new JSONObject().put("profiles", new JSONObject()).put("links", new JSONObject());
        byte[] data = Files.readAllBytes(file.toPath());
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.DECRYPT_MODE, key(), new GCMParameterSpec(128, data, 0, 12));
        JSONObject doc=new JSONObject(new String(cipher.doFinal(data, 12, data.length - 12), StandardCharsets.UTF_8));
        remember(doc);
        return doc;
    }

    void save(JSONObject profiles) throws Exception {
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.ENCRYPT_MODE, key());
        byte[] iv = cipher.getIV(), data = cipher.doFinal(profiles.toString().getBytes(StandardCharsets.UTF_8));
        byte[] out = Arrays.copyOf(iv, iv.length + data.length);
        System.arraycopy(data, 0, out, iv.length, data.length);
        LocalLibraryStore.writeAtomic(file, out);
        remember(profiles);
    }
}
