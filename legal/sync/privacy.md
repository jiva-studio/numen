---
title: Numen Sync Privacy Policy
updated: 30 December 2026
---

Capitalised terms have the meaning given in the [Terms of Service](/sync/terms). The Identity and the account server are described in clause 3 of the [Privacy Policy](/privacy) of the Numen application.

## Summary

- The Service does not read or store your name, your email address or your payment card details.
- The Service stores the public key of your Identity, the state of your Subscription and your files in encrypted form, which we cannot read.
- Payments are processed by Paddle, by Google for a purchase in Google Play, or by Apple for a purchase in the App Store. Each is responsible for the data it collects for that purpose.

## 1. Controller

**1.1** The controller of the data described in this Policy is {{seller.name}}, trading as {{seller.brand}}, {{seller.address}} (“we”, “us”). Contact: [{{seller.email}}](mailto:{{seller.email}}).

## 2. Data we process

**2.1** Identity data: the data the account server holds for the Identity, as clause 3.2 of the [Privacy Policy](/privacy) states, among them the public key of the Identity, the dates when it was created and last used, and the names you give to your devices. Purpose: providing the Service. Basis: performance of the contract.

**2.2** Cloud Data in encrypted form, and the information needed to store it: the number and size of the items and the times of change. We cannot read the content, the names or the paths of your files. Purpose: providing the Service. Basis: performance of the contract.

**2.3** Subscription data: the Plan, the storage limit, the monthly allowance of Numen Compute, the dates, and the reference numbers that Paddle assigns to the Subscription, the checkout and the customer. Purpose: granting and ending access according to the Terms. Basis: performance of the contract.

**2.3.1** For a license key entered in the Numen application, the Service stores a hash of the key and the identifier of the Subscription. It does not store the key itself, an email address or a name. Paddle holds the email address and name and is a separate controller.

**2.3.2** For a Subscription bought in Google Play, we receive from Google Play the purchase token, the order number, the product, the dates and the state of the Subscription. We receive no name, email address or payment card details. We give Google a random number that stands for your account, the same for every purchase of the account. It is not the public key of your Identity. The purpose and the basis are those of clause 2.3.

**2.3.3** For a Subscription bought in the App Store, we receive from the application and from Apple the record of the purchase that Apple signs: the transaction numbers, the product, the price, the country or region of the App Store, the dates and the state of the Subscription. We keep the transaction numbers, the product, the dates and the state. We receive no name, email address or payment card details. We give Apple a random number that stands for your account, the same for every purchase of the account. It is not the public key of your Identity. The purpose and the basis are those of clause 2.3.

**2.4** Technical records: sign-in challenges (60 seconds), sessions (1 hour), payment event and checkout records (up to 90 days) and server logs (30 days). The logs contain a pseudonym of the Identity, the name of the request, its result and its time. They contain no name, email address or network address. Purpose: security and operation of the Service. Basis: our legitimate interest.

**2.4.1** To find abuse of the Service, the logs also contain counts of bytes and requests of each Identity under a keyed pseudonym. Purpose: finding abuse and protecting the Service. Basis: our legitimate interest.

**2.4.2** We keep a record of any restriction we apply to an Identity under clause 9 of the Terms (kind, reason, dates), linked to the public key of the Identity. Purpose: protecting the Service from abuse. Basis: our legitimate interest.

**2.5** Correspondence: if you write to us by email, we receive your email address, your name if you give it, and the content of your message. This is mail that you send to us. The Service does not read or store these data. Purpose: answering you. Basis: performance of the contract or our legitimate interest. We keep it for 12 months after the matter is closed.

**2.6** Paddle holds the email address, name and country of a buyer who paid through Paddle. We see them only in the dashboard of Paddle, and we use them as needed to administer the purchase, including cancellation and refund requests, and to respond to billing questions. The bases are performance of the contract for administering the purchase and our legitimate interest in answering billing questions. The Sync service does not read or store these fields. If they form part of correspondence with us, the 12-month period in clause 2.5 applies. Where the law requires us to keep a record containing those data, we keep the record for the period that law requires.

**2.7** Without the data in clauses 2.1 to 2.3 we cannot provide the Service.

## 3. Data the Service does not read or store

**3.1** Your name, your email address, your payment card details, your Recovery Words and private keys, and the content, names and paths of your files.

## 4. Payments

