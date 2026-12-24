package cn.legadobox.companion.reader;

/** Only the automatic refresh on return to this shelf shares the reader's work.
 * No timers: a manual refresh, another device or a new foreground session can retry. */
final class ReaderExitSync {
    private final String device, book;
    private final boolean withKindle;

    ReaderExitSync(String device, String book, boolean withKindle) {
        this.device = device;
        this.book = book;
        this.withKindle = withKindle;
    }

    String skip(String deviceId, boolean manual, boolean online) {
        if (manual || !device.equals(deviceId) || (online && !withKindle)) return "";
        return book;
    }
}
