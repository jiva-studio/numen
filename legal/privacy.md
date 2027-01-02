---
title: Privacy Policy
updated: 2 January 2027
---

## Summary

- The Numen application stores your notes on your device and sends no telemetry to us. It sends nothing to a service until you use a feature of that service, with the exceptions of clauses 2.3 and 2.3.1: on a phone with an Identity, it asks Numen Compute how much of your allowance is used, and on Android the Play Billing library sends diagnostics to Google.
- The first use of Numen Sync or Numen Compute creates an Identity on your device, which replaces an account with a name and a password. Our account server holds its public key and the list of its devices. It deletes an Identity that holds nothing but its sign-ins 30 days after its last use, and any other Identity 12 months after its last use or after the end of its last paid period, whichever is later.
- On a phone, you can send us feedback on a reply of the Numen agent. Nothing is sent before you tap Send. We delete it after 90 days.
- This website uses no analytics, no advertising and no cookies.

## 1. Controller

**1.1** The controller of the data described in this Policy is {{seller.name}}, trading as {{seller.brand}}, {{seller.address}} (“we”, “us”). Contact: [{{seller.email}}](mailto:{{seller.email}}).

## 2. The Numen application

**2.1** The application keeps your notes and settings on your device and does not send them to us, except the text you choose to send as feedback (clause 2.6).

**2.2** A feature that connects to a service sends data to that service when you use it, as described in the documents of that service. For Numen Sync, see the [Privacy Policy of Numen Sync](/sync/privacy). For Numen Compute, see the [Privacy Policy of Numen Compute](/compute/privacy).

**2.3** The application sends nothing to a service until you use a feature of that service. Choosing Numen Compute as the connection of a feature, such as search by meaning, Transcribe or dictation, and then using that feature is using Numen Compute. Clause 2.3.2 states when speech goes to Numen Compute without that choice. There is one exception besides clause 2.3.1: on a phone, while the application has an Identity and is on the screen, it signs in to Numen Compute and asks how much of your monthly allowance is used. It asks when it starts, when you return to it, every five minutes, when it gets an Identity, and when you open the list of vaults or the subscription page.

**2.3.1** On Android, the application also asks Google Play on the phone whether a purchase is unfinished, when it starts and when you return to it. It sends the purchase to our account server only when there is one. The Play Billing library of Google, which is part of the application, sends its own diagnostics to Google. On an iPhone, the application asks the App Store on the phone in the same way, and sends the purchase to our account server only when there is an unfinished one.

**2.3.2** The application recognizes speech on your device by default, for dictation and for the recordings you transcribe. When the device cannot recognize it, the application sends the sound of the dictation or the recording to Numen Compute without asking each time. This happens, for example, while the speech model is still being downloaded, when there is no speech model for your language, or when the format of the recording is not supported on the device. When you choose Numen Compute for speech recognition in the settings, the sound goes to it first.

**2.3.3** On a phone, the application asks for your permission before it first sends your messages, the text of your notes or sound to Numen Compute, and sends none without it. You withdraw the permission by turning off “AI services” in the settings of the application.

**2.4** When you have not chosen a model for the Numen agent, the agent uses the first model in its list. When no other model is set up, that is a model of Numen Compute, so a message to the agent goes to Numen Compute unless you choose another model in the Model row of the agent.

**2.5** Numen Notes for Android and for iPhone comes with the features of these services built in. Each sends data only when you use it, with the exceptions of clauses 2.3 and 2.3.1:

- **Numen Compute**: the sound of dictation and the recordings you transcribe, in the cases of clause 2.3.2, the messages to the Numen agent with the text of the notes it reads, and, once you turn on search by meaning, the text of your notes to index and your search queries. Numen Compute returns the result and keeps none of them. See the [Privacy Policy of Numen Compute](/compute/privacy).
- **Numen Sync**: the files of the vaults you choose to sync, encrypted on your device so that we cannot read them. See the [Privacy Policy of Numen Sync](/sync/privacy).
- **The account server**: the public key of your Identity and the keys of your devices, as clause 3 describes.
- **Feedback**: what clause 2.6 lists, each time you tap Send.

Search by meaning is off on the phone until you turn it on. The Numen agent uses Numen Compute unless you choose another connection. Dictation and Transcribe use it in the cases of clause 2.3.2.

