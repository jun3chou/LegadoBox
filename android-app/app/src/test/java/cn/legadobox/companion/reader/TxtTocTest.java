package cn.legadobox.companion.reader;

import static java.nio.charset.StandardCharsets.UTF_8;
import static org.junit.Assert.*;

import java.io.File;
import java.nio.charset.Charset;
import java.nio.file.Files;
import java.util.List;
import org.json.JSONArray;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;

public class TxtTocTest {
    @Rule public TemporaryFolder tmp = new TemporaryFolder();

    private JSONArray scan(String text, Charset charset) throws Exception {
        File file = tmp.newFile();
        Files.write(file.toPath(), text.getBytes(charset));
        return TxtReader.partToc(file);
    }

    @Test public void positionsUseRenderedParagraphsAndRawSearchBytes() throws Exception {
        String first = "书名\r\n \r\n第001章 起点\r\n    正文\r\n    第001章 起点\r\n";
        String text = first + "　第二章：抵达\r\n后记";
        for (Charset cs : List.of(UTF_8, Charset.forName("GB18030"), Charset.forName("UTF-16LE"),
                Charset.forName("UTF-16BE"))) {
            JSONArray rows = scan(text, cs);
            assertEquals(3, rows.length());
            assertEquals(1, rows.getJSONObject(0).getInt("paragraph"));
            assertEquals(4, rows.getJSONObject(1).getInt("paragraph"));
            assertEquals(first.getBytes(UTF_8).length, rows.getJSONObject(1).getInt("searchOffset"));
            assertEquals("第二章：抵达", rows.getJSONObject(1).getString("title"));
            assertEquals("后记", rows.getJSONObject(2).getString("title"));
        }
    }

    @Test public void titleAcrossCutAndContinuationThatLooksLikeTitle() throws Exception {
        String start = "第1章 开始\n";
        String prefix = start + "A".repeat(32768 - start.getBytes(UTF_8).length - 5) + "\n";
        JSONArray rows = scan(prefix + "第2章 跨界\n正文\n第3章 结尾", UTF_8);
        assertEquals(3, rows.length());
        assertEquals("第2章 跨界", rows.getJSONObject(1).getString("title"));
        assertEquals(0, rows.getJSONObject(1).getInt("index"));
        assertEquals(2, rows.getJSONObject(1).getInt("paragraph"));
        assertEquals(1, rows.getJSONObject(2).getInt("index"));
        assertEquals(2, rows.getJSONObject(2).getInt("paragraph"));
        rows = scan(prefix + "abcd" + "第9章 仅仅是正文\n第2章 结尾", UTF_8);
        assertEquals(2, rows.length());
        assertEquals("第2章 结尾", rows.getJSONObject(1).getString("title"));
    }

    @Test public void noReliableHeadingsKeepsParts() throws Exception {
        assertNull(scan("第一节课开始了\n第二节课也结束了\n第三章 写在正文中\n" + "长段落".repeat(30000), UTF_8));
        assertNull(scan("没有章节", UTF_8));
    }
}
