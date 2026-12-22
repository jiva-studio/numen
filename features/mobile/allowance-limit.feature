Feature: Limit of the allowance on the phone

  The agent, dictation and search by meaning stop when the allowance is used up.
  The phone tells it with one message. The notes are still found by their words.

  As a person who asks the agent and dictates on a phone
  I want one message that says until when the limit lasts
  So that I know what stopped and when it works again

  Rule: One message tells about the limit

    Scenario Outline: The phone tells until when the limit lasts
      Given the allowance is used up until "13 January 2027"
      When the person <action> on the phone
      Then the phone tells "Monthly limit reached until 13 January 2027"

      Examples:
        | action         |
        | asks the agent |
        | dictates       |

    Scenario: The agent and dictation at the limit give one message
      Given the allowance is used up until "13 January 2027"
      And the person asks the agent on the phone
      And the person dictates on the phone
      When the person opens the list of vaults on the phone
      Then the phone tells "Monthly limit reached until 13 January 2027" once

    Scenario: The message goes away after the next answer
      Given the allowance is used up until "13 January 2027"
      And the person dictates on the phone
      And the person moves to a larger plan
      When the agent answers the person on the phone
      Then the phone tells about no limit

    Scenario: A pause of the free use is not the monthly limit
      Given the free use is paused until "23 December 2026"
      When the person asks the agent on the phone
      Then the phone tells "Free use is paused until 23 December 2026"

  Rule: Search by words works at the limit

    Scenario: A note is found by its words at the limit
      Given the phone has the note "Bread" with the text "flour"
      And search by meaning is on
      And the allowance is used up until "13 January 2027"
      When the person searches the notes on the phone for "flour"
      Then the phone lists the note "Bread" once

  Rule: Search by meaning continues after a move to a larger plan

    Scenario: A new note is found by its meaning within an hour of the move
      Given search by meaning is on
      And the allowance is used up until "13 January 2027"
      And the person writes the note "Bread" with the text "flour" on the phone
      When the person moves to a larger plan
      Then the phone finds the note "Bread" by its meaning within an hour
