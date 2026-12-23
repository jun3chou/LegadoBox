package cn.legadobox.companion.reader;

import static org.junit.Assert.*;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.charset.StandardCharsets;
import java.util.*;
import org.json.JSONObject;
import org.junit.Test;

public class NativeCompatibilityTest {
    @Test public void normalizedBodyMatchesKindle() throws Exception {
        Path dir = Files.createTempDirectory("txt");
        Path src = dir.resolve("original"), dest = dir.resolve("body");
        String expected = "标题\n中文\n换行\n正文";
        try {
            for (String cs : Arrays.asList("UTF-8","UTF-16BE","UTF-16LE","GB18030")) {
                String text = (cs.equals("GB18030") ? "" : "\ufeff") + "标题\r\n中文\r换行\f正文";
                Files.write(src,text.getBytes(cs));
                TxtReader.normalize(src.toFile(),dest.toFile(),NativeReaderData.id(expected));
                assertArrayEquals(expected.getBytes(StandardCharsets.UTF_8),Files.readAllBytes(dest));
            }
            assertEquals("a430d84680aabd0b",ReaderAnchors.fingerprint("hello".getBytes(StandardCharsets.UTF_8)));
            assertThrows(java.io.IOException.class, () -> TxtReader.normalize(src.toFile(),dest.toFile(),"bad"));
        } finally {
            Files.deleteIfExists(src);
            Files.deleteIfExists(dest);
            Files.deleteIfExists(dir);
        }
    }
}
