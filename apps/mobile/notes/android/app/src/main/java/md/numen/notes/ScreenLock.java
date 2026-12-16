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
 * Asks the person for the screen lock of the phone: the fingerprint or the PIN, pattern or password. Passing it lets
 * the key of the recovery words be used for {@link RecoveryWordsVault#LOCK_SECONDS} seconds.
 */
final class ScreenLock {
    /** What becomes of one request for the screen lock. */
    interface Answer {
        void pass();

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
                answer.fail(reason == null ? "the screen lock did not pass" : reason.toString());
            }
        });
    }

    /** The screen that asks for the PIN, pattern or password before API 30, or null on a phone with no screen lock. */
    @SuppressWarnings("deprecation")
    static Intent createConfirmIntent(Context context) {
        KeyguardManager keyguard = (KeyguardManager) context.getSystemService(Context.KEYGUARD_SERVICE);
        return keyguard == null ? null : keyguard.createConfirmDeviceCredentialIntent(TITLE, DESCRIPTION);
    }
}
