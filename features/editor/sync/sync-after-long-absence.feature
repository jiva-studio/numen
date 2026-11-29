Feature: Sync after a long absence

  Numen Sync brings a computer up to date when it was away longer than the sync server keeps the removals.

  As a person who uses Numen on more than one computer
  I want a computer that was away for a long time to catch up
  So that a note is removed only when a device signed its removal

  Background:
    Given the person has the synced vault "Test" on two computers
    And the person writes the note "Shopping list" with the text "milk" in the vault "Test"
    And the second computer has the note "Shopping list" with the text "milk" in its vault "Copy"
    And the person writes the note "Plan" with the text "tea" in the vault "Test"
    And the second computer has the note "Plan" with the text "tea" in its vault "Copy"
    And the second computer goes offline

  Rule: A note without a signed removal stays

    @stand
    Scenario: A note whose removal the server forgot is synced again
      Given the person removes the note "Shopping list" in the vault "Test"
      And the second computer was away longer than the sync server keeps removals
      And the vault "Test" is without the note "Shopping list"
      When the second computer goes online
      Then the second computer has the note "Shopping list" with the text "milk" in its vault "Copy"
      And the vault "Test" has the note "Shopping list" with the text "milk"

    @stand
    Scenario: A note that did not change stays
      Given the person removes the note "Shopping list" in the vault "Test"
      And the second computer was away longer than the sync server keeps removals
      And the person writes the note "Ideas" with the text "eggs" in the vault "Test"
      When the second computer goes online
      Then the second computer has the note "Ideas" with the text "eggs" in its vault "Copy"
      And the second computer has the note "Plan" with the text "tea" in its vault "Copy"

  Rule: A change made while a computer was away is kept

    @stand
    Scenario: A changed note of the away computer comes back
      Given the second computer writes the note "Shopping list" with the text "bread" in its vault "Copy"
      And the person removes the note "Shopping list" in the vault "Test"
      And the second computer was away longer than the sync server keeps removals
      When the second computer goes online
      Then the vault "Test" has the note "Shopping list" with the text "bread"

    @stand
    Scenario: A new note of the away computer arrives
      Given the second computer writes the note "Ideas" with the text "eggs" in its vault "Copy"
      And the second computer was away longer than the sync server keeps removals
      When the second computer goes online
      Then the vault "Test" has the note "Ideas" with the text "eggs"
