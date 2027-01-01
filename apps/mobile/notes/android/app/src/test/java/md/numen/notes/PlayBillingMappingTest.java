package md.numen.notes;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;

import com.android.billingclient.api.BillingClient.BillingResponseCode;
import com.android.billingclient.api.BillingFlowParams.ProductDetailsParams.SubscriptionProductReplacementParams.ReplacementMode;
import com.android.billingclient.api.Purchase.PurchaseState;
import java.util.List;
import md.numen.notes.PlayBillingMapping.Answer;
import md.numen.notes.PlayBillingMapping.FailureReason;
import md.numen.notes.PlayBillingMapping.PlanOffer;
import md.numen.notes.PlayBillingMapping.PurchaseUpdate;
import md.numen.notes.PlayBillingMapping.Replacement;
import md.numen.notes.PlayBillingMapping.StoreOffer;
import md.numen.notes.PlayBillingMapping.StorePrice;
import md.numen.notes.PlayBillingMapping.StorePurchase;
import org.junit.Test;

public class PlayBillingMappingTest {

    private static final String PRODUCT = "sync_100gb";
    private static final String OTHER_PRODUCT = "sync_1tb";
    private static final StorePrice FREE = new StorePrice("Free", 0, "EUR");
    private static final StorePrice MONTHLY = new StorePrice("4,99 €", 4_990_000, "EUR");
    private static final StorePrice YEARLY = new StorePrice("49,99 €", 49_990_000, "EUR");
    private static final PurchaseUpdate CHANGED = new PurchaseUpdate(Answer.NONE, null, true);
    private static final PurchaseUpdate NOTHING = new PurchaseUpdate(Answer.NONE, null, false);
    private static final PurchaseUpdate CANCELLED = new PurchaseUpdate(Answer.CANCELLED, null, false);
    private static final PurchaseUpdate FAILED = new PurchaseUpdate(Answer.FAILED, null, false);

    private static StoreOffer createBasePlan(String productId, String basePlanId, StorePrice... phases) {
        return new StoreOffer(productId, basePlanId, null, productId + "/" + basePlanId, List.of(phases));
    }

    private static StoreOffer createTrial(String productId, String basePlanId, StorePrice... phases) {
        return new StoreOffer(productId, basePlanId, "trial", productId + "/" + basePlanId + "/trial", List.of(phases));
    }

    private static StorePurchase createPurchase(String productId, String token, int state) {
        return new StorePurchase(List.of(productId), token, state, false, false, 1_700_000_000_000L);
    }

    @Test
    public void basePlanWithoutAnOfferHasOneEntry() {
        assertEquals(
                List.of(new PlanOffer(PRODUCT, "monthly", "4,99 €", 4_990_000, "EUR")),
                PlayBillingMapping.getPlanOffers(List.of(createBasePlan(PRODUCT, "monthly", MONTHLY))));
    }

    @Test
    public void basePlanWithAnOfferHasOneEntryAtItsOwnPrice() {
        StorePrice reduced = new StorePrice("0,99 €", 990_000, "EUR");

        assertEquals(
                List.of(new PlanOffer(PRODUCT, "monthly", "4,99 €", 4_990_000, "EUR")),
                PlayBillingMapping.getPlanOffers(List.of(
                        createTrial(PRODUCT, "monthly", FREE, reduced),
                        createBasePlan(PRODUCT, "monthly", MONTHLY))));
    }

    @Test
    public void priceIsThatOfTheLastPricingPhase() {
        assertEquals(
                List.of(new PlanOffer(PRODUCT, "yearly", "49,99 €", 49_990_000, "EUR")),
                PlayBillingMapping.getPlanOffers(List.of(createBasePlan(PRODUCT, "yearly", FREE, MONTHLY, YEARLY))));
    }

    @Test
    public void everyBasePlanOfEveryProductHasAnEntry() {
        assertEquals(
                List.of(
                        new PlanOffer(PRODUCT, "monthly", "4,99 €", 4_990_000, "EUR"),
                        new PlanOffer(PRODUCT, "yearly", "49,99 €", 49_990_000, "EUR"),
                        new PlanOffer(OTHER_PRODUCT, "monthly", "4,99 €", 4_990_000, "EUR")),
                PlayBillingMapping.getPlanOffers(List.of(
                        createBasePlan(PRODUCT, "monthly", MONTHLY),
                        createBasePlan(PRODUCT, "yearly", YEARLY),
                        createBasePlan(OTHER_PRODUCT, "monthly", MONTHLY))));
    }

