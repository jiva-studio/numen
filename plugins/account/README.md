# Numen Account

Restores your identity on a new device, links your devices and manages the subscription of your identity on the account server. Numen Sync and Numen Compute use the identity; Numen Account runs the parts of the identity that need the account server.

<!-- more -->

## What You Can Do

- **Restore an identity**: On **Identity and licenses**, **Restore** with the 12 recovery words keeps the words on this device until Numen Account reads the chain of the identity from the account server. Words whose identity the server no longer holds make a new identity from those words, with no error.
- **Link a device**: The dialog **Link a device** shows a QR code on one device and scans it on the other. Numen Account opens the relay channel on the account server and sends the sealed messages of the link through it; the core keeps every key.
- **Remove a device**: Numen Account asks the account server to end the sessions of the device at once and to refuse its new sign-ins, and the row reads **Signed out, removal pending**. The signed removal follows: it goes out with the boundaries Numen Sync names for the notes of that device, or with none where Numen Sync keeps none of them. Where the device wrote notes and Numen Sync is not on here, the row reads **To remove this device, turn on Numen Sync here, or remove it from a device where Numen Sync is on** and the device stays in the list.
- **Buy a subscription**: The page **Identity and licenses** has the card **Subscription** of Numen Account. A click on a plan row opens the payment page in your browser, and the card shows the subscription once you pay. While it waits, the card keeps its rows under a layer with **Cancel**, which stops waiting. Purchases in the desktop app activate automatically. Purchases on the website use a license key.
- **Export or delete the cloud data**: The card **Subscription** has **Export identity data**, which saves what the account server holds of the identity as a JSON file, and **Delete cloud data**, which asks the server to delete the account. The notes on this device stay; a later sign-in of Numen Sync finds the account gone and forgets the vault links of this device.

## The subscription

The account server tells where the subscription of your identity stands, and the card shows it as rows of a bold name over a grey line: with no subscription, the links **Choose a plan** and **I have a key**; an active subscription with the rows Plan, Renews and Storage, and **Change plan** and **Manage subscription** in its **...** menu; a canceled one with the badge **Won’t renew**, the row Ends with the day after which nothing more is charged, and **Renew** when the server allows it; a subscription paid by a license key with the rows Billing, Plan, Active until and Storage, and only **Unlink key** in the menu; **Payment failed** (changes keep syncing until a date, with **Update payment method**); **Read only** (changes stay on this device and the cloud deletes the vaults on a date, with **Renew** the same plan, **Choose another plan** and **I have a key**); or **Deleted**. Plans are chosen only in the dialog **Choose a plan**: tiles with the size and the price for a month, a yearly plan with the price billed for its year, under a **Monthly** | **Yearly** switch when the server sells both periods. **Change plan** opens the same dialog on the period of the current plan, the current plan marked and not to pick, and its button reads **Change plan**; it asks to confirm the switch with the plan now, the new plan and when the billing adjustment applies, and a spinner covers the card until the server answers. After **Subscribe** the card asks the server every 3 seconds for up to 10 minutes whether you paid, and stops once the subscription is active and renews.

How to cancel, change the card or get an invoice, with the app or without it (by the email you paid with), and what happens to the vaults when the paid time ends, is in the guide [Numen Sync subscription](https://docs.numen.md/sync/).

## How It Works

The plugin runs while this device has an identity (`backend.requires` is `["identity"]`, `backend.lifecycle` is `persistent`). It signs in to the account server of its setting **Account server** under its own id through `libs/shared/accountprotocol`: the host signs the challenge with the key of this device, so the key never reaches the plugin. Only this session makes the writes of the account: the chain, the restore by the root key, the export and the deletion, the plans and the license keys, and the boundaries of a removal.

The core leaves to a plugin with the permission `identity:link` the work that needs the server (`HostAccountService`): the pending restore, the link of a new device, and the chain to publish and adopt. Numen Account publishes the chain the core wants the server to hold and adopts a longer one the server holds: at each sign-in, once an hour, and at once when another plugin tells the core that the server holds a longer chain. A revoke waits in the core until every enabled plugin with the permission `identity:revoke` has answered with the boundaries of its logs or declined; Numen Account then sends it.

The backup state of the identity is read from the account server (`GetAccount`, `backed_up_at`) and written there once the person confirmed the backup (`MarkBackedUp`).

With Numen Account turned off, nothing that waits for it is dropped: a restore, a link or a removal of a device waits in the core, and **Identity and licenses** says **Restoring needs Numen Account**, **Linking needs Numen Account** or **Removing a device needs Numen Account** with the button **Enable Numen Account**. The step goes on once the plugin runs.