**2.6** On a phone, you can rate a reply of the Numen agent and send the rating to us as feedback. The application shows what it will send and sends nothing before you tap Send.

**2.6.1** Feedback holds your rating, your comment if you write one, your question, the reply, the name of the model, the platform (Android or iOS) and the version of the application. If you tick “Add the whole conversation”, it also holds the messages of that conversation. Replies and conversations can contain text of your notes. The box is not ticked until you tick it.

**2.6.2** Feedback holds no name, no email address and no Identity, unless you write one in the text. Purpose: finding and fixing bad replies of the agent, and acting on reports of harmful ones. Basis: our legitimate interest in improving the application and keeping it safe. Amazon Web Services stores feedback for us, as our processor, in the United States. The safeguards for this transfer are those of clause 6.2 of the [Privacy Policy of Numen Sync](/sync/privacy).

**2.6.3** We delete each item of feedback automatically 90 days after we receive it, and keep no backup of it.

## 3. The Identity and the account server

**3.1** The “Identity” is your identity in Numen services. It replaces an account with a name and a password. The application creates it on your device from twelve recovery words (the “Recovery Words”) at the first use of Numen Sync or Numen Compute, or when you buy a Subscription of Numen Sync or enter a license key. The Recovery Words stay on your device until you back them up, by saving the Recovery Kit or by entering three of the words, and the application then deletes them from the device. We never receive the Recovery Words or a private key.

**3.2** When the Identity is first used with a service, our account server opens an account for it. The account server holds the public key of the Identity, the chain of its devices (the public key of each device, signed by the Identity), the names you give to your devices, whether the backup of clause 3.1 is made, and the dates when the Identity was created and last used. It holds no name, email address or payment card details. Purpose: signing in to Numen Sync and Numen Compute and linking your devices. Basis: performance of the contract.

**3.3** To limit the number of new accounts opened from one network, the account server holds a keyed form of the network address of the device in memory for a short time. It never writes the address or its keyed form into its database or its logs. Basis: our legitimate interest in protecting the services from abuse.

**3.4** An Identity that holds nothing but its sign-ins (no second device, no vault, no shared folder, no use of Numen Compute, no backup of clause 3.1 and no purchase, now or before) is deleted, with its account, 30 days after its last use. Any other Identity is deleted, with its account, 12 months after its last use or after the end of its last paid period, whichever is later. We do not warn before this deletion: we hold no way to reach you. The data that Numen Sync and Numen Compute keep for the Identity are deleted with it, as their policies state. If you use the Identity again after the deletion, the account server opens a new, empty account for it. An Identity is not deleted for lack of use while it holds a Subscription.

**3.5** The account server uses the hosting, the database and the providers of Numen Sync, as clause 6 of the [Privacy Policy of Numen Sync](/sync/privacy) states.

## 4. This website

**4.1** This website uses no analytics, no advertising and no cookies.

**4.2** Bunny.net (BunnyWay d.o.o., Slovenia) acts as our processor for this website, the Numen manual and the release feeds. To serve a request, Bunny.net processes your IP address and request details such as the requested address, time and browser. Our legitimate interest is delivering these services and protecting them from abuse. Bunny.net keeps standard CDN request logs for [three days](https://bunny.net/blog/introducing-permanent-log-storage-and-cdn-log-forwarding/). IP anonymization is enabled in the logs. See the [Bunny.net privacy policy](https://bunny.net/privacy/) for details.

**4.3** The checkout page of Numen Sync loads Paddle.js and the checkout of Paddle. Paddle collects the data you enter there, such as your email address, country and payment details, and data about your browser, as an independent controller under its own [privacy notice](https://www.paddle.com/legal/privacy). See the [Privacy Policy of Numen Sync](/sync/privacy).

## 5. Your rights

**5.1** You have the right to ask us whether we process personal data about you, and the right of access, rectification, erasure, restriction, objection and data portability. You may also lodge a complaint with a supervisory authority, in particular the one in the country where you live or the Commissioner for Information of Public Importance and Personal Data Protection of the Republic of Serbia. Write to [{{seller.email}}](mailto:{{seller.email}}).

**5.2** We hold no name or email address of an Identity, so we can act on a request about the data of an Identity only if you show that you control its key. We cannot tell which feedback came from you, so we cannot find or delete a single item on request; it is deleted after 90 days (clause 2.6.3).

## 6. Changes

**6.1** The date at the top of this page shows when it was last changed.
