package cn.legadobox.companion.remote;

import java.util.Arrays;

/** HID over GATT. Report ID is in the 0x2908 descriptor, never in a notification. */
final class PageHid {
    static final int COMPANY = 0x0171;
    static final int REPORT_ID = 1;
    static final int PREVIOUS = 0x4b;
    static final int NEXT = 0x4e;
    static final int POWER = 0x30;
    static final int LIGHT_UP = 0x6f;
    static final int LIGHT_DOWN = 0x70;

    // Kindle discovery uses big-endian product ID, Device Information uses little endian.
    static byte[] product() { return new byte[]{0x04, 0x43}; }
    static byte[] pnp() { return new byte[]{1, 0x71, 1, 0x43, 4, 0, 1}; }

    static byte[] map() {
        return new byte[]{
            5, 1, 9, 6, (byte) 0xa1, 1, (byte) 0x85, REPORT_ID, // Keyboard, Application
            5, 7, 0x19, (byte) 0xe0, 0x29, (byte) 0xe7, 0x15, 0, 0x25, 1,
            0x75, 1, (byte) 0x95, 8, (byte) 0x81, 2,            // Modifier bits
            0x75, 8, (byte) 0x95, 1, (byte) 0x81, 1,            // Reserved
            0x15, 0, 0x25, 0x65, 5, 7, 0x19, 0, 0x29, 0x65,
            (byte) 0x95, 6, (byte) 0x81, 0,                    // Six key slots
            5, 0x0c, 0x15, 0, 0x26, (byte) 0xff, 3, 0x19, 0, 0x2a, (byte) 0xff, 3,
            0x75, 16, (byte) 0x95, 1, (byte) 0x81, 0,          // Brightness (consumer)
            (byte) 0xc0
        };
    }

    static byte[] report(int usage) {
        byte[] out = new byte[10];
        switch (usage) {
            case 0 -> { }
            case PREVIOUS, NEXT -> out[2] = (byte) usage;
            case POWER, LIGHT_UP, LIGHT_DOWN -> out[8] = (byte) usage;
            default -> throw new IllegalArgumentException();
        }
        return out;
    }

    static boolean canResume(boolean bonded, boolean freshLink, String saved, String current,
                             int oldHandle, int handle) {
        return bonded && freshLink && !saved.isEmpty() && saved.equals(current)
                && oldHandle == handle && handle > 0 && handle <= 255;
    }

    static byte[] read(byte[] value, int offset) {
        if (offset < 0 || offset > value.length) return null;
        return Arrays.copyOfRange(value, offset, value.length);
    }

    static boolean validSubscription(byte[] value) {
        return value != null && value.length == 2 && (value[0] == 0 || value[0] == 1) && value[1] == 0;
    }

    // Only one press/release pair may be in flight. Never replay a page after reconnect.
    static final class Sender {
        private int pressed;
        private boolean releasing;

        boolean busy() { return pressed != 0; }

        byte[] press(int key) {
            if (busy() || key == 0) return null;
            byte[] out = report(key);
            pressed = key;
            return out;
        }

        byte[] current() { return report(releasing ? 0 : pressed); }

        int acknowledged() {
            if (!busy()) return 0;
            if (!releasing) {
                releasing = true;
                return 0;
            }
            int sent = pressed;
            reset();
            return sent;
        }

        void reset() {
            pressed = 0;
            releasing = false;
        }
    }
}
