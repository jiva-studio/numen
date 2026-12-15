Feature: An identity and Numen Sync on a phone

  The person gives the phone an identity: a new one, or the identity of the computer from its 12 recovery words. The phone keeps the words behind the screen lock.
  Then the person connects the vault of the phone to a synced vault, or makes a new synced vault of it.

  As a person who uses Numen on a phone
  I want the phone to have the identity of my computers
  So that the phone and my computers have the same notes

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

  Rule: The recovery words restore the identity on the phone

    Scenario: The phone gets the identity of the computer from its words
      Given the person creates an identity
      When the person restores the identity from its recovery words on the phone
      Then the identity fingerprint of the phone is the same as on the computer

    Scenario: Words with a mistake are refused on the phone
      When the person restores the identity from 12 wrong words on the phone
      Then the phone warns about "Some words are not valid."
      And the phone has no identity

  Rule: The phone connects its vault to a synced vault of the identity

    Background:
      Given the empty vault "Test"
      And the person creates an identity
      And the application "editor" starts
      And the person writes the note "Shopping list" with the text "milk" in the vault "Test"
      And the person syncs the vault "Test"
      And the person restores the identity from its recovery words on the phone

    Scenario: A connected phone gets the notes of the synced vault
      When the person connects the phone to the synced vault "Test"
      Then the phone has the note "Shopping list" with the text "milk"

    Scenario: A connected phone shows its vault as synced
      When the person connects the phone to the synced vault "Test"
      Then the sync settings of the phone show the vault as "Synced"

    Scenario: A phone with another text of a note asks before it connects
      Given the person writes the note "Shopping list" with the text "bread" on the phone
      When the person connects the phone to the synced vault "Test"
      Then the phone is asked to confirm "1 note differs from the vault in the cloud. Get it anyway?"

  Rule: The vault of the phone becomes a new synced vault

    Scenario: A note of the phone goes to the new synced vault
      Given the person creates an identity on the phone
      And the person writes the note "Shopping list" with the text "bread" on the phone
      When the person syncs the vault of the phone
      Then the sync server holds the file "Shopping list.md"
