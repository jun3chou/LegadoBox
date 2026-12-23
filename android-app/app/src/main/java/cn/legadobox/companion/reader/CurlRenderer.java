package cn.legadobox.companion.reader;

import android.graphics.Bitmap;
import android.graphics.SurfaceTexture;
import android.opengl.EGL14;
import android.opengl.EGLConfig;
import android.opengl.EGLContext;
import android.opengl.EGLDisplay;
import android.opengl.EGLSurface;
import android.opengl.GLUtils;
import android.os.Handler;
import android.os.HandlerThread;
import android.util.Log;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;

import static android.opengl.GLES20.*;

/** Owns one EGL context on a sleeping worker. No render loop or UI-thread readback. */
final class CurlRenderer {
    interface Listener {
        void onError();
    }

    private static final String VERTEX = """
        attribute vec2 xy;
        attribute vec2 uv;
        attribute vec2 bend;
        varying highp vec2 tex;
        varying highp vec2 screen;
        varying highp vec2 surface;
        void main() {
            screen = xy;
            tex = uv;
            surface = bend;
            gl_Position = vec4(2.0*xy.x-1.0, 1.0-2.0*xy.y, 0.0, 1.0);
        }
        """;

    private static final String FRAGMENT = """
        precision highp float;
        varying vec2 tex;
        varying vec2 screen;
        varying vec2 surface;
        uniform sampler2D page;
        uniform sampler2D stationary;
        uniform sampler2D wallpaper;
        uniform bool textured;
        uniform vec4 fold;    // normal.xy, axis, radius
        uniform vec4 bounds;  // header end, footer start, aspect, reverse
        uniform vec4 paper;   // RGB and dark mode
        uniform float under;
        void main() {
            if (min(tex.x,tex.y)<0.0 || max(tex.x,tex.y)>1.0) discard;
            // Shade the continuous sheet all the way to the physical edges. Status glyphs
            // are sampled in screen space, never duplicated in the folded page texture.
            bool margin = screen.y < bounds.x || screen.y >= bounds.y;
            bool sourceMargin = tex.y < bounds.x || tex.y >= bounds.y;
            // The mesh already reverses the UVs on the back. Sample the same
            // clean paper there and across both margins, without moving the HUD.
            vec3 sheet = textured ? texture2D(wallpaper,tex).rgb : paper.rgb;
            vec3 ink = sourceMargin || margin ? sheet : texture2D(page,tex).rgb;
            float r = fold.w;
            float light = 1.0-0.58*paper.a;
            float lift = smoothstep(0.0,0.045,r);
            if (under>0.5) {
                // The shadow always falls on the page to the right of the spine.
                vec2 q = vec2(screen.x,screen.y*bounds.z);
                float dist = max(0.0,dot(q,fold.xy)-fold.z-r);
                float occlusion = exp(-dist/(0.003+r*0.60));
                float shadow = lift*(0.29*occlusion + 0.10*occlusion*occlusion);
                if (bounds.w < 0.5 && !margin) {
                    // Forward: leave the target text in WebView. Only tint its shadow.
                    gl_FragColor = vec4(0.0,0.0,0.0,shadow);
                    return;
                }
                ink *= 1.0 - shadow;
            } else {
                // Backward: the previous page unrolls over the current one. Its flat
                // portion punches through to the exact WebView pixels kept after release.
                if (bounds.w > 0.5 && !margin && surface.x <= 0.0001) {
                    gl_FragColor = vec4(0.0);
                    return;
                }
                float a = surface.x;
                float z = surface.y;
                float facing = cos(a);
                float back = smoothstep(-0.06,0.0,-facing);
                vec3 verso = mix(sheet,ink,0.15);
                ink = mix(ink,verso,back);
                float ridge = sin(a);
                float sheen = exp(-pow(abs(a-1.94)*4.8,2.0));
                float rim = exp(-pow(abs(a-1.57)*8.0,2.0));
                float shade = 0.22*ridge*ridge + 0.06*rim;
                float highlight = 0.21*sheen + 0.06*back;
                float falloff = exp(-z/(0.012+2.3*r));
                ink *= 1.0 - lift*(shade*(0.42+0.58*falloff)+0.04*back);
                ink += vec3(lift*highlight*light*falloff);
            }
            if (margin) {
                vec3 fixedInk = texture2D(stationary,screen).rgb;
                vec3 base = textured ? texture2D(wallpaper,screen).rgb : paper.rgb;
                vec3 lighting = ink - base;
                float contrast = length(fixedInk - base);
                ink = fixedInk + lighting * (1.0-smoothstep(0.18,0.62,contrast));
            }
            gl_FragColor = vec4(ink,1.0);
        }
        """;

