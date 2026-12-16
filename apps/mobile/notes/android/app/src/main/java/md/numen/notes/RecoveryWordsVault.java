package md.numen.notes;

import android.app.KeyguardManager;
import android.content.Context;
import android.os.Build;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyPermanentlyInvalidatedException;
import android.security.keystore.KeyProperties;
import android.security.keystore.UserNotAuthenticatedException;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.KeyFactory;
import java.security.KeyPairGenerator;
import java.security.KeyStore;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.spec.MGF1ParameterSpec;
import java.security.spec.X509EncodedKeySpec;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.OAEPParameterSpec;
import javax.crypto.spec.PSource;
import javax.crypto.spec.SecretKeySpec;

/**
 * The recovery words of the identity, kept as a file under the application's own folder. The words are sealed with a
 * new AES-256-GCM key, and that key is sealed with the public half of an RSA key pair of the Android Keystore. Sealing
 * needs only the public key, so {@link #save} never asks for the screen lock. On a phone with a screen lock the private
 * key can be used only for {@link #LOCK_SECONDS} seconds after the screen lock passed, so {@link #read} throws
 * {@link UserNotAuthenticatedException} outside that window; on a phone with no screen lock the pair needs none. The
 * file holds one byte that names the key pair, the length and the bytes of the sealed AES key, the nonce and the sealed
 * words.
 */
public class RecoveryWordsVault {
    /** How long the private key stays usable after the screen lock passed. */
    static final int LOCK_SECONDS = 30;

    private static final String KEYSTORE = "AndroidKeyStore";
    private static final String LOCKED_ALIAS = "numen-recovery-words-rsa";
    private static final String OPEN_ALIAS = "numen-recovery-words-rsa-open";
    private static final byte LOCKED_KEY = 1;
    private static final byte OPEN_KEY = 0;
    private static final String WRAP_TRANSFORMATION = "RSA/ECB/OAEPWithSHA-256AndMGF1Padding";
    // The Keystore takes SHA-1 for MGF1 whatever the main digest is, so both sides name it.
    private static final OAEPParameterSpec OAEP =
            new OAEPParameterSpec("SHA-256", "MGF1", MGF1ParameterSpec.SHA1, PSource.PSpecified.DEFAULT);
    private static final String SEAL_TRANSFORMATION = "AES/GCM/NoPadding";
    private static final int NONCE_BYTES = 12;
    private static final int TAG_BITS = 128;
    private static final byte[] PURPOSE = "numen recovery words".getBytes(StandardCharsets.UTF_8);

    private final File folder;
    private final KeyguardManager keyguard;

    public RecoveryWordsVault(Context context) {
        this.folder = new File(context.getFilesDir(), "recovery-words");
        this.keyguard = (KeyguardManager) context.getSystemService(Context.KEYGUARD_SERVICE);
    }

    /** Whether the phone keeps recovery words. */
    public synchronized boolean has() {
        return getWordsFile().isFile();
    }

    /** Whether the words are sealed with the key pair that needs the screen lock. */
    public synchronized boolean isLocked() throws IOException {
        byte[] stored = readAll(getWordsFile());
        return stored.length > 0 && stored[0] == LOCKED_KEY;
    }

    /** Whether the person marked the kept words as saved outside the phone. */
    public synchronized boolean isSaved() {
        return getSavedMark().isFile();
    }

    /** Seals the words and keeps them in place of any kept before; the mark of saved words is dropped. */
    public synchronized void save(String words) throws Exception {
        boolean isLocked = keyguard != null && keyguard.isDeviceSecure();
        KeyGenerator generator = KeyGenerator.getInstance("AES");
        generator.init(256);
        SecretKey dataKey = generator.generateKey();

        Cipher seal = Cipher.getInstance(SEAL_TRANSFORMATION);
        seal.init(Cipher.ENCRYPT_MODE, dataKey);
        seal.updateAAD(PURPOSE);
        byte[] plain = words.getBytes(StandardCharsets.UTF_8);
        byte[] sealed;
        try {
            sealed = seal.doFinal(plain);
        } finally {
            Arrays.fill(plain, (byte) 0);
        }

        Cipher wrap = Cipher.getInstance(WRAP_TRANSFORMATION);
        wrap.init(Cipher.ENCRYPT_MODE, getPublicKey(isLocked ? LOCKED_ALIAS : OPEN_ALIAS, isLocked), OAEP);
        byte[] wrapped = wrap.doFinal(dataKey.getEncoded());

        if (!folder.isDirectory() && !folder.mkdirs()) {
            throw new IOException("cannot make the folder of the recovery words");
        }
        File target = getWordsFile();
        File part = new File(folder, target.getName() + ".part");
        try (FileOutputStream out = new FileOutputStream(part)) {
            out.write(isLocked ? LOCKED_KEY : OPEN_KEY);
            out.write(ByteBuffer.allocate(2).putShort((short) wrapped.length).array());
            out.write(wrapped);
            out.write(seal.getIV());
            out.write(sealed);
            out.getFD().sync();
        }
        if (!part.renameTo(target)) {
            throw new IOException("cannot place the file of the recovery words");
        }
        deleteFile(getSavedMark());
    }

    /** Marks the kept words as saved outside the phone. */
    public synchronized void markSaved() throws IOException {
        if (!has()) {
            throw new IOException("the phone keeps no recovery words");
        }
        File mark = getSavedMark();
        if (!mark.isFile() && !mark.createNewFile()) {
            throw new IOException("cannot mark the recovery words saved");
        }
    }

