Feature: Used allowance on the phone

  The allowance is what the agent, dictation and search by meaning may use in a month.
  They share one allowance. The phone shows how much of it is used.

  As a person who asks the agent and dictates on a phone
  I want to see how much of the allowance is used
  So that I know when the limit is near and which plan I need

  Rule: The list of vaults shows the used allowance

    Scenario Outline: The list of vaults warns about the used allowance from 75 percent
      Given the phone has an identity
      And <used> percent of the allowance is used
      When the person opens the list of vaults on the phone
      Then the phone shows <used> percent of the allowance as used
      And the phone <warning> about the used allowance

      Examples:
        | used | warning       |
        | 74   | does not warn |
        | 75   | warns         |

    Scenario: The used allowance opens the subscription
      Given the phone has an identity
      And 50 percent of the allowance is used
      And the list of vaults is open on the phone
      When the person opens the used allowance
      Then the phone shows the subscription

    Scenario: The person goes back from the subscription to the settings
      Given the phone has an identity
      And 50 percent of the allowance is used
      And the list of vaults is open on the phone
      And the person opens the used allowance
      When the person goes back
      Then the phone shows the settings

  Rule: The subscription shows the used allowance and the day it resets

    Scenario Outline: The used allowance is shown with a plan and without a plan
      Given the phone has an identity with <plan>
      And 50 percent of the allowance is used
      And the allowance resets on "13 January 2027"
      When the person opens the subscription on the phone
      Then the phone shows 50 percent of the allowance as used
      And the phone shows that the allowance resets on "13 January 2027"

      Examples:
        | plan            |
        | no subscription |
        | the plan "Plus" |

  Rule: The phone reads the used allowance while Numen is open

    Scenario: The phone reads the used allowance when Numen opens
      Given the phone has an identity
      And 50 percent of the allowance is used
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

  Rule: The phone shows no used allowance that it does not know

    Scenario: A phone without an identity shows no used allowance
      Given the phone has no identity
      When the person opens the list of vaults on the phone
      Then the phone shows no used allowance
      And the phone has no identity

    Scenario: A phone without a network shows the used allowance it read last
      Given the phone has an identity
      And 50 percent of the allowance is used
      And the phone has read the used allowance
      And the phone has no network
      When the person opens the list of vaults on the phone
      Then the phone shows 50 percent of the allowance as used

    Scenario: A phone without a network that has read no used allowance shows none
      Given the phone has an identity
      And the phone has not read the used allowance
      And the phone has no network
      When the person opens the list of vaults on the phone
      Then the phone shows no used allowance
