package cn.legadobox.companion.remote;

/** Decisions independent of Android so that sleep, retries and routing can be tested locally. */
final class BlePolicy {
    private BlePolicy() {}

    private static final int[] RETRY_MS = {2_000, 5_000, 15_000, 30_000};

    static int delay(int attempt) {
        return attempt >= 0 && attempt < RETRY_MS.length ? RETRY_MS[attempt] : -1;
    }

    static boolean allowedPeer(String saved, String incoming) {
        return !incoming.isEmpty() && (saved.isEmpty() || saved.equals(incoming));
    }

    static boolean isIgnoredPeer(String ignored, String incoming) {
        return !ignored.isEmpty() && ignored.equals(incoming);
    }

    static boolean keep(boolean selected, boolean visible, boolean background) {
        return selected && (visible || background);
    }

    static boolean expired(long last, long now, int minutes) {
        return last > now || (minutes > 0 && (last <= 0 || now - last >= minutes * 60_000L));
    }

    static boolean useMedia(boolean ble, boolean ready, boolean interactive, boolean foreground, boolean media) {
        if (ble && (!ready || (interactive && foreground))) return false;
        return media || !interactive;
    }

    static int usage(String direction) {
        return "next".equals(direction) ? PageHid.NEXT :
                "prev".equals(direction) ? PageHid.PREVIOUS :
                "sleep".equals(direction) ? PageHid.POWER :
                "light_up".equals(direction) ? PageHid.LIGHT_UP :
                "light_down".equals(direction) ? PageHid.LIGHT_DOWN : 0;
    }
}
