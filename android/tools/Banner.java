// SPDX-License-Identifier: MIT
// Renders the 320x180 dp launcher banner (at xhdpi, 640x360 px) so it
// carries a real wordmark. Run: java tools/Banner.java out.png
import java.awt.*;
import java.awt.image.BufferedImage;
import java.io.File;
import javax.imageio.ImageIO;

public class Banner {
    public static void main(String[] a) throws Exception {
        int w = 640, h = 360;
        BufferedImage img = new BufferedImage(w, h, BufferedImage.TYPE_INT_RGB);
        Graphics2D g = img.createGraphics();
        g.setRenderingHint(RenderingHints.KEY_ANTIALIASING, RenderingHints.VALUE_ANTIALIAS_ON);
        g.setRenderingHint(RenderingHints.KEY_TEXT_ANTIALIASING, RenderingHints.VALUE_TEXT_ANTIALIAS_ON);
        g.setColor(new Color(0x0B0D10)); g.fillRect(0, 0, w, h);

        // Rack mark.
        int rx = 64, ry = 92, rw = 112, rh = 176;
        g.setColor(new Color(0x9AA4B2)); g.setStroke(new BasicStroke(8)); g.drawRect(rx, ry, rw, rh);
        Color[] led = {new Color(0x3FB8A8), new Color(0x3FB8A8), new Color(0xF0B429)};
        for (int i = 0; i < 3; i++) {
            int y = ry + 18 + i * 50;
            g.setColor(new Color(0x1A1E24)); g.fillRect(rx + 16, y, rw - 32, 34);
            g.setColor(led[i]); g.fillRect(rx + 26, y + 11, 12, 12);
            g.setColor(new Color(0x5A6470)); g.fillRect(rx + 48, y + 15, 40, 4);
        }

        // Wordmark and tagline.
        Font f = pick(Font.BOLD, 74);
        g.setFont(f); g.setColor(new Color(0xE8EAED));
        g.drawString("RackLume", 214, 190);
        g.setFont(pick(Font.PLAIN, 26)); g.setColor(new Color(0x9AA4B2));
        g.drawString("temperatures · servers · network", 218, 236);

        // Heat strip.
        int[] heat = {0x3FB8A8, 0x7CC46A, 0x7CC46A, 0xF0B429, 0x7CC46A, 0x3FB8A8, 0x7CC46A, 0x3FB8A8};
        for (int i = 0; i < heat.length; i++) { g.setColor(new Color(heat[i])); g.fillRect(218 + i * 46, 264, 40, 8); }
        g.dispose();
        ImageIO.write(img, "png", new File(a[0]));
    }

    static Font pick(int style, int size) {
        String[] names = {"IBM Plex Sans Condensed", "Roboto Condensed", "DejaVu Sans Condensed", "Liberation Sans Narrow", "SansSerif"};
        java.util.Set<String> have = new java.util.HashSet<>(java.util.Arrays.asList(GraphicsEnvironment.getLocalGraphicsEnvironment().getAvailableFontFamilyNames()));
        for (String n : names) if (have.contains(n)) return new Font(n, style, size);
        return new Font(Font.SANS_SERIF, style, size);
    }
}