    private final HandlerThread thread = new HandlerThread("ReaderCurl");
    private final Handler work;
    private final Listener listener;
    private final FloatBuffer strip = buffer(CurlMesh.VERTICES * CurlMesh.STRIDE);
    private final FloatBuffer quad = buffer(24);
    private final CurlMesh mesh = new CurlMesh();
    private final int[] textures = new int[3];
    private final Bitmap[] uploaded = new Bitmap[2];
    private final int[] versions = new int[2];
    private EGLDisplay display = EGL14.EGL_NO_DISPLAY;
    private EGLContext context = EGL14.EGL_NO_CONTEXT;
    private EGLSurface surface = EGL14.EGL_NO_SURFACE;
    private int program, fold, bounds, paper, under, textured;
    private volatile String cachedPaper;
    private volatile boolean failed;
    private volatile long generation;
    private boolean closed;

    private static FloatBuffer buffer(int size) {
        return ByteBuffer.allocateDirect(size * 4).order(ByteOrder.nativeOrder()).asFloatBuffer();
    }

    CurlRenderer(SurfaceTexture target, Listener listener) {
        this.listener = listener;
        thread.start();
        work = new Handler(thread.getLooper());
        work.post(() -> {
            try { init(target); } catch (RuntimeException e) { fail(e); }
        });
    }

    private void fail(RuntimeException e) {
        failed = true;
        Log.w("LBReader", "Using native slide fallback", e);
        listener.onError();
    }

    private static void require(boolean ok, String reason) {
        if (!ok) throw new IllegalStateException(reason);
    }

    private static int compile(int type, String source) {
        int shader = glCreateShader(type);
        glShaderSource(shader, source);
        glCompileShader(shader);
        int[] status = new int[1];
        glGetShaderiv(shader, GL_COMPILE_STATUS, status, 0);
        if (status[0] != GL_TRUE) throw new IllegalStateException(glGetShaderInfoLog(shader));
        return shader;
    }

