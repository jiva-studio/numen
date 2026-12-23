Feature: The last known subscription on the phone

  As a person who pays for Numen
  I want the phone to show my plan when I look for it
  So that I never read that I have no subscription

  Rule: The phone keeps the subscription it read last

    Scenario: A phone without a network shows the plan it read last
      Given the phone has an identity with the plan "Plus"
      And the phone has read the subscription
      And the phone has no network
      When the person opens the subscription on the phone
      Then the phone shows the plan "Plus"

    Scenario: A changed plan replaces the plan the phone read last
      Given the phone has an identity with the plan "Plus"
      And the phone has read the subscription
      And the plan changes to "Max"
      When the person opens the subscription on the phone
      Then the phone shows the plan "Max"

    Scenario: Another identity does not see the plan of the last one
      Given the phone has an identity with the plan "Plus"
      And the phone has read the subscription
      And the phone gets another identity
      And the phone has no network
      When the person opens the subscription on the phone
      Then the phone does not show the plan "Plus"

  Rule: The phone says there is no subscription only when it knows it

    Scenario: A phone that has not read the subscription does not say there is none
      Given the phone has an identity
      And the phone has not read the subscription
      And the phone has no network
      When the person opens the subscription on the phone
      Then the phone does not show that there is no subscription

    Scenario: A person without a subscription learns that there is none
      Given the phone has an identity with no subscription
      When the person opens the subscription on the phone
      Then the phone shows that there is no subscription

  Rule: The phone asks for the subscription only when the person opens the settings

    Scenario: The phone does not read the subscription when Numen opens
      Given the phone has an identity
      When the person opens Numen on the phone
      Then the phone does not read the subscription
