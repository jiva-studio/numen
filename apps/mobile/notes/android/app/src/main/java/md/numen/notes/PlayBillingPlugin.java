package md.numen.notes;

import android.app.Activity;
import android.os.Handler;
import android.os.Looper;
import android.util.Log;

import androidx.lifecycle.Lifecycle;

import com.android.billingclient.api.BillingClient;
import com.android.billingclient.api.BillingClient.BillingResponseCode;
import com.android.billingclient.api.BillingClient.ProductType;
import com.android.billingclient.api.BillingClientStateListener;
import com.android.billingclient.api.BillingFlowParams;
import com.android.billingclient.api.BillingFlowParams.ProductDetailsParams;
import com.android.billingclient.api.BillingFlowParams.ProductDetailsParams.SubscriptionProductReplacementParams;
import com.android.billingclient.api.BillingFlowParams.SubscriptionUpdateParams;
import com.android.billingclient.api.BillingResult;
import com.android.billingclient.api.PendingPurchasesParams;
import com.android.billingclient.api.ProductDetails;
import com.android.billingclient.api.Purchase;
import com.android.billingclient.api.QueryProductDetailsParams;
import com.android.billingclient.api.QueryPurchasesParams;

import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;

import com.getcapacitor.JSArray;
import com.getcapacitor.JSObject;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;

import md.numen.notes.PlayBillingMapping.Failure;
import md.numen.notes.PlayBillingMapping.FailureReason;
import md.numen.notes.PlayBillingMapping.Replacement;

/**
 * PlayBillingPlugin sells the subscriptions through Google Play: it reads the prices, opens the dialog of Google and
 * lists the purchases of the Google account. It never acknowledges a purchase: the account server does, once it has
 * bound the purchase to an identity.
 *
 * <p>Capacitor calls the methods on its own thread and the library answers on others, so every field is read and
 * written on the main thread only.
 */
@CapacitorPlugin(name = "PlayBilling")
public class PlayBillingPlugin extends Plugin {

    private static final String TAG = "PlayBilling";
    private static final Failure ACTIVITY_GONE = new Failure(FailureReason.FAILED, "the activity is gone");

    // The library gives Google Play 30 seconds for each request, the check that ends the setup too, but sets no limit
    // for Android to connect the service. A shorter limit would end a setup the library still waits for.
    private static final long CONNECTION_LIMIT_MS = 30_000;

    private final Handler mainThread = new Handler(Looper.getMainLooper());
    private final PlayBillingConnection connection = new PlayBillingConnection(new PlayBillingConnection.Client() {
        @Override
        public void start(int attempt) {
            startClient(attempt);
        }

        @Override
        public void end() {
            client.endConnection();
            client = null;
        }
    });

    private BillingClient client;

    // The one purchase call without an answer, and whether the dialog of Google was opened for it.
    private PluginCall runningPurchase;
    private boolean isDialogOpen;

    /** Returns the price of each base plan of the products; a product Google does not return is left out. */
    @PluginMethod
    public void getOffers(PluginCall call) {
        mainThread.post(() -> {
            List<String> productIds = readProductIds(call);
            if (productIds.isEmpty()) {
                reject(call, new Failure(FailureReason.FAILED, "no product was given"));
                return;
            }
            runConnected(call, () -> queryProducts(call, productIds, products -> resolveOffers(call, products)));
        });
    }

    /**
     * Opens the dialog of Google for a base plan and answers when the person has paid or closed it. With an old purchase
     * token the new purchase replaces that one.
     */
    @PluginMethod
    public void purchase(PluginCall call) {
        mainThread.post(() -> {
            String productId = call.getString("productId", "");
            String basePlanId = call.getString("basePlanId", "");
            String purchaserId = call.getString("purchaserId", "");
            if (productId.isEmpty() || basePlanId.isEmpty() || purchaserId.isEmpty()) {
                reject(call, new Failure(
                        FailureReason.FAILED, "the product, the base plan or the purchaser is missing"));
                return;
            }
            if (isReplacing(call) && readReplacement(call) == null) {
                reject(call, new Failure(FailureReason.FAILED, "the replaced product or the mode is missing"));
                return;
            }
            if (runningPurchase != null) {
                reject(call, new Failure(FailureReason.FAILED, "another purchase is running"));
                return;
            }
            runningPurchase = call;
            runConnected(call, () -> queryProducts(
                    call, List.of(productId), products -> openDialog(call, products, productId, basePlanId, purchaserId)));
        });
    }

