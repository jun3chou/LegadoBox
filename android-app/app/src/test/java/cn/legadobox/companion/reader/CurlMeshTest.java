package cn.legadobox.companion.reader;

import org.junit.Test;
import java.nio.FloatBuffer;
import static org.junit.Assert.*;

public class CurlMeshTest {
    @Test public void horizontalMotionIsSymmetricAndStartsFlat() {
        for (float start : new float[]{120, 580, 1020}) {
            float prev = -1;
            for (float step = 0; step <= start; step += 5) {
                float a = CurlMesh.drag(start, start-step, 1, 1200);
                float b = CurlMesh.drag(1200-start, 1200-start+step, -1, 1200);
                assertEquals(a, b, 1e-6f);
                if (step == 0) assertEquals(0, a, 0);
                assertTrue(a >= prev && a <= 1);
                prev = a;
            }
        }
        CurlMesh m = new CurlMesh();
        for (float y : new float[]{0.36f, 0.5f, 0.64f}) {
            m.set(0.45f, y, 0, 2.2f, false);
            assertEquals(0, m.slope, 0);
            assertEquals(0.55f, m.axis + m.radius, 1e-5f);
        }
    }

    @Test public void curvedStripIsFiniteAndMirroredAcrossAllSizes() {
        CurlMesh m = new CurlMesh();
        FloatBuffer left = FloatBuffer.allocate(CurlMesh.VERTICES * 6);
        FloatBuffer right = FloatBuffer.allocate(left.capacity());
        for (float h : new float[]{0.45f, 1, 2.22f, 3}) {
            for (float y : new float[]{0,0.1f,0.5f,0.9f,1}) {
                for (int i = 0; i <= 100; i++) {
                    float p = i / 100f;
                    m.set(p, y, 0, h, false);
                    assertEquals(1, Math.hypot(m.nx, m.ny), 0.0001);
                    if (i == 0 || i == 100) {
                        assertEquals(0, m.radius, 0);
                        assertEquals(0, m.slope, 0);
                        assertEquals(1-p, m.axis, 0);
                    } else if (y < 0.2f) assertTrue(m.slope > 0);
                    else if (y > 0.8f) assertTrue(m.slope < 0);
                    m.write(left);
                    m.set(p, y, 0, h, true);
                    m.write(right);
                    assertEquals(left.capacity(), left.limit());
                    for (int j = 0; j < left.limit(); j++) {
                        assertTrue(Float.isFinite(left.get(j)));
                        boolean flip = j % 6 == 0 || j % 6 == 2;
                        assertEquals(flip ? 1-left.get(j) : left.get(j), right.get(j), 0.00001f);
                    }
                }
            }
        }
    }

    @Test public void flickAndDragCancellation() {
        assertFalse(CurlMesh.commit(0.18f, 0));
        assertFalse(CurlMesh.commit(0.65f, -1));
        assertFalse(CurlMesh.commit(0.01f, 1));
        assertTrue(CurlMesh.commit(0.08f, 1));
        assertTrue(CurlMesh.commit(0.4f, 0));
    }
}