    /** Returns the kept words. */
    public synchronized String read() throws Exception {
        ByteBuffer stored = ByteBuffer.wrap(readAll(getWordsFile()));
        if (stored.remaining() < 3) {
            throw new IOException("the file of the recovery words is too short");
        }
        String alias = stored.get() == LOCKED_KEY ? LOCKED_ALIAS : OPEN_ALIAS;
        byte[] wrapped = new byte[stored.getShort() & 0xffff];
        byte[] nonce = new byte[NONCE_BYTES];
        if (stored.remaining() <= wrapped.length + NONCE_BYTES) {
            throw new IOException("the file of the recovery words is too short");
        }
        stored.get(wrapped).get(nonce);
        byte[] sealed = new byte[stored.remaining()];
        stored.get(sealed);

        Cipher unwrap = Cipher.getInstance(WRAP_TRANSFORMATION);
        unwrap.init(Cipher.DECRYPT_MODE, loadPrivateKey(alias), OAEP);
        byte[] keyBytes = unwrap.doFinal(wrapped);
        Cipher open = Cipher.getInstance(SEAL_TRANSFORMATION);
        try {
            open.init(Cipher.DECRYPT_MODE, new SecretKeySpec(keyBytes, "AES"), new GCMParameterSpec(TAG_BITS, nonce));
        } finally {
            Arrays.fill(keyBytes, (byte) 0);
        }
        open.updateAAD(PURPOSE);
        byte[] plain = open.doFinal(sealed);
        try {
            return new String(plain, StandardCharsets.UTF_8);
        } finally {
            Arrays.fill(plain, (byte) 0);
        }
    }

    /** Removes the kept words and the mark that they are saved. */
    public synchronized void delete() throws IOException {
        deleteFile(getWordsFile());
        deleteFile(getSavedMark());
    }

    private File getWordsFile() {
        return new File(folder, "words.sealed");
    }

    private File getSavedMark() {
        return new File(folder, "saved");
    }

    private static void deleteFile(File file) throws IOException {
        if (file.exists() && !file.delete()) {
            throw new IOException("cannot delete " + file.getName());
        }
    }

    private static byte[] readAll(File file) throws IOException {
        try (FileInputStream in = new FileInputStream(file); ByteArrayOutputStream out = new ByteArrayOutputStream()) {
            byte[] buffer = new byte[1024];
            for (int count = in.read(buffer); count >= 0; count = in.read(buffer)) {
                out.write(buffer, 0, count);
            }
            return out.toByteArray();
        }
    }

    private static KeyStore openKeyStore() throws Exception {
        KeyStore store = KeyStore.getInstance(KEYSTORE);
        store.load(null);
        return store;
    }

    private static PrivateKey loadPrivateKey(String alias) throws Exception {
        PrivateKey key = (PrivateKey) openKeyStore().getKey(alias, null);
        if (key == null) {
            throw new IOException("the key of the recovery words is gone");
        }
        return key;
    }

    /**
     * The public key to seal new words with, as a key of the default provider: the Keystore uses its own public keys
     * only through itself. A pair that needs the screen lock is made again when the screen lock was removed since,
     * which invalidates its private key for good.
     */
    private static PublicKey getPublicKey(String alias, boolean isLocked) throws Exception {
        KeyStore store = openKeyStore();
        if (store.containsAlias(alias) && !(isLocked && isInvalidated((PrivateKey) store.getKey(alias, null)))) {
            return copyPublicKey(store.getCertificate(alias).getPublicKey());
        }
        if (store.containsAlias(alias)) {
            store.deleteEntry(alias);
        }
        return copyPublicKey(generateKeyPair(alias, isLocked));
    }

    private static PublicKey copyPublicKey(PublicKey key) throws Exception {
        return KeyFactory.getInstance(key.getAlgorithm()).generatePublic(new X509EncodedKeySpec(key.getEncoded()));
    }

    private static boolean isInvalidated(PrivateKey key) throws Exception {
        try {
            Cipher.getInstance(WRAP_TRANSFORMATION).init(Cipher.DECRYPT_MODE, key, OAEP);
            return false;
        } catch (KeyPermanentlyInvalidatedException invalidated) {
            return true;
        } catch (UserNotAuthenticatedException notAuthenticated) {
            return false;
        }
    }

    @SuppressWarnings("deprecation")
    private static PublicKey generateKeyPair(String alias, boolean isLocked) throws Exception {
        KeyGenParameterSpec.Builder spec = new KeyGenParameterSpec.Builder(
                        alias, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setKeySize(3072)
                .setDigests(KeyProperties.DIGEST_SHA256, KeyProperties.DIGEST_SHA1)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_RSA_OAEP);
        if (isLocked) {
            spec.setUserAuthenticationRequired(true);
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                spec.setUserAuthenticationParameters(
                        LOCK_SECONDS,
                        KeyProperties.AUTH_DEVICE_CREDENTIAL | KeyProperties.AUTH_BIOMETRIC_STRONG);
            } else {
                spec.setUserAuthenticationValidityDurationSeconds(LOCK_SECONDS);
            }
        }
        KeyPairGenerator generator = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_RSA, KEYSTORE);
        generator.initialize(spec.build());
        return generator.generateKeyPair().getPublic();
    }
}
