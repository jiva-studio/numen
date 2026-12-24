package md.numen.notes;

import android.annotation.TargetApi;
import android.app.Activity;
import android.app.KeyguardManager;
import android.content.Context;
import android.content.Intent;
import android.hardware.biometrics.BiometricManager;
import android.hardware.biometrics.BiometricPrompt;
import android.os.Build;
import android.os.CancellationSignal;
import java.util.concurrent.Executor;

/**
 * Asks the person for the screen lock of the phone: the fingerprint or the PIN, pattern or password. The page shows
 * the recovery words the core keeps only after it passed.
 */
final class ScreenLock {
    /** How a request for the screen lock ended. */
    enum Outcome {
        PASSED,
        CANCELED,
        FAILED
    }

    /** What becomes of one request for the screen lock. */
    interface Answer {
        void pass();

        void cancel();

        void fail(String reason);
    }

    static final String TITLE = "Recovery words";
    static final String DESCRIPTION = "Unlock to use the recovery words of your identity";

    private ScreenLock() {}

    /** Whether the phone has a screen lock to ask for. */
    static boolean isSet(Context context) {
        KeyguardManager keyguard = (KeyguardManager) context.getSystemService(Context.KEYGUARD_SERVICE);
        return keyguard != null && keyguard.isDeviceSecure();
    }

    /** Asks for the screen lock with the system prompt of API 30 and later. */
    @TargetApi(Build.VERSION_CODES.R)
    static void ask(Activity activity, Executor executor, Answer answer) {
        BiometricPrompt prompt = new BiometricPrompt.Builder(activity)
                .setTitle(TITLE)
                .setDescription(DESCRIPTION)
                .setAllowedAuthenticators(
                        BiometricManager.Authenticators.BIOMETRIC_STRONG
                                | BiometricManager.Authenticators.DEVICE_CREDENTIAL)
                .build();
        prompt.authenticate(new CancellationSignal(), executor, new BiometricPrompt.AuthenticationCallback() {
            @Override
            public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
                answer.pass();
            }

            @Override
            public void onAuthenticationError(int code, CharSequence reason) {
                if (getPromptOutcome(code) == Outcome.CANCELED) {
                    answer.cancel();
                    return;
                }
                answer.fail(reason == null ? "the screen lock did not pass" : reason.toString());
            }
        });
    }

    /**
     * Reads an error code of the system prompt. The system ends the prompt with BIOMETRIC_ERROR_CANCELED when, for
     * example, the phone is locked or another user takes over: nobody failed to unlock it.
     */
    @TargetApi(Build.VERSION_CODES.P)
    static Outcome getPromptOutcome(int errorCode) {
        return switch (errorCode) {
            case BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED, BiometricPrompt.BIOMETRIC_ERROR_CANCELED ->
                    Outcome.CANCELED;
            default -> Outcome.FAILED;
        };
    }

    /** Reads the result code of the screen of createConfirmIntent. */
    static Outcome getConfirmOutcome(int resultCode) {
        return switch (resultCode) {
            case Activity.RESULT_OK -> Outcome.PASSED;
            case Activity.RESULT_CANCELED -> Outcome.CANCELED;
            default -> Outcome.FAILED;
        };
    }

    /** The screen that asks for the PIN, pattern or password before API 30, or null on a phone with no screen lock. */
    @SuppressWarnings("deprecation")
    static Intent createConfirmIntent(Context context) {
        KeyguardManager keyguard = (KeyguardManager) context.getSystemService(Context.KEYGUARD_SERVICE);
        return keyguard == null ? null : keyguard.createConfirmDeviceCredentialIntent(TITLE, DESCRIPTION);
    }
}
