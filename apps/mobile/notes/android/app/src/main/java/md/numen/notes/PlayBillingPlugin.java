package md.numen.notes;

import android.app.Activity;
import android.os.Handler;
import android.os.Looper;
import android.util.Log;

import com.android.billingclient.api.BillingClient;
import com.android.billingclient.api.BillingClient.BillingResponseCode;
import com.android.billingclient.api.BillingClient.ProductType;
import com.android.billingclient.api.BillingClientStateListener;
import com.android.billingclient.api.BillingFlowParams;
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
    private static final String FAILED = "failed";

    /** PendingRequest is a call that waits for the connection to Google Play. */
    private record PendingRequest(PluginCall call, Runnable request) {}

    private final Handler mainThread = new Handler(Looper.getMainLooper());
    private final List<PendingRequest> pendingRequests = new ArrayList<>();

    private BillingClient client;
    private boolean isConnected;

    // The one purchase call without an answer, and whether the dialog of Google was opened for it.
    private PluginCall runningPurchase;
    private boolean isDialogOpen;

    private final BillingClientStateListener connectionListener = new BillingClientStateListener() {
        @Override
        public void onBillingSetupFinished(BillingResult result) {
            mainThread.post(() -> finishConnecting(result));
        }

        @Override
        public void onBillingServiceDisconnected() {
            mainThread.post(() -> {
                isConnected = false;
                rejectWaitingCalls("the connection to Google Play was lost");
            });
        }
    };

    /** Returns the price of each base plan of the products; a product Google does not return is left out. */
    @PluginMethod
    public void getOffers(PluginCall call) {
        mainThread.post(() -> {
            List<String> productIds = readProductIds(call);
            if (productIds.isEmpty()) {
                reject(call, "no product was given");
                return;
            }
            runConnected(call, () -> queryProducts(call, productIds, products -> resolveOffers(call, products)));
        });
    }

    /** Opens the dialog of Google for a base plan and answers when the person has paid or closed it. */
    @PluginMethod
    public void purchase(PluginCall call) {
        mainThread.post(() -> {
            String productId = call.getString("productId", "");
            String basePlanId = call.getString("basePlanId", "");
            String purchaserId = call.getString("purchaserId", "");
            if (productId.isEmpty() || basePlanId.isEmpty() || purchaserId.isEmpty()) {
                reject(call, "the product, the base plan or the purchaser is missing");
                return;
            }
            if (runningPurchase != null) {
                reject(call, "another purchase is running");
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
        rejectWaitingCalls("the activity is gone");
        if (client != null) {
            client.endConnection();
            client = null;
            isConnected = false;
        }
        super.handleOnDestroy();
    }

    private void runConnected(PluginCall call, Runnable request) {
        if (isActivityGone()) {
            reject(call, "the activity is gone");
            return;
        }
        if (isConnected) {
            request.run();
            return;
        }
        boolean isConnecting = !pendingRequests.isEmpty();
        pendingRequests.add(new PendingRequest(call, request));
        if (isConnecting) {
            return;
        }
        if (client == null) {
            client = createClient();
        }
        client.startConnection(connectionListener);
    }

    private BillingClient createClient() {
        return BillingClient.newBuilder(getContext())
                .setListener((result, purchases) -> mainThread.post(() -> applyUpdate(result, purchases)))
                .enablePendingPurchases(PendingPurchasesParams.newBuilder().enableOneTimeProducts().build())
                .enableAutoServiceReconnection()
                .build();
    }

    private void finishConnecting(BillingResult result) {
        isConnected = client != null && result.getResponseCode() == BillingResponseCode.OK;
        for (PendingRequest pending : takePendingRequests()) {
            if (isConnected) {
                pending.request().run();
            } else {
                reject(pending.call(), result);
            }
        }
    }

    private List<PendingRequest> takePendingRequests() {
        List<PendingRequest> taken = new ArrayList<>(pendingRequests);
        pendingRequests.clear();
        return taken;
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
        // A lost connection has already rejected the call while Google was looking for the product.
        if (call != runningPurchase) {
            return;
        }
        String offerToken = PlayBillingMapping.getOfferToken(createStoreOffers(products), productId, basePlanId);
        if (offerToken == null) {
            reject(call, "Google returned no such base plan");
            return;
        }
        if (isActivityGone()) {
            reject(call, "the activity is gone");
            return;
        }
        BillingFlowParams params = BillingFlowParams.newBuilder()
                .setProductDetailsParamsList(List.of(BillingFlowParams.ProductDetailsParams.newBuilder()
                        .setProductDetails(products.get(0))
                        .setOfferToken(offerToken)
                        .build()))
                .setObfuscatedAccountId(purchaserId)
                .build();
        isDialogOpen = true;
        BillingResult result = client.launchBillingFlow(getActivity(), params);
        if (result.getResponseCode() != BillingResponseCode.OK) {
            applyUpdate(result, null);
        }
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

    private void rejectWaitingCalls(String reason) {
        for (PendingRequest pending : takePendingRequests()) {
            reject(pending.call(), reason);
        }
        if (runningPurchase != null) {
            reject(runningPurchase, reason);
        }
    }

    private void reject(PluginCall call, BillingResult result) {
        reject(call, "response code " + result.getResponseCode() + ", " + result.getDebugMessage());
    }

    private void reject(PluginCall call, String reason) {
        Log.w(TAG, call.getMethodName() + " failed: " + reason);
        if (call == runningPurchase) {
            releasePurchase();
        }
        call.reject(FAILED, FAILED);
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
