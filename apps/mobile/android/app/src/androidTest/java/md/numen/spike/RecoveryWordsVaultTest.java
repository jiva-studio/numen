package md.numen.spike;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import android.app.UiAutomation;
import android.content.Context;
import android.os.ParcelFileDescriptor;
import androidx.test.ext.junit.runners.AndroidJUnit4;
import androidx.test.platform.app.InstrumentationRegistry;
import java.io.File;
import java.io.FileInputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;

/**
 * Runs on an emulator or a device. The words are sealed under a key of the Android Keystore that needs the screen lock;
 * the test sets a PIN and passes it through the lock settings service, which hands the Keystore the same proof a person
 * gives at the lock screen. No fingerprint is needed.
 */
@RunWith(AndroidJUnit4.class)
public class RecoveryWordsVaultTest {
    private static final String PIN = "4321";
    private static final String WORDS =
            "legal winner thank year wave sausage worth useful cactus lemon orbit yellow";

    private Context context;
    private RecoveryWordsVault vault;

    @Before
    public void setUp() throws Exception {
        context = InstrumentationRegistry.getInstrumentation().getTargetContext();
        runShell("locksettings set-pin " + PIN);
        vault = new RecoveryWordsVault(context);
        vault.delete();
    }

    @After
    public void tearDown() throws Exception {
        vault.delete();
        runShell("locksettings clear --old " + PIN);
    }

    @Test
    public void aPhoneWithNoSavedWordsHasNone() throws Exception {
        assertFalse(vault.has());
    }

    @Test
    public void theWordsAreReadBackAfterTheScreenLockPassed() throws Exception {
        passScreenLock();
        vault.save(WORDS);

        passScreenLock();

        assertTrue(vault.has());
        assertEquals(WORDS, vault.read());
    }

    @Test
    public void theWordsSurviveANewVault() throws Exception {
        passScreenLock();
        vault.save(WORDS);

        passScreenLock();

        assertEquals(WORDS, new RecoveryWordsVault(context).read());
    }

    @Test
    public void deletedWordsAreGone() throws Exception {
        passScreenLock();
        vault.save(WORDS);

        vault.delete();

        assertFalse(vault.has());
    }

    @Test
    public void noFileOfTheApplicationHoldsTheWordsInPlainText() throws Exception {
        passScreenLock();
        vault.save(WORDS);

        assertFalse(anyFileHolds(context.getFilesDir(), "sausage"));
        assertFalse(anyFileHolds(context.getDataDir(), "sausage"));
    }

    private static void passScreenLock() throws Exception {
        runShell("locksettings verify --old " + PIN);
    }

    private static void runShell(String command) throws Exception {
        UiAutomation automation = InstrumentationRegistry.getInstrumentation().getUiAutomation();
        ParcelFileDescriptor output = automation.executeShellCommand(command);
        try (InputStream in = new FileInputStream(output.getFileDescriptor())) {
            byte[] buffer = new byte[4096];
            while (in.read(buffer) >= 0) {
                // The command ends when its output is read to the end.
            }
        } finally {
            output.close();
        }
    }

    private static boolean anyFileHolds(File folder, String text) throws Exception {
        File[] files = folder.listFiles();
        if (files == null) {
            return false;
        }
        for (File file : files) {
            if (file.isDirectory() && anyFileHolds(file, text)) {
                return true;
            }
            if (file.isFile()
                    && new String(Files.readAllBytes(file.toPath()), StandardCharsets.ISO_8859_1).contains(text)) {
                return true;
            }
        }
        return false;
    }
}