    @Test
    public void purchaseBuysTheBasePlanAndNotItsOffer() {
        List<StoreOffer> offers = List.of(
                createTrial(PRODUCT, "monthly", FREE, MONTHLY),
                createBasePlan(OTHER_PRODUCT, "monthly", MONTHLY),
                createBasePlan(PRODUCT, "yearly", YEARLY),
                createBasePlan(PRODUCT, "monthly", MONTHLY));

        assertEquals("sync_100gb/monthly", PlayBillingMapping.getOfferToken(offers, PRODUCT, "monthly"));
    }

    @Test
    public void basePlanGoogleDidNotReturnHasNoToken() {
        List<StoreOffer> offers = List.of(
                createBasePlan(PRODUCT, "monthly", MONTHLY), createTrial(PRODUCT, "yearly", FREE, YEARLY));

        assertNull(PlayBillingMapping.getOfferToken(offers, PRODUCT, "yearly"));
    }

    private static void assertReplacementMode(int expected, String name) {
        assertEquals(
                new Replacement("running", PRODUCT, expected),
                PlayBillingMapping.getReplacement("running", PRODUCT, name));
    }

    @Test
    public void replacementHasTheModeThePageNames() {
        assertReplacementMode(ReplacementMode.CHARGE_PRORATED_PRICE, "chargeProratedPrice");
        assertReplacementMode(ReplacementMode.WITH_TIME_PRORATION, "withTimeProration");
        assertReplacementMode(ReplacementMode.WITHOUT_PRORATION, "withoutProration");
    }

    @Test
    public void incompleteReplacementIsNone() {
        assertNull(PlayBillingMapping.getReplacement("", PRODUCT, "withTimeProration"));
        assertNull(PlayBillingMapping.getReplacement("running", "", "withTimeProration"));
        assertNull(PlayBillingMapping.getReplacement("running", PRODUCT, ""));
        assertNull(PlayBillingMapping.getReplacement("running", PRODUCT, "deferred"));
    }

    @Test
    public void pendingPurchaseIsLeftOut() {
        StorePurchase paid = createPurchase(PRODUCT, "paid", PurchaseState.PURCHASED);

        assertEquals(
                List.of(paid),
                PlayBillingMapping.getPaidPurchases(List.of(
                        createPurchase(PRODUCT, "pending", PurchaseState.PENDING),
                        paid,
                        createPurchase(PRODUCT, "unknown", PurchaseState.UNSPECIFIED_STATE))));
    }

    @Test
    public void suspendedAndAcknowledgedPurchasesAreKept() {
        List<StorePurchase> purchases = List.of(
                new StorePurchase(List.of(PRODUCT), "on-hold", PurchaseState.PURCHASED, true, true, 1L),
                new StorePurchase(List.of(PRODUCT), "running", PurchaseState.PURCHASED, true, false, 2L));

        assertEquals(purchases, PlayBillingMapping.getPaidPurchases(purchases));
    }

    @Test
    public void paidPurchaseAnswersTheWaitingCallWithItsToken() {
        assertEquals(
                new PurchaseUpdate(Answer.PURCHASED, "paid", false),
                PlayBillingMapping.readUpdate(PRODUCT, BillingResponseCode.OK, List.of(
                        createPurchase(PRODUCT, "paid", PurchaseState.PURCHASED))));
    }

    @Test
    public void closedDialogCancelsTheWaitingCall() {
        assertEquals(CANCELLED, PlayBillingMapping.readUpdate(PRODUCT, BillingResponseCode.USER_CANCELED, null));
    }

