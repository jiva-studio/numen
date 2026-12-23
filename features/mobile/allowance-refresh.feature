Feature: Reading of the used allowance on the phone

  The used allowance grows while the person works, on the phone and on other devices.

  As a person who asks the agent and dictates on a phone
  I want the phone to know the used allowance before I look at it
  So that I see it without waiting

  Rule: The phone reads the used allowance while Numen is open

    Scenario: The phone reads the used allowance when Numen opens
      Given the phone has an identity
      When the person opens Numen on the phone
      Then the phone reads the used allowance

    Scenario: The phone reads the used allowance when the person comes back
      Given the phone has an identity
      And Numen is hidden on the phone
      When the person returns to Numen on the phone
      Then the phone reads the used allowance

    Scenario: The phone reads the used allowance every five minutes
      Given the phone has an identity
      And Numen is open on the phone
      When five minutes pass
      Then the phone reads the used allowance

    Scenario: A phone without an identity does not read the used allowance
      Given the phone has no identity
      When the person opens Numen on the phone
      Then the phone does not read the used allowance
      And the phone has no identity

  Rule: The phone keeps the used allowance it read last

    Scenario: A phone without a network shows the used allowance it read last
      Given the phone has an identity
      And 50 percent of the allowance is used
      And the phone has read the used allowance
      And the phone has no network
      When the person opens the list of vaults on the phone
      Then the phone shows 50 percent of the allowance as used
