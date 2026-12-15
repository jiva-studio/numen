Feature: The recovery words of the identity on a phone

  The phone keeps the 12 recovery words of its identity behind the screen lock and shows them only after the screen lock passes.
  The words of a new identity stay on the screen until the phone keeps them.

  As a person who uses Numen on a phone
  I want the phone to keep the recovery words of my identity
  So that I can restore the identity when a device is lost

  Background:
    Given a sync server runs

  Rule: The phone shows the kept recovery words only after the screen lock

    Scenario: A new identity reminds the person to save its words
      When the person creates an identity on the phone
      Then the phone has an identity
      And the sync settings of the phone show "Recovery words not saved"

    Scenario: The phone shows the recovery words again after the screen lock
      Given the person creates an identity on the phone
      When the person opens "Show recovery words" and passes the screen lock on the phone
      Then the phone shows the 12 recovery words of the identity

  Rule: The words of a new identity stay shown until the phone keeps them

    Scenario: The words stay shown when the phone cannot keep them
      Given the phone cannot keep the recovery words
      When the person creates an identity on the phone
      Then the phone shows the 12 recovery words of the identity
      And the phone warns about "The recovery words could not be kept on this phone"
