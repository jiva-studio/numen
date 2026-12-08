Feature: Numen Sync signs in

  Numen Sync signs in to the sync server with the identity of this device.
  A new identity does not reach the sync server until the person chooses Numen Sync.

  As a person who uses Numen on more than one device
  I want Numen Sync to sign in with my identity only after I choose Numen Sync
  So that the server knows my device without a password and knows nothing before that

  Background:
    Given the empty vault "Test"
    And a sync server runs

  Rule: Numen Sync signs in only after the person chooses it

    @stand
    Scenario: A new identity does not sign in
      Given the application "editor" starts
      When the person creates an identity
      Then this device is not signed in to the sync server

    @stand
    Scenario: The page "Identity and licenses" does not sign in
      Given the person creates an identity
      And the application "editor" starts
      When the person opens the page "Identity and licenses"
      Then the page offers to buy the subscription
      And this device is not signed in to the sync server

    @stand
    Scenario: Numen Sync signs in when the person opens the plans
      Given the person creates an identity
      And the application "editor" starts
      When the person opens the plans
      Then this device is signed in to the sync server

    @stand
    Scenario: Numen Sync does not sign in without an identity
      When the application "editor" starts
      Then this device has no identity
      And this device is not signed in to the sync server
      And Numen Sync does not work

  Rule: A restored identity signs in when the sync server knows it

    @stand
    Scenario: An identity the server knows signs in after the restore
      Given the person has an identity
      And the application "editor" starts
      And the person deletes the identity from this device
      When the person restores the identity from its recovery words
      Then this device is signed in to the sync server

    @stand
    Scenario: An identity the server does not know does not sign in after the restore
      Given the application "editor" starts
      And the person creates an identity
      And the person deletes the identity from this device
      When the person restores the identity from its recovery words
      Then this device is not signed in to the sync server

  Rule: Numen Sync signs in again when the server signs it out

    @stand
    Scenario: Numen Sync signs in again after the server signs this device out
      Given the person creates an identity
      And the application "editor" starts
      And the person opens the plans
      When the sync server signs this device out
      Then this device is signed in to the sync server
