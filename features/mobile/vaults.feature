Feature: Vaults on the phone

  The phone keeps several vaults and shows one of them.

  As a person with more than one vault
  I want to open any of my vaults on the phone
  So that I can read and write the notes of each

  Rule: The phone opens another vault and keeps the first

    Background:
      Given the phone has the note "Shopping list" with the text "milk"
      And Numen is open on the phone

    Scenario: A new vault on the phone is empty and open
      When the person makes a new vault on the phone
      Then the phone shows the vault "Vault"
      And the phone lists no notes

    Scenario: The first vault keeps its notes after a switch
      Given the person makes a new vault on the phone
      When the person opens the vault "numen" on the phone
      Then the phone lists the note "Shopping list" once

    Scenario: The phone opens the vault that was open last
      Given the person makes a new vault on the phone
      And Numen is closed on the phone
      When Numen opens on the phone
      Then the phone shows the vault "Vault"

  Rule: The phone opens a synced vault that is not on the phone

    Background:
      Given the empty vault "Test"
      And a sync server runs
      And the person creates an identity
      And the application "editor" starts
      And the person writes the note "Cooking" with the text "salt" in the vault "Test"
      And the person syncs the vault "Test"
      And the person restores the identity from its recovery words on the phone

    Scenario: A synced vault opens on the phone
      When the person opens the synced vault "Test" on the phone
      Then the phone shows the vault "Test"
      And the phone has the note "Cooking" with the text "salt"
