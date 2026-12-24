package md.numen.notes;

import static org.junit.Assert.assertEquals;

import android.app.Activity;
import android.hardware.biometrics.BiometricPrompt;
import md.numen.notes.ScreenLock.Outcome;
import org.junit.Test;

public class ScreenLockTest {

    @Test
    public void readsAClosedPromptAsCanceled() {
        assertEquals(Outcome.CANCELED, ScreenLock.getPromptOutcome(BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED));
        assertEquals(Outcome.CANCELED, ScreenLock.getPromptOutcome(BiometricPrompt.BIOMETRIC_ERROR_CANCELED));
    }

    @Test
    public void readsEveryOtherErrorOfThePromptAsFailed() {
        int[] errors = {
            BiometricPrompt.BIOMETRIC_ERROR_HW_UNAVAILABLE,
            BiometricPrompt.BIOMETRIC_ERROR_UNABLE_TO_PROCESS,
            BiometricPrompt.BIOMETRIC_ERROR_TIMEOUT,
            BiometricPrompt.BIOMETRIC_ERROR_NO_SPACE,
            BiometricPrompt.BIOMETRIC_ERROR_LOCKOUT,
            BiometricPrompt.BIOMETRIC_ERROR_VENDOR,
            BiometricPrompt.BIOMETRIC_ERROR_LOCKOUT_PERMANENT,
            BiometricPrompt.BIOMETRIC_ERROR_NO_BIOMETRICS,
            BiometricPrompt.BIOMETRIC_ERROR_HW_NOT_PRESENT,
            BiometricPrompt.BIOMETRIC_ERROR_NO_DEVICE_CREDENTIAL,
            BiometricPrompt.BIOMETRIC_ERROR_SECURITY_UPDATE_REQUIRED,
        };
        for (int error : errors) {
            assertEquals("error " + error, Outcome.FAILED, ScreenLock.getPromptOutcome(error));
        }
    }

    @Test
    public void readsTheResultOfTheConfirmScreen() {
        assertEquals(Outcome.PASSED, ScreenLock.getConfirmOutcome(Activity.RESULT_OK));
        assertEquals(Outcome.CANCELED, ScreenLock.getConfirmOutcome(Activity.RESULT_CANCELED));
        assertEquals(Outcome.FAILED, ScreenLock.getConfirmOutcome(Activity.RESULT_FIRST_USER));
    }
}
