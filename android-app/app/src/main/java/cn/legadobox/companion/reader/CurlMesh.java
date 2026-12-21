package cn.legadobox.companion.reader;

import java.nio.FloatBuffer;

/** Orthographic paper strip in page-width units. The fold is sliced parallel to its axis. */
final class CurlMesh {
    static final int STEPS = 48;
    static final int VERTICES = (STEPS + 3) * 2;
    static final int STRIDE = 6; // screen xy, source uv, normal angle, elevation
    static final float ARC = 2.12f;
    private static final float TAIL = (float) Math.cos(ARC);

    float progress, slope, radius, axis, nx, ny, aspect;

    static float clamp(float v) { return Math.max(0, Math.min(1, v)); }

    static float drag(float start, float current, int dir, float width) {
        float remaining = dir > 0 ? start : width - start;
        return clamp(dir * (start - current) / Math.max(width * 0.70f, remaining));
    }

    static boolean commit(float progress, float velocity) {
        // Signed in pages/second. A deliberate flick back overrides distance.
        if (velocity < -0.65f) return false;
        return progress >= 0.25f || (progress > 0.035f && velocity > 0.55f);
    }

    void set(float p, float startY, float deltaY, float aspect, boolean reverse) {
        this.aspect = aspect;
        // Keep the spine on the left. The exposed side of the ridge changes
        // on return, so its slope must change too for the grabbed corner to lead.
        progress = reverse ? 1f - clamp(p) : clamp(p);
        float lift = (float) Math.sin(Math.PI * progress);
        if (progress == 1) lift = 0;
        // Flat middle band, smoothly increasing corner pull towards the two ends.
        float y = clamp(startY);
        float corner = clamp((Math.abs(y - 0.5f) - 0.15f) / 0.35f);
        corner = Math.copySign(corner * (2 - corner), y - 0.5f);
        float tilt = Math.max(-0.72f, Math.min(0.72f, -corner * 0.46f + deltaY * 0.72f));
        slope = (reverse ? -tilt : tilt) * lift / Math.max(1, aspect * 0.62f);
        nx = 1f / (float) Math.hypot(1, slope);
        ny = -slope * nx;
        radius = 0.094f * lift;
        // Anchor the visible ridge at the grab height. No initial offset at either edge.
        axis = (1 - progress) * nx + y * aspect * ny - radius;
    }

    void write(FloatBuffer out) {
        out.clear();
        float reach = 2f + aspect;
        strip(out, -reach, -reach, 0, 0, reach);
        for (int i = 0; i <= STEPS; i++) {
            float angle = ARC * i / STEPS;
            float z = radius * (1 - (float) Math.cos(angle));
            strip(out, axis + radius * angle, axis + radius * (float) Math.sin(angle), angle, z, reach);
        }
        float rest = reach - axis - radius * ARC;
        strip(out, reach, axis + radius * (float) Math.sin(ARC) + rest * TAIL,
                ARC, radius * (1 - TAIL) + rest * (float) Math.sin(ARC), reach);
        out.flip();
    }

    private void strip(FloatBuffer out, float source, float screen, float angle, float z, float reach) {
        for (int sign = -1; sign <= 1; sign += 2) {
            float tangent = sign * reach;
            float x = nx * screen - ny * tangent;
            float u = nx * source - ny * tangent;
            out.put(x).put((ny * screen + nx * tangent) / aspect);
            out.put(u).put((ny * source + nx * tangent) / aspect);
            out.put(angle).put(z);
        }
    }
}