**4.1** For a purchase through Paddle, Paddle, as merchant of record, is an independent controller of the data it processes to take the payment, under its own [privacy notice](https://www.paddle.com/legal/privacy). The notifications that Paddle sends us about a payment contain details of the buyer. The Service keeps Subscription data as described in clause 2.3. It does not read or store the buyer details in those notifications.

**4.2** For a purchase in Google Play, Google is an independent controller of the data it processes to take the payment, under its own [privacy policy](https://policies.google.com/privacy). Clause 2.3.2 states what we receive from Google Play and what we give to Google.

**4.3** For a purchase in the App Store, Apple is an independent controller of the data it processes to take the payment, under its own [privacy policy](https://www.apple.com/legal/privacy/). Clause 2.3.3 states what we receive from Apple and what we give to Apple.

## 5. Network addresses

**5.1** When your device connects to the Service, our hosting provider and our storage provider receive the network address of the device. The Service does not write it into its database or its logs. The account server handles it as clause 3.3 of the [Privacy Policy](/privacy) states.

## 6. Recipients and transfers

**6.1** Amazon Web Services provides hosting and the database. Backblaze stores the encrypted files and the daily backups of the database. GitHub (GitHub, Inc.) tests recovery: once a month the encrypted backup of the database is decrypted and restored on a GitHub-hosted machine to check that it can be restored, and is then discarded. All three act as processors on our behalf. Paddle, Google (for a purchase in Google Play) and Apple (for a purchase in the App Store) process payments as independent controllers.

**6.2** The database and the logs are hosted in the United States (Ohio) and the encrypted files and the daily database backups are stored in the United States. The monthly recovery test runs on GitHub-hosted machines in the United States. The [AWS Data Processing Addendum](https://docs.aws.amazon.com/whitepapers/latest/navigating-gdpr-compliance/aws-data-processing-addendum-dpa.html), the [Backblaze controller-to-processor addendum](https://www.backblaze.com/company/policy/dpa-module-2) and the GitHub Data Protection Agreement describe the safeguards for transfers, including the European Commission’s Standard Contractual Clauses where applicable. To request a copy of the safeguards applicable to your data, write to [{{seller.email}}](mailto:{{seller.email}}). The providers cannot read the content of the encrypted files.

## 7. Retention

**7.1** Cloud Data is kept while the Subscription is active and after it ends for the periods stated in clause 5 of the Terms.

**7.2** The Subscription data are deleted 180 days after the Subscription ended. The Cloud Data of a Subscription that ended are deleted on day 60, as clause 5 of the Terms states. The Identity data are deleted with the Identity, as clause 3.4 of the [Privacy Policy](/privacy) states: an Identity that only reads shares is deleted 12 months after its last use and loses its access to the shares it reads. The Subscription data of a Subscription that a license key opens is kept as clause 7.4 states. The record of a restriction is kept as clause 7.3.2 states.

**7.3** If you delete the Identity and its Cloud Data with Delete cloud data, the Cloud Data and the Identity data are deleted without delay, and backup copies within 16 days. Every link between the Identity and the Subscription and the payer is removed. The record of a restriction is kept as clause 7.3.2 states, and the record of the deletion and of removed devices as clause 7.3.3 states. Server logs, which contain only a pseudonym of the Identity, are deleted after 30 days.

**7.3.1** The counts in clause 2.4.1 are part of the server logs and are deleted after 30 days.

**7.3.2** The record of a restriction is kept after the Identity is deleted, until 24 months after the restriction ends, to protect the Service from abuse.

**7.3.3** After the Identity is deleted, its fingerprint and the time of the deletion are kept for 12 months, so that a device that was offline does not open the Identity again. The public keys of the devices removed from the Identity, with the time of the removal, are kept without a time limit, so that a removed device cannot open the Identity again by itself. You can add the device again: it then gets a new key.

**7.4** The hash of a license key and the Subscription data of the Subscription it opens are deleted 400 days after the last Paid Period ends.

## 8. Your rights

**8.1** You have the right of access, rectification, erasure, restriction, objection (including to processing based on our legitimate interest) and data portability, and the right to lodge a complaint with a supervisory authority, in particular the one in the country where you live or the Commissioner for Information of Public Importance and Personal Data Protection of the Republic of Serbia.

**8.2** You can delete the Cloud Data of your Identity (Delete cloud data) and save the data of your Identity (Export identity data) in the Numen application, in Settings, Identity and licenses, on the Subscription card of Numen Account.

**8.3** You can send other requests to [{{seller.email}}](mailto:{{seller.email}}). The Service holds no name or email address, so we can act on a request about Identity data only if you show that you control the key of the Identity.

## 9. Changes

**9.1** The date at the top of this page shows when it was last changed. We publish changes to this Policy on numen.md.
