package md.numen.notes;

import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.content.Context;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.PersistableBundle;

/**
 * Puts a text on the clipboard marked sensitive, so the system does not show it in its preview, and clears it a minute
 * later unless something else was copied since.
 */
final class SensitiveClipboard {
    static final long CLEAR_AFTER_MS = 60_000;

    /** The name of ClipDescription.EXTRA_IS_SENSITIVE, which API 33 added; earlier versions read the same name. */
    private static final String IS_SENSITIVE = "android.content.extra.IS_SENSITIVE";

    private static final String LABEL = "Numen recovery words";

    private SensitiveClipboard() {}

    static void copy(Context context, String text) {
        ClipboardManager clipboard = (ClipboardManager) context.getSystemService(Context.CLIPBOARD_SERVICE);
        if (clipboard == null) {
            throw new IllegalStateException("the phone has no clipboard");
        }
        ClipData clip = ClipData.newPlainText(LABEL, text);
        PersistableBundle extras = new PersistableBundle();
        extras.putBoolean(
                Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU ? ClipDescription.EXTRA_IS_SENSITIVE : IS_SENSITIVE,
                true);
        clip.getDescription().setExtras(extras);
        clipboard.setPrimaryClip(clip);
        new Handler(Looper.getMainLooper()).postDelayed(() -> clear(clipboard), CLEAR_AFTER_MS);
    }

    // An application that is not in front cannot read the clipboard on API 29 and later; the description is null then,
    // and the clipboard is cleared all the same.
    private static void clear(ClipboardManager clipboard) {
        ClipDescription current = clipboard.getPrimaryClipDescription();
        if (current != null && !LABEL.contentEquals(current.getLabel() == null ? "" : current.getLabel())) {
            return;
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            clipboard.clearPrimaryClip();
        } else {
            clipboard.setPrimaryClip(ClipData.newPlainText("", ""));
        }
    }
}
