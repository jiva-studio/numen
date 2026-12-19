Feature: The backup of the identity on a phone

  The phone keeps the 12 recovery words of its identity until the backup: the check of 3 of the words.
  The phone shows the words only after the screen lock passes, and deletes them after the backup.

  As a person who uses Numen on a phone
  I want to back up the identity of my phone
  So that I can restore the identity when the phone is lost

  Background:
    Given a sync server runs

  Rule: The phone reminds the person to back up the identity

    Scenario: A new identity reminds the person to back it up
      When the person creates an identity on the phone
      Then the sync settings of the phone show "Back up your identity"

    Scenario: The first dictation creates an identity without backup
      When the person dictates "milk" on the phone
      Then the phone has an identity
      And the sync settings of the phone show "Back up your identity"

    Scenario: A closed reminder is shown again the next day
      Given the phone has an identity without backup
      And the person closes the reminder "Back up your identity" on the phone
      When 1 day passes
      Then the home screen of the phone shows "Back up your identity"

    Scenario: A restored identity needs no backup on the phone
      Given the person creates an identity
      When the person restores the identity from its recovery words on the phone
      Then the sync settings of the phone do not show "Back up your identity"

  Rule: The check of 3 recovery words makes the backup

    Scenario: The right words make the backup
      Given the phone has an identity without backup
      When the person checks the recovery words of the identity on the phone
      Then the phone shows "Recovery words checked"
      And the phone keeps no recovery words

    Scenario: A wrong word makes no backup
      Given the phone has an identity without backup
      When the person checks the recovery words of the identity with one wrong word on the phone
      Then the phone warns about "Some words are not valid."
      And the sync settings of the phone show "Back up your identity"

  Rule: The phone shows the kept recovery words only after the screen lock

    Scenario: The phone shows the recovery words after the screen lock
      Given the phone has an identity without backup
      When the person opens "Show recovery words" and passes the screen lock on the phone
      Then the phone shows the 12 recovery words of the identity
