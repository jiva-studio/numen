package md.numen.notes;

import com.android.billingclient.api.BillingClient.BillingResponseCode;
import com.android.billingclient.api.BillingFlowParams.ProductDetailsParams.SubscriptionProductReplacementParams.ReplacementMode;
import com.android.billingclient.api.Purchase.PurchaseState;
import java.util.ArrayList;
import java.util.List;

/** PlayBillingMapping turns what Google Play reports, given as plain values, into the answers of the PlayBilling plugin. */
final class PlayBillingMapping {

    /** StorePrice is one pricing phase of an offer. */
    record StorePrice(String formattedPrice, long priceMicros, String currency) {}

    /** StoreOffer is one offer of a product, its pricing phases in the order of Google; offerId is null for the base plan itself. */
    record StoreOffer(
            String productId, String basePlanId, String offerId, String offerToken, List<StorePrice> pricingPhases) {}

    /** PlanOffer is one entry of the answer of getOffers. */
    record PlanOffer(String productId, String basePlanId, String price, long priceMicros, String currency) {}

    /** StorePurchase is one purchase; purchaseState is a Purchase.PurchaseState and purchasedAt is in Unix milliseconds. */
    record StorePurchase(
            List<String> productIds,
            String purchaseToken,
            int purchaseState,
            boolean isAcknowledged,
            boolean isSuspended,
            long purchasedAt) {}

    /** Replacement is the purchase a new one takes the place of; mode is a ReplacementMode. */
    record Replacement(String purchaseToken, String productId, int mode) {}

    /** Answer is what a report of Google means for the running purchase call; NONE leaves the call as it is. */
    enum Answer { NONE, PURCHASED, CANCELLED, FAILED }

    /** PurchaseUpdate has a purchaseToken only with PURCHASED; isChanged says that purchasesChanged is due. */
    record PurchaseUpdate(Answer answer, String purchaseToken, boolean isChanged) {}

    /** FailureReason is why a call failed; the plugin rejects the call with its code. */
    enum FailureReason {
        NO_CONNECTION("noConnection"),
        BILLING_UNAVAILABLE("billingUnavailable"),
        NOT_OFFERED("notOffered"),
        FAILED("failed");

        final String code;

        FailureReason(String code) {
            this.code = code;
        }
    }

    /** Failure is a failed call; its detail is for the log only. */
    record Failure(FailureReason reason, String detail) {}

    private PlayBillingMapping() {}

    /** Returns the reason of a response code that is no success. */
    static FailureReason getFailureReason(int responseCode) {
        return switch (responseCode) {
            case BillingResponseCode.NETWORK_ERROR,
                    BillingResponseCode.SERVICE_UNAVAILABLE,
                    BillingResponseCode.SERVICE_DISCONNECTED,
                    BillingResponseCode.SERVICE_TIMEOUT -> FailureReason.NO_CONNECTION;
            // Google names an old Play Store as the likely cause of FEATURE_NOT_SUPPORTED.
            case BillingResponseCode.BILLING_UNAVAILABLE,
                    BillingResponseCode.FEATURE_NOT_SUPPORTED -> FailureReason.BILLING_UNAVAILABLE;
            case BillingResponseCode.ITEM_UNAVAILABLE -> FailureReason.NOT_OFFERED;
            default -> FailureReason.FAILED;
        };
    }

    /** Returns one entry for each base plan, in the order of Google, at the price of its last pricing phase. */
    static List<PlanOffer> getPlanOffers(List<StoreOffer> offers) {
        List<PlanOffer> plans = new ArrayList<>();
        for (StoreOffer offer : offers) {
            if (offer.offerId() == null) {
                StorePrice price = offer.pricingPhases().get(offer.pricingPhases().size() - 1);
                plans.add(new PlanOffer(
                        offer.productId(),
                        offer.basePlanId(),
                        price.formattedPrice(),
                        price.priceMicros(),
                        price.currency()));
            }
        }
        return plans;
    }

    /** Returns the token that buys the base plan itself, or null when Google returned no such base plan. */
    static String getOfferToken(List<StoreOffer> offers, String productId, String basePlanId) {
        for (StoreOffer offer : offers) {
            if (offer.offerId() == null
                    && offer.productId().equals(productId)
                    && offer.basePlanId().equals(basePlanId)) {
                return offer.offerToken();
            }
        }
        return null;
    }

    /** Returns the replacement the page asked for, or null when a part of it is missing or its mode is not known. */
    static Replacement getReplacement(String purchaseToken, String productId, String modeName) {
        int mode = getReplacementMode(modeName);
        if (purchaseToken.isEmpty() || productId.isEmpty() || mode == ReplacementMode.UNKNOWN_REPLACEMENT_MODE) {
            return null;
        }
        return new Replacement(purchaseToken, productId, mode);
    }

    private static int getReplacementMode(String name) {
        return switch (name) {
            case "chargeProratedPrice" -> ReplacementMode.CHARGE_PRORATED_PRICE;
            case "withTimeProration" -> ReplacementMode.WITH_TIME_PRORATION;
            case "withoutProration" -> ReplacementMode.WITHOUT_PRORATION;
            default -> ReplacementMode.UNKNOWN_REPLACEMENT_MODE;
        };
    }

    /** Returns the purchases in the state PURCHASED, suspended ones too. */
    static List<StorePurchase> getPaidPurchases(List<StorePurchase> purchases) {
        List<StorePurchase> paid = new ArrayList<>();
        for (StorePurchase purchase : purchases) {
            if (purchase.purchaseState() == PurchaseState.PURCHASED) {
                paid.add(purchase);
            }
        }
        return paid;
    }

    /**
     * Reads a report of Google: the answer of launchBillingFlow or a call of PurchasesUpdatedListener. waitingProductId
     * is the product the running purchase call waits for, null when none runs. purchases is null when Google gives none.
     */
    static PurchaseUpdate readUpdate(String waitingProductId, int responseCode, List<StorePurchase> purchases) {
        boolean isWaiting = waitingProductId != null;
        if (responseCode == BillingResponseCode.USER_CANCELED) {
            return new PurchaseUpdate(isWaiting ? Answer.CANCELLED : Answer.NONE, null, false);
        }
        List<StorePurchase> paid = responseCode == BillingResponseCode.OK && purchases != null
                ? getPaidPurchases(purchases)
                : List.of();
        if (paid.isEmpty()) {
            return new PurchaseUpdate(isWaiting ? Answer.FAILED : Answer.NONE, null, false);
        }
        String purchaseToken = null;
        boolean isChanged = false;
        for (StorePurchase purchase : paid) {
            if (purchaseToken == null && isWaiting && purchase.productIds().contains(waitingProductId)) {
                purchaseToken = purchase.purchaseToken();
            } else {
                isChanged = true;
            }
        }
        return new PurchaseUpdate(purchaseToken == null ? Answer.NONE : Answer.PURCHASED, purchaseToken, isChanged);
    }
}