    /** Returns the paid subscriptions of the Google account, one on hold too. */
    @PluginMethod
    public void getPurchases(PluginCall call) {
        mainThread.post(() -> runConnected(call, () -> {
            QueryPurchasesParams params = QueryPurchasesParams.newBuilder()
                    .setProductType(ProductType.SUBS)
                    .includeSuspendedSubscriptions(true)
                    .build();
            client.queryPurchasesAsync(params, (result, found) -> mainThread.post(() -> {
                if (result.getResponseCode() != BillingResponseCode.OK) {
                    reject(call, result);
                    return;
                }
                JSArray purchases = new JSArray();
                for (PlayBillingMapping.StorePurchase paid :
                        PlayBillingMapping.getPaidPurchases(createStorePurchases(found))) {
                    JSObject purchase = new JSObject();
                    purchase.put("productId", paid.productIds().get(0));
                    purchase.put("purchaseToken", paid.purchaseToken());
                    purchase.put("isAcknowledged", paid.isAcknowledged());
                    purchase.put("purchasedAt", paid.purchasedAt());
                    purchases.put(purchase);
                }
                JSObject answer = new JSObject();
                answer.put("purchases", purchases);
                call.resolve(answer);
            }));
        }));
    }

    @Override
    protected void handleOnDestroy() {
        connection.close(ACTIVITY_GONE);
        if (runningPurchase != null) {
            reject(runningPurchase, ACTIVITY_GONE);
        }
        super.handleOnDestroy();
    }

    private void runConnected(PluginCall call, Runnable request) {
        if (isActivityGone()) {
            reject(call, ACTIVITY_GONE);
            return;
        }
        connection.run(request, failure -> reject(call, failure));
    }

    private void startClient(int attempt) {
        client = createClient();
        client.startConnection(new BillingClientStateListener() {
            @Override
            public void onBillingSetupFinished(BillingResult result) {
                mainThread.post(() -> {
                    if (result.getResponseCode() == BillingResponseCode.OK) {
                        connection.finish(attempt);
                    } else {
                        connection.fail(attempt, createFailure(result));
                    }
                });
            }

            @Override
            public void onBillingServiceDisconnected() {
                mainThread.post(() -> connection.fail(
                        attempt, new Failure(FailureReason.NO_CONNECTION, "the connection to Google Play was lost")));
            }
        });
        mainThread.postDelayed(
                () -> connection.fail(
                        attempt, new Failure(FailureReason.NO_CONNECTION, "Google Play did not answer the connection")),
                CONNECTION_LIMIT_MS);
    }

    private BillingClient createClient() {
        return BillingClient.newBuilder(getContext())
                .setListener((result, purchases) -> mainThread.post(() -> applyUpdate(result, purchases)))
                .enablePendingPurchases(PendingPurchasesParams.newBuilder().enableOneTimeProducts().build())
                .enableAutoServiceReconnection()
                .build();
    }

    private void queryProducts(PluginCall call, List<String> productIds, Consumer<List<ProductDetails>> onProducts) {
        List<QueryProductDetailsParams.Product> products = new ArrayList<>();
        for (String productId : productIds) {
            products.add(QueryProductDetailsParams.Product.newBuilder()
                    .setProductId(productId)
                    .setProductType(ProductType.SUBS)
                    .build());
        }
        QueryProductDetailsParams params =
                QueryProductDetailsParams.newBuilder().setProductList(products).build();
        client.queryProductDetailsAsync(params, (result, found) -> mainThread.post(() -> {
            if (result.getResponseCode() == BillingResponseCode.OK) {
                onProducts.accept(found.getProductDetailsList());
            } else {
                reject(call, result);
            }
        }));
    }

    private void resolveOffers(PluginCall call, List<ProductDetails> products) {
        JSArray offers = new JSArray();
        for (PlayBillingMapping.PlanOffer plan : PlayBillingMapping.getPlanOffers(createStoreOffers(products))) {
            JSObject offer = new JSObject();
            offer.put("productId", plan.productId());
            offer.put("basePlanId", plan.basePlanId());
            offer.put("price", plan.price());
            offer.put("priceMicros", plan.priceMicros());
            offer.put("currency", plan.currency());
            offers.put(offer);
        }
        JSObject answer = new JSObject();
        answer.put("offers", offers);
        call.resolve(answer);
    }

    private void openDialog(
            PluginCall call, List<ProductDetails> products, String productId, String basePlanId, String purchaserId) {
        // The end of the activity has already rejected the call while Google was looking for the product.
        if (call != runningPurchase) {
            return;
        }
        String offerToken = PlayBillingMapping.getOfferToken(createStoreOffers(products), productId, basePlanId);
        if (offerToken == null) {
            reject(call, new Failure(FailureReason.NOT_OFFERED, "Google returned no such base plan"));
            return;
        }
        if (isActivityGone()) {
            reject(call, ACTIVITY_GONE);
            return;
        }
        // Android does not open the dialog over another app and tells nobody, so the call would never get an answer.
        if (!getActivity().getLifecycle().getCurrentState().isAtLeast(Lifecycle.State.STARTED)) {
            reject(call, new Failure(FailureReason.FAILED, "the app is in the background"));
            return;
        }
        BillingFlowParams params =
                createFlowParams(products.get(0), offerToken, purchaserId, readReplacement(call));
        isDialogOpen = true;
        BillingResult result = client.launchBillingFlow(getActivity(), params);
        if (result.getResponseCode() != BillingResponseCode.OK) {
            applyUpdate(result, null);
        }
    }

