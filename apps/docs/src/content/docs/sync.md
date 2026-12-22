---
title: Numen Sync subscription
description: How to cancel, change your card or get an invoice for Numen Sync, with the app or without it, and what happens to your notes when the paid time ends.
---

Numen Sync keeps your vaults the same on all your computers. It is part of every [Numen plan](/subscribe-sync/). Payments are handled by Paddle, which sells it to you as merchant of record and sends you the receipt. Cancelling, changing your card and getting invoices are done on Paddle's page for customers, called the customer portal.

To buy it, or to enter a license key you bought on the website, see [Subscribe to Numen Sync](/subscribe-sync/).

## With the app

Open the settings, go to **Identity and licenses**, and on the card **Subscription** of Numen Account choose **Manage subscription** in the card header. The customer portal opens in your browser. Select your subscription there to cancel it, change your card or get an invoice. If the subscription was linked with a license key, sign in to Paddle with the email address you used when you paid.

## Without the app

You do not need Numen to cancel. If you lost your device or cannot open the app, use the email you bought with.

1. Find the receipt Paddle emailed you after a payment. Use the link in it to open the customer portal.
2. In the portal, sign in with the email you bought with. Paddle sends a login link to that inbox.
3. In the portal, select your subscription and cancel it.

If you cannot find the receipt, ask Paddle to cancel the subscription at [paddle.net](https://www.paddle.net).

The portal needs no password. The login link may not arrive if you enter a different email than the one you paid with. If it does not, check your spam folder and try the other emails you use.

## Refunds

You can ask for your money back within 14 days of paying. Write to [support@numen.md](mailto:support@numen.md) with the email you paid with or the Paddle transaction ID. The [Refund Policy](https://numen.md/sync/refunds) has the details.

## When the paid time ends

Cancelling stops further payments. Your notes are not removed at once:

- Until the end of the period you paid for, sync works as usual, and changes from all your computers are sent. When the period ends because a renewal payment failed, this goes on for 7 more days; a cancellation has no extra days.
- After that, the vaults in the cloud are **Read only**. You can still read them, and changes stay on the computer where you made them. Nothing on your computers is deleted.
- 60 days after the end of the paid period, if you have not paid again, the cloud deletes the vaults. The notes on your computers stay.

Paying again at any point before the deletion brings sync back.

## Stopping the sync of a vault

To stop syncing a vault on one computer, right-click the vault folder in the file tree and choose **Stop syncing this vault**, or open the card **Synced vaults**, press **...** on its row and choose **Stop syncing**. Stopping asks **Stop syncing <name>? The files stay on this device.** with **Keep the cloud copy** and **Delete the cloud copy**. The files stay on this computer either way. Keeping leaves the vault in the cloud, where the card lists it with a crossed-out cloud. Deleting removes the vault from the cloud for good, and every other computer that synced it stops syncing it at its next pass. The card **Synced vaults** lists every vault of your identity in the cloud with its size, such as **3.5 MB in the cloud**, also the ones this computer does not sync. On such a row, **...** and **Delete cloud copy** delete it after a question; get it back on a computer with **Get a vault from the cloud**.

## A removed note that comes back

The sync server keeps the removal of a note for 90 days, counted from the moment the removal reaches the server. A computer that syncs the vault within that time removes the note too. A computer that was away longer has no removal to apply, so it sends its copy of the note again, and the note comes back on every computer. Numen does this on purpose: a note is removed only where a device signed its removal, so an edit made on a computer while it was away is never lost.

To make a removal stick, open Numen with Sync running on each computer within that time. On the card **Synced vaults**, check that the row of the vault shows a recent **Last sync** and no problem, and check that the note is gone from the vault. A computer where Sync is paused or a pass fails has not received the removal yet.

If a removed note has already come back:

1. On the computer that was away, let Sync finish a pass, so the card shows a recent **Last sync**.
2. Remove the note again, on any computer.
3. On each computer, check that the note is gone.

After that pass every computer has the current version of the vault, so this removal sticks when they all sync within that time.

A removal that arrives by sync moves the note into the trash of the vault on each computer, the `.trash/` folder. If the note held text that must be gone, run the command **Empty trash** on each computer as well.