    @Test
    public void everyOtherResponseCodeFailsTheWaitingCall() {
        int[] codes = {
            BillingResponseCode.SERVICE_TIMEOUT,
            BillingResponseCode.FEATURE_NOT_SUPPORTED,
            BillingResponseCode.SERVICE_DISCONNECTED,
            BillingResponseCode.SERVICE_UNAVAILABLE,
            BillingResponseCode.BILLING_UNAVAILABLE,
            BillingResponseCode.ITEM_UNAVAILABLE,
            BillingResponseCode.DEVELOPER_ERROR,
            BillingResponseCode.ERROR,
            BillingResponseCode.ITEM_ALREADY_OWNED,
            BillingResponseCode.ITEM_NOT_OWNED,
            BillingResponseCode.NETWORK_ERROR,
            999,
        };
        for (int code : codes) {
            assertEquals("response code " + code, FAILED, PlayBillingMapping.readUpdate(PRODUCT, code, null));
        }
    }

    private static void assertReason(FailureReason expected, int... codes) {
        for (int code : codes) {
            assertEquals("response code " + code, expected, PlayBillingMapping.getFailureReason(code));
        }
    }

    @Test
    public void failedConnectionToGooglePlayIsNoConnection() {
        assertReason(
                FailureReason.NO_CONNECTION,
                BillingResponseCode.NETWORK_ERROR,
                BillingResponseCode.SERVICE_UNAVAILABLE,
                BillingResponseCode.SERVICE_DISCONNECTED,
                BillingResponseCode.SERVICE_TIMEOUT);
    }

    @Test
    public void refusedBillingAndAnOldPlayStoreAreBillingUnavailable() {
        assertReason(
                FailureReason.BILLING_UNAVAILABLE,
                BillingResponseCode.BILLING_UNAVAILABLE,
                BillingResponseCode.FEATURE_NOT_SUPPORTED);
    }

    @Test
    public void productGoogleDoesNotSellIsNotOffered() {
        assertReason(FailureReason.NOT_OFFERED, BillingResponseCode.ITEM_UNAVAILABLE);
    }

    @Test
    public void everyOtherResponseCodeHasNoKnownReason() {
        assertReason(
                FailureReason.FAILED,
                BillingResponseCode.DEVELOPER_ERROR,
                BillingResponseCode.ERROR,
                BillingResponseCode.ITEM_ALREADY_OWNED,
                BillingResponseCode.ITEM_NOT_OWNED,
                BillingResponseCode.OK,
                999);
    }

    @Test
    public void reasonsHaveTheCodesThePageReads() {
        assertEquals("noConnection", FailureReason.NO_CONNECTION.code);
        assertEquals("billingUnavailable", FailureReason.BILLING_UNAVAILABLE.code);
        assertEquals("notOffered", FailureReason.NOT_OFFERED.code);
        assertEquals("failed", FailureReason.FAILED.code);
    }

    @Test
    public void successWithoutAPaidPurchaseFailsTheWaitingCall() {
        assertEquals(FAILED, PlayBillingMapping.readUpdate(PRODUCT, BillingResponseCode.OK, null));
        assertEquals(FAILED, PlayBillingMapping.readUpdate(PRODUCT, BillingResponseCode.OK, List.of()));
        assertEquals(FAILED, PlayBillingMapping.readUpdate(PRODUCT, BillingResponseCode.OK, List.of(
                createPurchase(PRODUCT, "pending", PurchaseState.PENDING))));
    }

    @Test
    public void paidPurchaseNoCallWaitsForIsAChange() {
        assertEquals(CHANGED, PlayBillingMapping.readUpdate(null, BillingResponseCode.OK, List.of(
                createPurchase(PRODUCT, "paid", PurchaseState.PURCHASED))));
    }

    @Test
    public void purchaseOfAnotherProductIsAChangeAndTheCallWaitsOn() {
        assertEquals(CHANGED, PlayBillingMapping.readUpdate(PRODUCT, BillingResponseCode.OK, List.of(
                createPurchase(OTHER_PRODUCT, "other", PurchaseState.PURCHASED))));
    }

    @Test
    public void refusalNoCallWaitsForIsNoChange() {
        assertEquals(NOTHING, PlayBillingMapping.readUpdate(null, BillingResponseCode.USER_CANCELED, null));
        assertEquals(NOTHING, PlayBillingMapping.readUpdate(null, BillingResponseCode.NETWORK_ERROR, null));
    }
}