    private static BillingFlowParams createFlowParams(
            ProductDetails product, String offerToken, String purchaserId, Replacement replacement) {
        ProductDetailsParams.Builder item =
                ProductDetailsParams.newBuilder().setProductDetails(product).setOfferToken(offerToken);
        BillingFlowParams.Builder params = BillingFlowParams.newBuilder().setObfuscatedAccountId(purchaserId);
        if (replacement != null) {
            item.setSubscriptionProductReplacementParams(SubscriptionProductReplacementParams.newBuilder()
                    .setOldProductId(replacement.productId())
                    .setReplacementMode(replacement.mode())
                    .build());
            params.setSubscriptionUpdateParams(SubscriptionUpdateParams.newBuilder()
                    .setOldPurchaseToken(replacement.purchaseToken())
                    .build());
        }
        return params.setProductDetailsParamsList(List.of(item.build())).build();
    }

    private static boolean isReplacing(PluginCall call) {
        return !call.getString("oldPurchaseToken", "").isEmpty();
    }

    private static Replacement readReplacement(PluginCall call) {
        return PlayBillingMapping.getReplacement(
                call.getString("oldPurchaseToken", ""),
                call.getString("oldProductId", ""),
                call.getString("replacementMode", ""));
    }

    /** Applies a report of Google: the refusal of launchBillingFlow or a call of the purchases listener. */
    private void applyUpdate(BillingResult result, List<Purchase> purchases) {
        PluginCall call = isDialogOpen ? runningPurchase : null;
        PlayBillingMapping.PurchaseUpdate update = PlayBillingMapping.readUpdate(
                call == null ? null : call.getString("productId"),
                result.getResponseCode(),
                purchases == null ? null : createStorePurchases(purchases));
        switch (update.answer()) {
            case PURCHASED -> {
                JSObject answer = new JSObject();
                answer.put("result", "purchased");
                answer.put("purchaseToken", update.purchaseToken());
                releasePurchase();
                call.resolve(answer);
            }
            case CANCELLED -> {
                JSObject answer = new JSObject();
                answer.put("result", "cancelled");
                releasePurchase();
                call.resolve(answer);
            }
            case FAILED -> reject(call, result);
            case NONE -> {}
        }
        if (update.isChanged()) {
            notifyListeners("purchasesChanged", new JSObject());
        }
    }

    private void reject(PluginCall call, BillingResult result) {
        reject(call, createFailure(result));
    }

    private void reject(PluginCall call, Failure failure) {
        Log.w(TAG, call.getMethodName() + " failed: " + failure.detail());
        if (call == runningPurchase) {
            releasePurchase();
        }
        call.reject(failure.reason().code, failure.reason().code);
    }

    private static Failure createFailure(BillingResult result) {
        return new Failure(
                PlayBillingMapping.getFailureReason(result.getResponseCode()),
                "response code " + result.getResponseCode() + ", " + result.getDebugMessage());
    }

    private void releasePurchase() {
        runningPurchase = null;
        isDialogOpen = false;
    }

    private boolean isActivityGone() {
        Activity activity = getActivity();
        return activity == null || activity.isFinishing() || activity.isDestroyed();
    }

    private static List<String> readProductIds(PluginCall call) {
        JSArray given = call.getArray("productIds", new JSArray());
        List<String> productIds = new ArrayList<>();
        for (int i = 0; i < given.length(); i++) {
            productIds.add(given.optString(i));
        }
        return productIds;
    }

    private static List<PlayBillingMapping.StoreOffer> createStoreOffers(List<ProductDetails> products) {
        List<PlayBillingMapping.StoreOffer> offers = new ArrayList<>();
        for (ProductDetails product : products) {
            List<ProductDetails.SubscriptionOfferDetails> details = product.getSubscriptionOfferDetails();
            if (details == null) {
                continue;
            }
            for (ProductDetails.SubscriptionOfferDetails offer : details) {
                List<PlayBillingMapping.StorePrice> prices = new ArrayList<>();
                for (ProductDetails.PricingPhase phase : offer.getPricingPhases().getPricingPhaseList()) {
                    prices.add(new PlayBillingMapping.StorePrice(
                            phase.getFormattedPrice(), phase.getPriceAmountMicros(), phase.getPriceCurrencyCode()));
                }
                offers.add(new PlayBillingMapping.StoreOffer(
                        product.getProductId(),
                        offer.getBasePlanId(),
                        offer.getOfferId(),
                        offer.getOfferToken(),
                        prices));
            }
        }
        return offers;
    }

    private static List<PlayBillingMapping.StorePurchase> createStorePurchases(List<Purchase> purchases) {
        List<PlayBillingMapping.StorePurchase> converted = new ArrayList<>();
        for (Purchase purchase : purchases) {
            converted.add(new PlayBillingMapping.StorePurchase(
                    purchase.getProducts(),
                    purchase.getPurchaseToken(),
                    purchase.getPurchaseState(),
                    purchase.isAcknowledged(),
                    purchase.isSuspended(),
                    purchase.getPurchaseTime()));
        }
        return converted;
    }
}
