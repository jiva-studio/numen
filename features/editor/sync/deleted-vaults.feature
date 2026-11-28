Feature: Numen Sync after the cloud deleted the vaults

  The cloud deletes the vaults 60 days after the subscription ends. The notes on the computers stay.

  As a person who uses Numen Sync
  I want my notes to stay on my computer when the cloud deletes my vault
  So that a new subscription sends them again

  Background:
    Given the empty vault "Test"
    And a sync server that sells subscriptions runs
    And the person has an identity
    And the application "editor" starts
    And the person opens the page "Identity and licenses"
    And the person paid for a subscription that ended 70 days ago
    And the operator grants temporary writes to prepare the old vault
    And the person syncs the vault "Test"
    And the person writes the note "Shopping list" with the text "milk" in the vault "Test"
    And a second computer restores the identity from the recovery words
    And the second computer connects its vault "Copy" to the synced vault "Test"
    And the second computer has the note "Shopping list" with the text "milk" in its vault "Copy"

  Rule: A deleted vault is not a deletion of notes

    @stand
    Scenario: The notes stay on the computer
      When the sync server removes the vaults whose retention ended
      Then the vault "Test" has the note "Shopping list" with the text "milk"

  Rule: A new subscription sends the vault again

    @stand
    Scenario: The vault is sent again after the subscription is bought again
      Given the sync server removes the vaults whose retention ended
      And the person opens the page "Identity and licenses"
      When the person buys the subscription
      Then the synced vault "Test" holds the note "Shopping list" with the text "milk"