    private void init(SurfaceTexture target) {
        display = EGL14.eglGetDisplay(EGL14.EGL_DEFAULT_DISPLAY);
        int[] count = new int[1];
        require(EGL14.eglInitialize(display, null, 0, null, 0), "EGL init");
        int[] attrs = {EGL14.EGL_SURFACE_TYPE, EGL14.EGL_WINDOW_BIT,
                EGL14.EGL_RENDERABLE_TYPE, EGL14.EGL_OPENGL_ES2_BIT,
                EGL14.EGL_RED_SIZE, 8, EGL14.EGL_GREEN_SIZE, 8, EGL14.EGL_BLUE_SIZE, 8, EGL14.EGL_ALPHA_SIZE, 8,
                EGL14.EGL_NONE};
        EGLConfig[] configs = new EGLConfig[1];
        require(EGL14.eglChooseConfig(display, attrs, 0, configs, 0, 1, count, 0) && count[0] > 0, "EGL config");
        context = EGL14.eglCreateContext(display, configs[0], EGL14.EGL_NO_CONTEXT,
                new int[]{EGL14.EGL_CONTEXT_CLIENT_VERSION, 2, EGL14.EGL_NONE}, 0);
        surface = EGL14.eglCreateWindowSurface(display, configs[0], target, new int[]{EGL14.EGL_NONE}, 0);
        require(EGL14.eglMakeCurrent(display, surface, surface, context), "EGL current");
        program = glCreateProgram();
        for (int s : new int[]{compile(GL_VERTEX_SHADER, VERTEX), compile(GL_FRAGMENT_SHADER, FRAGMENT)}) {
            glAttachShader(program, s);
            glDeleteShader(s);
        }
        glBindAttribLocation(program, 0, "xy");
        glBindAttribLocation(program, 1, "uv");
        glBindAttribLocation(program, 2, "bend");
        glLinkProgram(program);
        glGetProgramiv(program, GL_LINK_STATUS, count, 0);
        if (count[0] != GL_TRUE) throw new IllegalStateException(glGetProgramInfoLog(program));
        glUseProgram(program);
        // Transparent fragments must replace the base quad, not blend with it.
        glDisable(GL_BLEND);
        glUniform1i(glGetUniformLocation(program, "page"), 0);
        glUniform1i(glGetUniformLocation(program, "stationary"), 1);
        glUniform1i(glGetUniformLocation(program, "wallpaper"), 2);
        textured = glGetUniformLocation(program, "textured");
        fold = glGetUniformLocation(program, "fold");
        paper = glGetUniformLocation(program, "paper");
        bounds = glGetUniformLocation(program, "bounds");
        under = glGetUniformLocation(program, "under");
        for (int i = 0; i < 3; i++) glEnableVertexAttribArray(i);
        glGenTextures(textures.length, textures, 0);
        for (int tex : textures) {
            glBindTexture(GL_TEXTURE_2D, tex);
            glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
            glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
            glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
            glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
        }
        // Keep sampler 2 complete even when the first turn uses a solid theme.
        glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA, 1, 1, 0, GL_RGBA, GL_UNSIGNED_BYTE, null);
        quad.put(new float[]{0,0,0,0,0,0, 1,0,1,0,0,0, 0,1,0,1,0,0, 1,1,1,1,0,0}).flip();
        Log.d("LBReader", "Curl GLES ready");
    }

    boolean hasPaper(String key) {
        return key.equals(cachedPaper);
    }

    private void bindPaper(String key, Bitmap snapshot) {
        glActiveTexture(GL_TEXTURE2);
        glBindTexture(GL_TEXTURE_2D, textures[2]);
        if (key == null && cachedPaper != null) {
            cachedPaper = null;
            glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA, 1, 1, 0, GL_RGBA, GL_UNSIGNED_BYTE, null);
        } else if (key != null && !hasPaper(key) && snapshot != null) {
            cachedPaper = null;
            GLUtils.texImage2D(GL_TEXTURE_2D, 0, snapshot, 0);
            require(glGetError() == GL_NO_ERROR, "Wallpaper upload");
            cachedPaper = key;
        }
        glUniform1i(textured, key != null && hasPaper(key) ? 1 : 0);
    }

    private void bind(int slot, Bitmap bitmap) {
        glBindTexture(GL_TEXTURE_2D, textures[slot]);
        if (uploaded[slot] != bitmap || versions[slot] != bitmap.getGenerationId()) {
            synchronized (bitmap) {
                GLUtils.texImage2D(GL_TEXTURE_2D, 0, bitmap, 0);
                versions[slot] = bitmap.getGenerationId();
                uploaded[slot] = bitmap;
            }
            require(glGetError() == GL_NO_ERROR, "Page texture upload");
        }
    }

    private void draw(FloatBuffer data, int count) {
        for (int i = 0; i < 3; i++) {
            data.position(i * 2);
            glVertexAttribPointer(i, 2, GL_FLOAT, false, CurlMesh.STRIDE * 4, data);
        }
        glDrawArrays(GL_TRIANGLE_STRIP, 0, count);
    }

    void cancel() {
        ++generation;
    }

    void render(Bitmap current, Bitmap target, int top, int bottom, float p, float y, float dy,
                boolean reverse, int color, boolean dark, String paperKey, Bitmap paperSnapshot,
                Runnable firstSwap) {
        if (failed || closed) return;
        long request = ++generation;
        work.post(() -> {
            if (request != generation || failed) return;
            try {
                int w = current.getWidth(), h = current.getHeight();
                mesh.set(p, y, dy, (float) h / w, reverse);
                mesh.write(strip);
                glViewport(0, 0, w, h);
                glUniform4f(fold, mesh.nx, mesh.ny, mesh.axis, mesh.radius);
                glUniform4f(bounds, (float) top / h, (float) bottom / h, mesh.aspect, reverse ? 1 : 0);
                glUniform4f(paper, ((color >> 16) & 255) / 255f, ((color >> 8) & 255) / 255f,
                        (color & 255) / 255f, dark ? 1 : 0);
                // The two CPU buffers exchange roles on commit. Keep each texture with its bitmap.
                int active = uploaded[1] == current || (target != null && uploaded[0] == target) ? 1 : 0;
                bindPaper(paperKey, paperSnapshot);
                glActiveTexture(GL_TEXTURE1);
                bind(active, current);
                glActiveTexture(GL_TEXTURE0);
                // On a return, keep the current page underneath. The visible
                // back of the moving leaf must use the previous page's ink.
                glBindTexture(GL_TEXTURE_2D, textures[active]);
                glUniform1f(under, 1);
                draw(quad, 4);
                if (reverse) bind(1 - active, target);
                glUniform1f(under, 0);
                draw(strip, CurlMesh.VERTICES);
                require(EGL14.eglSwapBuffers(display, surface), "EGL swap");
                if (firstSwap != null && request == generation) firstSwap.run();
            } catch (RuntimeException e) { fail(e); }
        });
    }

    void close(SurfaceTexture target) {
        if (closed) return;
        closed = true;
        cancel();
        work.post(() -> {
            if (display != EGL14.EGL_NO_DISPLAY) {
                EGL14.eglMakeCurrent(display, EGL14.EGL_NO_SURFACE, EGL14.EGL_NO_SURFACE, EGL14.EGL_NO_CONTEXT);
                if (surface != EGL14.EGL_NO_SURFACE) EGL14.eglDestroySurface(display, surface);
                if (context != EGL14.EGL_NO_CONTEXT) EGL14.eglDestroyContext(display, context);
                EGL14.eglTerminate(display);
                EGL14.eglReleaseThread();
            }
            target.release();
            thread.quitSafely();
        });
    }
}
