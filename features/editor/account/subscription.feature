Feature: Numen Sync subscription

  One subscription belongs to the identity of a person. It covers every vault and every computer of the identity.

  As a person who uses Numen Sync
  I want to see and buy my subscription in one place
  So that I know why my notes are sent or not

  Background:
    Given the empty vault "Test"
    And a sync server that sells subscriptions runs
    And the person has an identity
    And the application "editor" starts

  Rule: The page "Identity and licenses" shows the subscription

    @stand
    Scenario: A new identity has no subscription
      When the person opens the page "Identity and licenses"
      Then the page offers to buy the subscription

    @stand
    Scenario: A payment that is not made leaves the identity without a subscription
      Given the person opens the page "Identity and licenses"
      When the person opens the payment page without paying
      Then the page offers to buy the subscription

  Rule: The subscription needs an identity and a server that answers

    @stand
    Scenario: A subscription is not offered without an identity
      Given the person deletes the identity from this device
      When the person opens the page "Identity and licenses"
      Then the person is told "Sync your vaults between your devices"
      And the person is told "Notes and files are encrypted on your devices before they leave them."
      And the page does not offer to buy the subscription

    @stand
    Scenario: A deleted identity takes its subscription off the page
      Given the person buys the plan "Basic"
      When the person deletes the identity from this device
      Then the page shows no subscription
      And the person is told "Notes and files are encrypted on your devices before they leave them."

    @stand
    Scenario: The page tells when the server is away
      Given the account server stops
      And the person opens the page "Identity and licenses"
      When the person opens the plans
      Then the person is told "The account server is not available."

  Rule: A canceled subscription stays active and does not renew

    @stand
    Scenario: The page tells that a canceled subscription does not renew
      Given the person opens the page "Identity and licenses"
      And the person buys the subscription
      When the person cancels the subscription
      And the person opens the page "Identity and licenses"
      Then the person is told "Won’t renew"

    @stand
    Scenario: A resumed subscription renews again
      Given the person opens the page "Identity and licenses"
      And the person buys the subscription
      And the person cancels the subscription
      And the person opens the page "Identity and licenses"
      And the person is told "Won’t renew"
      When the person resumes the subscription
      And the person opens the page "Identity and licenses"
      Then the person is told "Renews"

    @stand
    Scenario: A canceled subscription that cannot be resumed is bought again with Renew
      Given the person opens the page "Identity and licenses"
      And the person buys the subscription
      And the person cancels the subscription
      And the person opens the page "Identity and licenses"
      And the person is told "Won’t renew"
      When the person renews the subscription
      Then the person is told "Renews"
